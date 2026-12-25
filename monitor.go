package main

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
	"unsafe"
)

// feature is a monitor setting that can be changed over the cable (DDC/CI). Codes not in the list are never written.
type feature struct {
	Key      string
	Code     byte
	Max      uint32        // 0: the monitor reports the maximum
	Vendor   bool          // Samsung only, not in the standard
	Core     bool          // tried even if the capability string doesn't list it
	List     bool          // values come from the list in the capability string
	NoVerify bool          // the value read back has another format than the one written
	Rescan   bool          // changes other settings as well
	Wait     time.Duration // time the monitor needs after a write
}

var features = []feature{
	{Key: "bri", Code: 0x10, Core: true},
	{Key: "con", Code: 0x12, Core: true},
	{Key: "sharp", Code: 0x87},
	{Key: "tone", Code: 0x14, List: true, Rescan: true},
	{Key: "red", Code: 0x16},
	{Key: "green", Code: 0x18},
	{Key: "blue", Code: 0x1A},
	{Key: "input", Code: 0x60, List: true, NoVerify: true, Wait: 800 * time.Millisecond},
	{Key: "lang", Code: 0xCC, Max: 0x25, Wait: 200 * time.Millisecond},
	{Key: "pic", Code: 0x2D, Max: 9, Vendor: true, Rescan: true, Wait: 300 * time.Millisecond},
	{Key: "eye", Code: 0x0A, Max: 2, Vendor: true, Rescan: true, Wait: 300 * time.Millisecond},
	{Key: "be", Code: 0x2F, Max: 10, Vendor: true},
	{Key: "sync", Code: 0xF2, Max: 1, Vendor: true, Wait: 1300 * time.Millisecond},
	{Key: "aim", Code: 0xED, Max: 7, Vendor: true},
	{Key: "light", Code: 0xF8, Max: 1, Vendor: true, NoVerify: true},
	{Key: "effect", Code: 0xF9, Max: 5, Vendor: true},
	{Key: "color", Code: 0xFA, Max: 47, Vendor: true},
	{Key: "pip", Code: 0xE2, Max: 17, Vendor: true, NoVerify: true, Wait: 1300 * time.Millisecond},
}
var featByKey = func() map[string]feature {
	m := map[string]feature{}
	for _, f := range features {
		m[f.Key] = f
	}
	return m
}()

// value is the last known state of a setting.
type value struct {
	V     uint32   `json:"v"`
	Max   uint32   `json:"max"`
	Off   bool     `json:"off"`             // the monitor reports it as locked right now
	Proof string   `json:"proof,omitempty"` // "ok": written and checked, "no": the monitor refused it
	Opts  []uint32 `json:"opts,omitempty"`
}

type monitor struct {
	ID      string   `json:"id"`
	Dev     string   `json:"-"` // \\.\DISPLAY1
	Name    string   `json:"name"`
	Model   string   `json:"model"` // "G60SD", "G61SD" or empty
	Samsung bool     `json:"samsung"`
	Primary bool     `json:"primary"`
	Edid    edid     `json:"edid"`
	W       int32    `json:"w"`
	H       int32    `json:"h"`
	Hz      int      `json:"hz"`
	MaxHz   int      `json:"maxHz"`
	Rates   []int    `json:"rates"`
	Modes   []string `json:"modes"` // resolutions and rates offered in game rules
	HDR     int      `json:"hdr"`   // 0 unknown, 1 off, 2 on
	rc      rect
	handle  uintptr
}

// identify gets the model from the EDID. The product code of the G61SD was read from a real one.
func identify(m *monitor) {
	up := strings.ToUpper(m.Name)
	switch {
	case strings.Contains(up, "G60SD"):
		m.Model = "G60SD"
	case strings.Contains(up, "G61SD"), m.Samsung && m.Edid.Product == 0x7779:
		m.Model = "G61SD"
	}
	if m.Model != "" && !strings.Contains(up, m.Model) {
		m.Name = "Odyssey " + m.Model
	}
}

// vendorOn: Samsung commands are read by themselves on the G6, on other models the user turns them on.
func (c *config) vendorOn(m monitor) bool {
	return m.Samsung && (c.Samsung == "on" || c.Samsung == "auto" && m.Model != "")
}

type monInfo struct {
	Size      uint32
	Mon, Work rect
	Flags     uint32
	Dev       [32]uint16
}
type dispDev struct {
	Size  uint32
	Name  [32]uint16
	Str   [128]uint16
	Flags uint32
	ID    [128]uint16
	Key   [128]uint16
}
type physMon struct {
	H    uintptr
	Desc [128]uint16
}
type devMode struct {
	Name                       [32]uint16
	Spec, Driver, Size, Extra  uint16
	Fields                     uint32
	Union                      [4]uint32
	Color, Duplex, YRes, TT, C int16
	Form                       [32]uint16
	LogPixels                  uint16
	Bpp, W, H, Flags, Hz       uint32
	Rest                       [8]uint32
}

func newDevMode() *devMode {
	d := new(devMode)
	d.Size = uint16(unsafe.Sizeof(*d))
	return d
}

var enumList []uintptr // only with app.ddc held
var enumCB = callback4(func(h, dc, r, l uintptr) uintptr {
	enumList = append(enumList, h)
	return 1
})

func enumMonitors() []monitor {
	enumList = nil
	call(user32, "EnumDisplayMonitors", 0, 0, enumCB, 0)
	hdr := hdrStates()
	var out []monitor
	for _, h := range enumList {
		mi := monInfo{}
		mi.Size = uint32(unsafe.Sizeof(mi))
		if call(user32, "GetMonitorInfoW", h, p(&mi)) == 0 {
			continue
		}
		m := monitor{rc: mi.Mon, W: mi.Mon.w(), H: mi.Mon.h(), Primary: mi.Flags&1 != 0, Dev: narrow(mi.Dev[:])}
		m.ID = m.Dev
		var dd dispDev
		for i := 0; i < 8; i++ { // take the connected one, Windows can list old monitors too
			t := dispDev{}
			t.Size = uint32(unsafe.Sizeof(t))
			if uint32(call(user32, "EnumDisplayDevicesW", p(&mi.Dev[0]), i, p(&t), 1)) == 0 {
				break
			}
			if dd.Size == 0 || t.Flags&1 != 0 {
				dd = t
			}
			if t.Flags&1 != 0 {
				break
			}
		}
		if dd.Size != 0 {
			id := narrow(dd.ID[:])
			m.Name = narrow(dd.Str[:])
			if q := strings.Split(id, "#"); len(q) >= 3 {
				m.ID = id
				m.HDR = hdr[strings.ToLower(id)]
				m.Samsung = strings.HasPrefix(strings.ToUpper(q[1]), "SAM")
				m.Edid = parseEDID(readEDID(q[1], q[2]))
				if m.Edid.Name != "" {
					m.Name = m.Edid.Name
				}
			}
		}
		if m.Name == "" {
			m.Name = "Monitor"
		}
		identify(&m)
		readRates(&m)
		var n uint32
		if call(dxva2, "GetNumberOfPhysicalMonitorsFromHMONITOR", h, p(&n)) != 0 && n > 0 && n < 16 {
			pm := make([]physMon, n)
			if call(dxva2, "GetPhysicalMonitorsFromHMONITOR", h, n, p(&pm[0])) != 0 {
				m.handle = pm[0].H
				for _, x := range pm[1:] {
					freeMonitor(x.H)
				}
			}
		}
		out = append(out, m)
	}
	return out
}
func readRates(m *monitor) {
	cur := newDevMode()
	if call(user32, "EnumDisplaySettingsExW", wp(m.Dev), uint32(0xFFFFFFFF), p(cur), 0) == 0 {
		return
	}
	m.Hz = int(cur.Hz)
	seen, has := map[int]bool{}, map[string]bool{}
	for i := uint32(0); i < 4000; i++ {
		d := newDevMode()
		if call(user32, "EnumDisplaySettingsExW", wp(m.Dev), i, p(d), 0) == 0 {
			break
		}
		if k := fmt.Sprintf("%dx%d@%d", d.W, d.H, d.Hz); d.H >= 720 && d.Hz >= 50 && !has[k] {
			has[k] = true
			m.Modes = append(m.Modes, k)
		}
		if d.W == cur.W && d.H == cur.H && d.Hz > 1 && !seen[int(d.Hz)] {
			seen[int(d.Hz)] = true
			m.Rates = append(m.Rates, int(d.Hz))
			m.MaxHz = max(m.MaxHz, int(d.Hz))
		}
	}
	slices.Sort(m.Rates)
}
func readEDID(model, inst string) []byte {
	b := make([]byte, 1024)
	n := uint32(len(b))
	key := `SYSTEM\CurrentControlSet\Enum\DISPLAY\` + model + `\` + inst + `\Device Parameters`
	if call(advapi32, "RegGetValueW", hklm, wp(key), wp("EDID"), 8, 0, p(&b[0]), p(&n)) != 0 || n > 1024 {
		return nil
	}
	return b[:n]
}
func freeMonitor(h uintptr) {
	if h != 0 {
		call(dxva2, "DestroyPhysicalMonitor", h)
	}
}

type dcPath struct {
	SrcAdapter            uint64
	SrcID, SrcMode, SrcSt uint32
	Tgt                   [12]uint32 // 0-1 adapter, 2 target id
	Flags                 uint32
}
type dcMode struct{ _ [16]uint32 }
type dcHead struct{ Type, Size, AdLo, AdHi, ID uint32 }
type dcName struct {
	dcHead
	Flags, Tech uint32
	Maker, Prod uint16
	Connector   uint32
	Friendly    [64]uint16
	Path        [128]uint16
}
type dcColor struct {
	dcHead
	Value, Enc, Bits uint32
}

func hdrStates() map[string]int {
	out := map[string]int{}
	var np, nm uint32
	if !has(user32, "QueryDisplayConfig") || call(user32, "GetDisplayConfigBufferSizes", 2, p(&np), p(&nm)) != 0 || np == 0 || np > 64 || nm == 0 || nm > 256 {
		return out
	}
	ps, ms := make([]dcPath, np), make([]dcMode, nm)
	if call(user32, "QueryDisplayConfig", 2, p(&np), p(&ps[0]), p(&nm), p(&ms[0]), 0) != 0 || int(np) > len(ps) {
		return out
	}
	for _, x := range ps[:np] {
		n := dcName{dcHead: dcHead{2, 0, x.Tgt[0], x.Tgt[1], x.Tgt[2]}}
		n.Size = uint32(unsafe.Sizeof(n))
		c := dcColor{dcHead: dcHead{9, 0, x.Tgt[0], x.Tgt[1], x.Tgt[2]}}
		c.Size = uint32(unsafe.Sizeof(c))
		if call(user32, "DisplayConfigGetDeviceInfo", p(&n)) != 0 || call(user32, "DisplayConfigGetDeviceInfo", p(&c)) != 0 {
			continue
		}
		out[strings.ToLower(narrow(n.Path[:]))] = 1 + int(c.Value>>1&1)
	}
	return out
}

func ddcCaps(h uintptr) string {
	best := ""
	for i, good := 0, 0; h != 0 && i < 4 && good < 2; i++ {
		var n uint32
		if uint32(call(dxva2, "GetCapabilitiesStringLength", h, p(&n))) != 0 && n > 0 && n < 1<<15 {
			b := make([]byte, n)
			if uint32(call(dxva2, "CapabilitiesRequestAndCapabilitiesReply", h, p(&b[0]), n)) != 0 {
				good++ // the string sometimes arrives cut, so keep the longer of two reads
				if s := strings.TrimRight(string(b), "\x00"); len(parseCaps(s)) > len(parseCaps(best)) || best == "" {
					best = s
				}
			}
		}
		pause(120)
	}
	logf("capabilities: %d codes", len(parseCaps(best)))
	return best
}
func ddcGet(h uintptr, code byte) (cur, mx uint32, ok bool) {
	var e uint32
	for i := 0; h != 0 && i < 3 && !ok; i++ {
		var typ uint32
		var r uintptr
		r, e = callErr(dxva2, "GetVCPFeatureAndVCPFeatureReply", h, uint32(code), p(&typ), p(&cur), p(&mx))
		ok = uint32(r) != 0
		pause(45)
		if !ok && e == 0xC0262584 { // the monitor said "no such setting", don't ask again
			break
		}
	}
	if ok {
		logf("read %02X = %d / %d", code, cur, mx)
	} else {
		logf("read %02X failed (%08X)", code, e)
	}
	return
}
func ddcSet(h uintptr, code byte, v uint32) (ok bool) {
	var e uint32
	for i := 0; h != 0 && i < 3 && !ok; i++ {
		var r uintptr
		r, e = callErr(dxva2, "SetVCPFeature", h, uint32(code), v)
		if ok = uint32(r) != 0; !ok {
			pause(80)
		}
	}
	if ok {
		logf("write %02X = %d", code, v)
	} else {
		logf("write %02X = %d failed (%08X)", code, v, e)
	}
	return
}

// scan finds the monitors and reads the chosen one once. It doesn't keep reading in the background
// because on Samsungs that closes the monitor's own menu.
func (a *app) scan(fresh bool) {
	a.ddc.Lock()
	defer a.ddc.Unlock()
	a.scanLocked(fresh)
}
func (a *app) scanLocked(fresh bool) {
	a.mu.Lock()
	a.scanning = true
	old := a.mons
	a.mu.Unlock()
	mons := enumMonitors()
	a.mu.Lock()
	a.mons = mons
	m, ok := a.selLocked()
	caps := a.cfg.Caps[m.ID]
	vendor := a.cfg.vendorOn(m)
	if fresh { // let refused ones be tried again
		keep := map[string]string{}
		for k, x := range a.cfg.Proof[m.ID] {
			if x == "ok" {
				keep[k] = x
			}
		}
		a.cfg.Proof[m.ID] = keep
	}
	a.mu.Unlock()
	for _, o := range old {
		freeMonitor(o.handle)
	}
	vals := map[string]value{}
	if ok {
		logf("monitor: %s, %dx%d, %d Hz, model %q", m.Name, m.W, m.H, m.Hz, m.Model)
		if caps == "" || fresh {
			if s := ddcCaps(m.handle); s != "" {
				caps = s
			}
		}
		vals = a.readAll(m, caps, vendor)
	}
	a.mu.Lock()
	if ok && caps != "" {
		a.cfg.Caps[m.ID] = caps
	}
	a.vals, a.scanning, a.scanned = vals, false, true
	a.saveLocked()
	a.mu.Unlock()
}
func (a *app) readAll(m monitor, caps string, vendor bool) map[string]value {
	vals := map[string]value{}
	list := parseCaps(caps)
	a.mu.Lock()
	proof := maps.Clone(a.cfg.Proof[m.ID])
	a.mu.Unlock()
	fails := 0
	for _, f := range features {
		opts, listed := list[f.Code]
		switch {
		case f.Vendor && !vendor:
			continue
		case !f.Vendor && !f.Core && !listed && len(list) > 0:
			continue
		case (f.Key == "light" || f.Key == "effect" || f.Key == "color") && m.Model == "G61SD":
			continue // no backlight on this model
		}
		if fails >= 4 && len(vals) == 0 { // DDC/CI is off, don't wait for nothing
			break
		}
		v, ok := readOne(m, f, opts, listed)
		if !ok {
			fails++
			continue
		}
		v.Proof = proof[f.Key]
		vals[f.Key] = v
	}
	if _, x := vals["pic"]; x {
		if v, _, ok := ddcGet(m.handle, 0xE4); ok && v == 1 {
			delete(vals, "pic") // in AV mode the numbers mean something else
		}
	}
	return vals
}
func readOne(m monitor, f feature, opts []byte, listed bool) (value, bool) {
	cur, mx, ok := ddcGet(m.handle, f.Code)
	if !ok {
		return value{}, false
	}
	off := f.Vendor && cur&0xFF == 0xFD
	if f.Vendor && !off && !listed && mx == 0 && cur == 0 {
		return value{}, false // code that says "here" and comes back empty
	}
	if f.Vendor && !off && !f.NoVerify && f.Key != "sync" && cur > f.Max {
		return value{}, false // echoes the value of another setting
	}
	if f.Max > 0 {
		mx = f.Max
	}
	v := value{V: cur, Max: mx, Off: off}
	if f.List {
		v.V &= 0xFF
		v.Max = 0xFF
		for _, o := range opts {
			v.Opts = append(v.Opts, uint32(o))
		}
		if len(v.Opts) == 0 {
			switch {
			case f.Key == "input" && m.Model != "":
				v.Opts = []uint32{0x0F, 0x11, 0x12}
			case f.Key == "tone" && m.Samsung && v.V <= 4:
				v.Opts = []uint32{0, 1, 2, 3, 4}
			default:
				return value{}, false
			}
		}
	} else if mx == 0 {
		return value{}, false
	}
	switch f.Key {
	case "sync":
		v.Off, v.V = cur&0xF == 0xD, cur&1
	case "light":
		v.V = cur & 1
	case "pip":
		if cur>>12&1 == 0 {
			return value{}, false // no PIP on this model
		}
	case "lang":
		v.V &= 0xFF
	}
	return v, true
}

var errGone = errors.New("The command didn't reach the monitor. Is DDC/CI on in its menu?")

// set writes a setting from the list, reads it back and checks that it really changed.
func (a *app) set(key string, want uint32) error {
	a.ddc.Lock()
	defer a.ddc.Unlock()
	return a.setLocked(key, want)
}
func (a *app) setLocked(key string, want uint32) error {
	f, known := featByKey[key]
	if !known {
		return errors.New("No such setting")
	}
	a.mu.Lock()
	m, ok := a.selLocked()
	cur, have := a.vals[key]
	a.mu.Unlock()
	if !ok || !have {
		return errors.New("The monitor doesn't accept this setting over the cable")
	}
	if cur.Off && key != "aim" {
		return errors.New("The monitor has this setting locked right now")
	}
	if f.List {
		if !slices.Contains(cur.Opts, want) {
			return errors.New("The monitor doesn't support this value")
		}
	}
	want = min(want, cur.Max)
	if !ddcSet(m.handle, f.Code, want) {
		go safe(func() { a.scan(false) }) // the link may have been renewed
		return errGone
	}
	pause(60 + int(f.Wait/time.Millisecond))
	n := cur
	n.V = want
	if !f.NoVerify {
		opts := make([]byte, len(cur.Opts))
		for i, o := range cur.Opts {
			opts[i] = byte(o)
		}
		r, ok := readOne(m, f, opts, true)
		if !ok && f.Wait > 0 { // the monitor may have dropped off the line for a moment
			pause(700)
			r, ok = readOne(m, f, opts, true)
		}
		if ok && !(key == "aim" && want == 7) {
			n.V, n.Off = r.V, r.Off
		}
	}
	good := n.V == want
	if f.Vendor && !f.NoVerify {
		if n.Proof = "no"; good {
			n.Proof = "ok"
		}
	}
	a.mu.Lock()
	a.vals[key] = n
	if n.Proof != "" && n.Proof != cur.Proof {
		if a.cfg.Proof[m.ID] == nil {
			a.cfg.Proof[m.ID] = map[string]string{}
		}
		a.cfg.Proof[m.ID][key] = n.Proof
		a.saveLocked()
	}
	caps, vendor := a.cfg.Caps[m.ID], a.cfg.vendorOn(m)
	a.mu.Unlock()
	if f.Rescan && good {
		vals := a.readAll(m, caps, vendor)
		a.mu.Lock()
		a.vals = vals
		a.mu.Unlock()
	}
	if !good {
		if m.HDR == 2 && (key == "bri" || key == "con") {
			return errors.New("The monitor handles this itself while HDR is on")
		}
		return errors.New("The monitor didn't accept this value")
	}
	return nil
}
func (a *app) pct(key string, pc int) error {
	a.mu.Lock()
	v, ok := a.vals[key]
	a.mu.Unlock()
	if !ok {
		return nil
	}
	return a.set(key, uint32((clamp(pc, 0, 100)*int(v.Max)+50)/100))
}

// aimMove: 0 up, 1 down, 2 left, 3 right. The monitor skips steps that come faster than every 100 ms.
func (a *app) aimMove(dir int) error {
	a.ddc.Lock()
	defer a.ddc.Unlock()
	a.mu.Lock()
	m, ok := a.selLocked()
	v, have := a.vals["aim"]
	a.mu.Unlock()
	if !ok || !have || v.V == 0 || dir < 0 || dir > 3 {
		return errors.New("Turn on the monitor crosshair first")
	}
	if !ddcSet(m.handle, 0xEE, uint32(dir)) {
		return errGone
	}
	pause(130)
	return nil
}

// wideSet turns the wide command set used by Samsung's own software on or off.
// Only these two values are ever sent. Other values at the same address can leave permanent marks.
func (a *app) wideSet(on bool) error {
	a.ddc.Lock()
	defer a.ddc.Unlock()
	a.mu.Lock()
	m, ok := a.selLocked()
	vendor := a.cfg.vendorOn(m)
	a.mu.Unlock()
	if !ok || !vendor {
		return errors.New("This only works on Samsung monitors")
	}
	v := uint32(0xA2)
	if on {
		v = 0xA1
	}
	if !ddcSet(m.handle, 0xEB, v) {
		return errGone
	}
	pause(1500)
	a.mu.Lock()
	before := len(a.vals)
	delete(a.cfg.Proof, m.ID)
	a.mu.Unlock()
	a.scanLocked(true)
	a.mu.Lock()
	after := len(a.vals)
	a.mu.Unlock()
	logf("wide command set %v: %d settings before, %d after", on, before, after)
	if on && after <= before {
		return errors.New("The monitor didn't unlock anything new")
	}
	return nil
}

// factory: 5 resets brightness and contrast, 8 resets colors (standard commands).
func (a *app) factory(code byte) error {
	if code != 0x05 && code != 0x08 {
		return errors.New("No such command")
	}
	a.ddc.Lock()
	defer a.ddc.Unlock()
	a.mu.Lock()
	m, ok := a.selLocked()
	_, listed := parseCaps(a.cfg.Caps[m.ID])[code]
	a.mu.Unlock()
	if !ok || !listed {
		return errors.New("The monitor doesn't support this command")
	}
	if !ddcSet(m.handle, code, 1) {
		return errGone
	}
	pause(1000)
	a.scanLocked(false)
	return nil
}
