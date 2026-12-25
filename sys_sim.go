//go:build !windows || sim

package main

// A small imitation of Windows. The code in native.go makes the same calls here,
// so layers, game protection and the monitor talk can be tested without Windows.
// Not part of the exe.

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"net/http"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
	"unsafe"
)

const listenPort = 8765

type simWin struct {
	h, proc    uintptr
	cls, title string
	rc         rect
	ex, style  uint32
	vis, zoom  bool
	alpha, z   int
	pic        []byte
	pid        uint32
	tint       color.RGBA
}
type simBmp struct {
	w, h int
	px   []byte
}
type simDC struct {
	screen bool
	dev    string
	bmp    *simBmp
}
type simVCP struct{ cur, max uint32 }
type simMon struct {
	dev, id, str string
	rc           rect
	primary      bool
	edid         []byte
	caps         string
	vcp          map[byte]*simVCP
	extra        map[byte]*simVCP // codes unlocked by EB=A1
	deaf         map[byte]bool    // can be read but writes are ignored (old firmware)
	rates        []uint32
	hz, regHz    uint32
	hdr          bool
	capReads     int
}
type simMsg struct {
	h      uintptr
	m      uint32
	wp, lp uintptr
}

var sim = struct {
	mu      sync.Mutex
	next    uintptr
	wins    map[uintptr]*simWin
	z       int
	classes map[string]uintptr
	dcs     map[uintptr]*simDC
	bmps    map[uintptr]*simBmp
	mons    []*simMon
	reg     map[string][]byte
	procs   map[uint32]string
	snap    []uint32
	snapAt  int
	fg      uintptr
	cur     point
	input   uint32
	born    time.Time
	es      uint32
	ramp    map[string][3][256]uint16
	keys    map[uintptr][2]int
	taken   map[[2]int]bool
	timers  map[uintptr]chan bool
	pend    map[uintptr]bool
	balloon string
	tip     string
	icon    bool
	power   bool
	beeps   int
	barHide bool
	calls   map[string]int
	touched map[uintptr]map[string]int // which window was asked what
	opened  []string
	regH    map[uintptr]string
	regKeys map[string][]string
	apoDir  string
}{next: 100, wins: map[uintptr]*simWin{}, classes: map[string]uintptr{}, dcs: map[uintptr]*simDC{}, bmps: map[uintptr]*simBmp{},
	reg: map[string][]byte{}, procs: map[uint32]string{4: "System", 10: "explorer.exe", 77: "Nitdeck.exe"}, born: time.Now(), ramp: map[string][3][256]uint16{},
	keys: map[uintptr][2]int{}, taken: map[[2]int]bool{}, timers: map[uintptr]chan bool{}, pend: map[uintptr]bool{}, power: true, calls: map[string]int{}, touched: map[uintptr]map[string]int{}, regH: map[uintptr]string{}, regKeys: map[string][]string{}}

var simQ = make(chan simMsg, 4096)
var simCB2 = map[uintptr]func(a, b uintptr) uintptr{}
var simCB4 = map[uintptr]func(a, b, c, d uintptr) uintptr{}

func callback2(f func(a, b uintptr) uintptr) uintptr {
	k := uintptr(9000 + len(simCB2))
	simCB2[k] = f
	return k
}
func callback4(f func(a, b, c, d uintptr) uintptr) uintptr {
	k := uintptr(9500 + len(simCB4))
	simCB4[k] = f
	return k
}
func has(d dll, _ string) bool { return d != nvapi || ss.nvOn }

func mkEDID(maker string, prod int, name string) []byte {
	e := make([]byte, 128)
	id := int(maker[0]-'@')<<10 | int(maker[1]-'@')<<5 | int(maker[2]-'@')
	e[8], e[9], e[10], e[11], e[16], e[17] = byte(id>>8), byte(id), byte(prod), byte(prod>>8), 31, 34
	copy(e[90:], append([]byte{0, 0, 0, 0xFC, 0}, []byte((name + "\n            ")[:13])...))
	return e
}
func v(cur, max uint32) *simVCP { return &simVCP{cur, max} }
func simVendor(light bool) map[byte]*simVCP {
	m := map[byte]*simVCP{0x0A: v(0, 2), 0x2D: v(3, 9), 0x2F: v(5, 10), 0xE4: v(0, 1), 0xF2: v(0x11, 1), 0xED: v(0, 7)}
	if light {
		m[0xF8], m[0xF9], m[0xFA] = v(1, 1), v(3, 5), v(6, 47)
	}
	return m
}

// simSetup: "g61" (Samsung commands off), "g61open" (opens with the wide set), "g60", "old" (firmware that ignores writes)
func simSetup(kind string) {
	const std = "vcp(02 04 05 08 10 12 14(05 08 0B 0C) 16 18 1A 52 60( 0F 11 12) 87 AC AE B2 B6 C6 C8 C9 CC D6(01 04 05) DC DF FD"
	g := &simMon{dev: `\\.\DISPLAY1`, id: `\\?\DISPLAY#SAM7779#5&1a2b&0&UID4352#{e6f07b5f}`, str: "Generic PnP Monitor", rc: rect{0, 0, 2560, 1440}, primary: true,
		edid: mkEDID("SAM", 0x7779, "Odyssey G61SD"), caps: "(prot(monitor)type(OLED)model(G61SD)cmds(01 02 03 07 0C E3 F3)" + std + ")mccs_ver(2.0))",
		vcp:   map[byte]*simVCP{0x10: v(30, 50), 0x12: v(50, 50), 0x14: v(5, 12), 0x16: v(50, 100), 0x18: v(50, 100), 0x1A: v(56, 100), 0x60: v(0x0F, 18), 0x87: v(10, 20), 0xCC: v(0x0C, 0x25)},
		rates: []uint32{60, 120, 144, 240}, hz: 60, regHz: 60}
	switch kind {
	case "g60", "old":
		g.id, g.edid = `\\?\DISPLAY#SAM7777#5&1a2b&0&UID4352#{e6f07b5f}`, mkEDID("SAM", 0x7777, "Odyssey G60SD")
		g.rates, g.hz, g.regHz = []uint32{60, 120, 240, 360}, 360, 360
		for k, x := range simVendor(true) {
			g.vcp[k] = x
		}
		if kind == "old" {
			g.deaf = map[byte]bool{0x2D: true, 0x2F: true, 0x0A: true, 0xED: true}
		}
	case "g61open":
		g.extra = simVendor(false)
	case "nodcc": // DDC/CI is off in the monitor menu
		g.vcp, g.caps = map[byte]*simVCP{}, ""
	}
	l := &simMon{dev: `\\.\DISPLAY2`, id: `\\?\DISPLAY#LEN66D2#5&1a2b&0&UID4353#{e6f07b5f}`, str: "Lenovo L27i-4A", rc: rect{2560, 180, 4480, 1260},
		edid: mkEDID("LEN", 0x66D2, "L27i-4A"), caps: "(vcp(02 04 10 12 60(01 11)))", vcp: map[byte]*simVCP{0x10: v(70, 100), 0x12: v(75, 100), 0x60: v(0x11, 17)},
		rates: []uint32{60, 75, 100}, hz: 100, regHz: 100}
	sim.mons = []*simMon{g, l}
	for _, m := range sim.mons {
		sim.ramp[m.dev] = identityRamp()
	}
	add := func(cls, title string, rc rect, pid uint32, t color.RGBA) *simWin {
		sim.next++
		sim.z++
		w := &simWin{h: sim.next, cls: cls, title: title, rc: rc, vis: true, alpha: -1, z: sim.z, pid: pid, tint: t, style: 0x14CF0000}
		sim.wins[w.h] = w
		return w
	}
	add("Progman", "Program Manager", rect{0, 0, 4480, 1440}, 10, color.RGBA{18, 24, 44, 255})
	add("Shell_TrayWnd", "", rect{0, 1392, 2560, 1440}, 10, color.RGBA{225, 228, 236, 255}).ex = 8
	add("Shell_SecondaryTrayWnd", "", rect{2560, 1212, 4480, 1260}, 10, color.RGBA{225, 228, 236, 255}).ex = 8
	sim.procs[200] = "chrome.exe"
	w := add("Chrome_WidgetWin_1", "News", rect{300, 160, 1700, 1100}, 200, color.RGBA{246, 246, 248, 255})
	sim.fg, sim.cur = w.h, point{900, 500}

	simAudioSetup()
	if sim.apoDir == "" {
		sim.apoDir, _ = os.MkdirTemp("", "nitdeck-apo-")
		os.MkdirAll(sim.apoDir+"/config", 0o755)
	}
	if os.Getenv("NOAPO") == "" {
		sim.reg[`SOFTWARE\EqualizerAPO\InstallPath`] = u16le(sim.apoDir)
	}
}

func u32le(v uint32) []byte { return []byte{byte(v), byte(v >> 8), byte(v >> 16), byte(v >> 24)} }
func u16le(str string) []byte {
	u := utf16.Encode([]rune(str))
	b := make([]byte, 0, len(u)*2+2)
	for _, c := range u {
		b = append(b, byte(c), byte(c>>8))
	}
	return append(b, 0, 0)
}

var simPid = uint32(300)

func simProc(name string) uint32 {
	for k, n := range sim.procs {
		if n == name {
			return k
		}
	}
	simPid++
	sim.procs[simPid] = name
	return simPid
}

// simOpen opens a new app window and brings it to the front.
func simOpen(exe, title string, rc rect, full bool) uintptr {
	sim.mu.Lock()
	defer sim.mu.Unlock()
	sim.next++
	sim.z++
	w := &simWin{h: sim.next, cls: "UnrealWindow", title: title, rc: rc, vis: true, alpha: -1, z: sim.z, pid: simProc(exe), tint: color.RGBA{70, 92, 74, 255}, style: 0x14CF0000}
	if full {
		w.style, w.rc = 0x94000000, sim.mons[0].rc
	}
	sim.wins[w.h], sim.fg = w, w.h
	return w.h
}
func simClose(exe string) {
	sim.mu.Lock()
	defer sim.mu.Unlock()
	for id, n := range sim.procs {
		if n == exe {
			delete(sim.procs, id)
			for h, w := range sim.wins {
				if w.pid == id {
					delete(sim.wins, h)
				}
			}
		}
	}
	for h, w := range sim.wins {
		if w.title == "News" {
			sim.fg = h
		}
	}
}
func simFocus(h uintptr) {
	sim.mu.Lock()
	sim.fg = h
	sim.z++
	if w := sim.wins[h]; w != nil {
		w.z = sim.z
	}
	sim.mu.Unlock()
}
func simTicks() uint32 { return uint32(time.Since(sim.born)/time.Millisecond)*uint32(speed) + 100000 }

// simLayers returns the layers of the app, lowest first.
func simLayers(onlyVisible bool) (l []*simWin) {
	for _, w := range sim.wins {
		if w.cls == clsLayer && (w.vis || !onlyVisible) {
			l = append(l, w)
		}
	}
	sort.Slice(l, func(i, j int) bool { return l[i].z < l[j].z })
	return
}

// simShot draws the screen the way Windows would compose it.
func simShot(rc rect, layered bool) *image.RGBA {
	im := image.NewRGBA(image.Rect(0, 0, int(rc.w()), int(rc.h())))
	var ws []*simWin
	for _, w := range sim.wins {
		if w.vis && w.cls != clsMain {
			ws = append(ws, w)
		}
	}
	sort.Slice(ws, func(i, j int) bool {
		if ti, tj := ws[i].ex&8, ws[j].ex&8; ti != tj {
			return ti < tj
		}
		return ws[i].z < ws[j].z
	})
	for _, w := range ws {
		if w.cls == clsLayer && !layered {
			continue
		}
		r := w.rc.inter(rc)
		for y := r.T; y < r.B; y++ {
			o := im.Pix[int(y-rc.T)*im.Stride+int(r.L-rc.L)*4:]
			for x := r.L; x < r.R; x++ {
				c := w.tint
				al, pre := 255, false
				var pb, pg, pr byte
				switch {
				case w.pic != nil:
					i := (int(y-w.rc.T)*int(w.rc.w()) + int(x-w.rc.L)) * 4
					pb, pg, pr, al, pre = w.pic[i], w.pic[i+1], w.pic[i+2], int(w.pic[i+3])*w.alpha/255, true
				case w.cls == clsLayer:
					c, al = color.RGBA{0, 0, 0, 255}, w.alpha
				case w.title != "" && w.cls != "Progman" && y < w.rc.T+44 && w.style&0x00C00000 != 0:
					c = color.RGBA{206, 210, 220, 255}
				}
				k := 255 - al
				if pre {
					o[0], o[1], o[2] = byte(int(pr)*w.alpha/255+int(o[0])*k/255), byte(int(pg)*w.alpha/255+int(o[1])*k/255), byte(int(pb)*w.alpha/255+int(o[2])*k/255)
				} else {
					o[0], o[1], o[2] = byte((int(c.R)*al+int(o[0])*k)/255), byte((int(c.G)*al+int(o[1])*k)/255), byte((int(c.B)*al+int(o[2])*k)/255)
				}
				o[3] = 255
				o = o[4:]
			}
		}
	}
	return im
}

func str(x any) string {
	q, ok := x.(unsafe.Pointer)
	if !ok || q == nil {
		return ""
	}
	return narrow(unsafe.Slice((*uint16)(q), strEnd((*uint16)(q))+1))
}
func strEnd(q *uint16) int {
	for n := 0; ; n++ {
		if *(*uint16)(unsafe.Add(unsafe.Pointer(q), n*2)) == 0 {
			return n
		}
	}
}
func num(x any) uintptr {
	switch v := x.(type) {
	case int:
		return uintptr(v)
	case int32:
		return uintptr(v)
	case uint32:
		return uintptr(v)
	case uintptr:
		return v
	case float32:
		return uintptr(math.Float32bits(v))
	case unsafe.Pointer:
		return uintptr(v)
	}
	panic(fmt.Sprintf("can't pass %T to a call", x))
}
func at[T any](x any) *T { return (*T)(x.(unsafe.Pointer)) }

func simPost(m simMsg) {
	select {
	case simQ <- m:
	default:
	}
}

func callErr(d dll, name string, a ...any) (uintptr, uint32) {
	for _, x := range a {
		num(x) // allowed kinds only
	}
	if r, ok := simExtra(d, name, a); ok {
		return r, 0
	}
	switch name { // calls into the window procedure run without the lock
	case "DispatchMessageW":
		m := at[msgT](a[0])
		sim.mu.Lock()
		w := sim.wins[m.Hwnd]
		sim.mu.Unlock()
		if w != nil && w.proc != 0 {
			return simCB4[w.proc](m.Hwnd, uintptr(m.Msg), m.WP, m.LP), 0
		}
		return 0, 0
	case "GetMessageW":
		x := <-simQ
		if x.m == 0x12 {
			return 0, 0
		}
		*at[msgT](a[0]) = msgT{Hwnd: x.h, Msg: x.m, WP: x.wp, LP: x.lp}
		if x.m == 0x113 {
			sim.mu.Lock()
			sim.pend[x.wp] = false
			sim.mu.Unlock()
		}
		return 1, 0
	case "DestroyWindow":
		h := num(a[0])
		sim.mu.Lock()
		w := sim.wins[h]
		sim.mu.Unlock()
		if w == nil {
			return 0, 1400
		}
		if w.proc != 0 {
			simCB4[w.proc](h, 2, 0, 0)
		}
		sim.mu.Lock()
		delete(sim.wins, h)
		sim.mu.Unlock()
		return 1, 0
	case "EnumWindows", "EnumDisplayMonitors":
		sim.mu.Lock()
		var hs []uintptr
		if name == "EnumWindows" {
			for h := range sim.wins {
				hs = append(hs, h)
			}
			sort.Slice(hs, func(i, j int) bool { return sim.wins[hs[i]].z > sim.wins[hs[j]].z })
		} else {
			for i := range sim.mons {
				hs = append(hs, uintptr(5000+i))
			}
		}
		sim.mu.Unlock()
		for _, h := range hs {
			if name == "EnumWindows" {
				if simCB2[num(a[0])](h, num(a[1])) == 0 {
					break
				}
			} else if simCB4[num(a[2])](h, 0, 0, num(a[3])) == 0 {
				break
			}
		}
		return 1, 0
	case "DefWindowProcW":
		switch uint32(num(a[1])) {
		case wmClose:
			return callErr(d, "DestroyWindow", a[0])
		case 0x112:
			if num(a[2]) == 0xF170 {
				sim.mu.Lock()
				sim.power = false
				sim.mu.Unlock()
			}
		}
		return 0, 0
	}
	sim.mu.Lock()
	defer sim.mu.Unlock()
	sim.calls[name]++
	win := func(i int) *simWin {
		w := sim.wins[num(a[i])]
		if w != nil && w.pid != 0 {
			if sim.touched[w.h] == nil {
				sim.touched[w.h] = map[string]int{}
			}
			sim.touched[w.h][name]++
		}
		return w
	}
	mon := func(h uintptr) *simMon {
		if i := int(h) - 5000; i >= 0 && i < len(sim.mons) {
			return sim.mons[i]
		}
		return nil
	}
	byDev := func(s string) *simMon {
		for _, m := range sim.mons {
			if m.dev == s {
				return m
			}
		}
		return nil
	}
	b2 := func(b bool) uintptr {
		if b {
			return 1
		}
		return 0
	}
	switch name {
	case "GetTickCount":
		return uintptr(simTicks()), 0
	case "GetModuleHandleW", "GetStockObject", "TranslateMessage", "SetStretchBltMode", "SetBrushOrgEx", "GdiFlush", "SetProcessDpiAwarenessContext",
		"SetProcessDPIAware", "AllowSetForegroundWindow", "SendMessageTimeoutW", "CreatePopupMenu", "AppendMenuW", "DestroyMenu", "TrackPopupMenu", "CloseHandle":
		return 1, 0
	case "RegisterClassExW":
		w := at[wndClass](a[0])
		sim.classes[str(w.Name)] = w.Proc
		return 1, 0
	case "RegisterWindowMessageW":
		return 0xC123, 0
	case "GetSystemMetrics":
		return 32, 0
	case "LoadImageW":
		return 0, 1
	case "CreateIconFromResourceEx":
		if _, err := png.Decode(strings.NewReader(string(unsafe.Slice(at[byte](a[0]), int(num(a[1])))))); err != nil {
			panic(err)
		}
		return 7, 0
	case "CreateWindowExW":
		sim.next++
		sim.z++
		w := &simWin{h: sim.next, cls: str(a[1]), title: str(a[2]), ex: uint32(num(a[0])), style: uint32(num(a[3])), alpha: -1, z: sim.z, pid: 77}
		w.proc = sim.classes[w.cls]
		if w.proc == 0 {
			panic("unregistered class " + w.cls)
		}
		sim.wins[w.h] = w
		return w.h, 0
	case "ShowWindow":
		if w := win(0); w != nil {
			w.vis = num(a[1]) != 0
		}
		return 1, 0
	case "SetWindowPos":
		w := win(0)
		if w == nil {
			panic("SetWindowPos: no window")
		}
		x, y := int32(num(a[2])), int32(num(a[3]))
		w.rc = rect{x, y, x + int32(num(a[4])), y + int32(num(a[5]))}
		if num(a[6])&0x40 != 0 {
			w.vis = true
		}
		sim.z++
		w.z = sim.z
		return 1, 0
	case "SetLayeredWindowAttributes":
		w := win(0)
		w.alpha, w.pic = int(num(a[2])), nil
		return 1, 0
	case "UpdateLayeredWindow":
		w := win(0)
		pos, size, bl := at[point](a[2]), at[point](a[3]), at[blendFn](a[7])
		dc := sim.dcs[num(a[4])]
		if dc == nil || dc.bmp == nil || dc.bmp.w != int(size.X) || dc.bmp.h != int(size.Y) || num(a[8]) != 2 || bl.Format != 1 {
			return 0, 87
		}
		w.pic, w.alpha = slices.Clone(dc.bmp.px), int(bl.Alpha)
		w.rc = rect{pos.X, pos.Y, pos.X + size.X, pos.Y + size.Y}
		return 1, 0
	case "GetDC":
		sim.next++
		sim.dcs[sim.next] = &simDC{screen: true}
		return sim.next, 0
	case "CreateDCW":
		if byDev(str(a[1])) == nil {
			return 0, 87
		}
		sim.next++
		sim.dcs[sim.next] = &simDC{dev: str(a[1])}
		return sim.next, 0
	case "CreateCompatibleDC":
		sim.next++
		sim.dcs[sim.next] = &simDC{}
		return sim.next, 0
	case "ReleaseDC", "DeleteDC":
		h := num(a[len(a)-1])
		if sim.dcs[h] == nil {
			panic(name + ": no such DC")
		}
		delete(sim.dcs, h)
		return 1, 0
	case "CreateDIBSection":
		bi := at[bmpInfo](a[1])
		if bi.Size != 40 || bi.Bpp != 32 || bi.H >= 0 {
			return 0, 87
		}
		sim.next++
		b := &simBmp{int(bi.W), int(-bi.H), make([]byte, int(bi.W)*int(-bi.H)*4)}
		sim.bmps[sim.next] = b
		*at[unsafe.Pointer](a[3]) = unsafe.Pointer(&b.px[0])
		return sim.next, 0
	case "SelectObject":
		dc := sim.dcs[num(a[0])]
		if b := sim.bmps[num(a[1])]; b != nil {
			dc.bmp = b
		} else {
			dc.bmp = nil
		}
		return 1, 0
	case "DeleteObject":
		if sim.bmps[num(a[0])] == nil {
			panic("DeleteObject: no bitmap")
		}
		delete(sim.bmps, num(a[0]))
		return 1, 0
	case "StretchBlt":
		dst := sim.dcs[num(a[0])].bmp
		x, y := int32(num(a[6])), int32(num(a[7]))
		im := simShot(rect{x, y, x + int32(num(a[8])), y + int32(num(a[9]))}, true)
		W, H := im.Rect.Dx(), im.Rect.Dy()
		for j := 0; j < dst.h; j++ {
			for i := 0; i < dst.w; i++ {
				var s [3]int
				n := 0
				for q := j * H / dst.h; q < (j+1)*H/dst.h; q += 4 {
					for k := i * W / dst.w; k < (i+1)*W/dst.w; k += 4 {
						o := im.Pix[q*im.Stride+k*4:]
						s[0], s[1], s[2], n = s[0]+int(o[2]), s[1]+int(o[1]), s[2]+int(o[0]), n+1
					}
				}
				for c := range s {
					dst.px[(j*dst.w+i)*4+c] = byte(s[c] / max(1, n))
				}
			}
		}
		return 1, 0
	case "GetDeviceGammaRamp":
		*at[[3][256]uint16](a[1]) = sim.ramp[sim.dcs[num(a[0])].dev]
		return 1, 0
	case "SetDeviceGammaRamp":
		r := *at[[3][256]uint16](a[1])
		for k := range r { // the default limit of Windows
			for i, x := range r[k] {
				if float64(x) < float64(i)*128 || float64(x) > 32895+float64(i)*128 {
					return 0, 87
				}
			}
		}
		sim.ramp[sim.dcs[num(a[0])].dev] = r
		return 1, 0
	case "GetForegroundWindow":
		return sim.fg, 0
	case "SetForegroundWindow":
		sim.fg = num(a[0])
		return 1, 0
	case "GetWindowThreadProcessId":
		if w := win(0); w != nil {
			*at[uint32](a[1]) = w.pid
		}
		return 1, 0
	case "GetClassNameW", "GetWindowTextW":
		w := win(0)
		if w == nil {
			return 0, 0
		}
		s := w.cls
		if name == "GetWindowTextW" {
			s = w.title
		}
		put(unsafe.Slice(at[uint16](a[1]), int(num(a[2]))), s)
		return uintptr(len(s)), 0
	case "GetWindowRect":
		if w := win(0); w != nil {
			*at[rect](a[1]) = w.rc
			return 1, 0
		}
		return 0, 0
	case "GetClientRect":
		w := win(0)
		t := int32(0)
		if w.style&0x00C00000 != 0 {
			t = 44
		}
		*at[rect](a[1]) = rect{0, 0, w.rc.w(), w.rc.h() - t}
		return 1, 0
	case "ClientToScreen":
		w := win(0)
		q := at[point](a[1])
		q.X, q.Y = q.X+w.rc.L, q.Y+w.rc.T
		if w.style&0x00C00000 != 0 {
			q.Y += 44
		}
		return 1, 0
	case "DwmGetWindowAttribute":
		w := win(0)
		if w == nil {
			return 1, 0
		}
		if num(a[1]) == 9 {
			*at[rect](a[2]) = w.rc
		} else {
			*at[uint32](a[2]) = 0
		}
		return 0, 0
	case "GetWindowLongW":
		w := win(0)
		if int32(num(a[1])) == -20 {
			return uintptr(w.ex), 0
		}
		return uintptr(w.style), 0
	case "IsZoomed":
		return b2(win(0).zoom), 0
	case "IsIconic":
		return 0, 0
	case "IsWindowVisible":
		w := win(0)
		return b2(w != nil && w.vis), 0
	case "FindWindowW":
		for _, w := range sim.wins {
			if w.cls == str(a[0]) {
				return w.h, 0
			}
		}
		return 0, 0
	case "FindWindowExW":
		var hs []uintptr
		for h, w := range sim.wins {
			if w.cls == str(a[2]) && h > num(a[1]) {
				hs = append(hs, h)
			}
		}
		if len(hs) == 0 {
			return 0, 0
		}
		sort.Slice(hs, func(i, j int) bool { return hs[i] < hs[j] })
		return hs[0], 0
	case "GetCursorPos":
		*at[point](a[0]) = sim.cur
		return 1, 0
	case "GetLastInputInfo":
		at[[2]uint32](a[0])[1] = sim.input
		return 1, 0
	case "CallNtPowerInformation":
		*at[uint32](a[3]) = sim.es
		return 0, 0
	case "PostMessageW":
		simPost(simMsg{num(a[0]), uint32(num(a[1])), num(a[2]), num(a[3])})
		return 1, 0
	case "PostQuitMessage":
		simPost(simMsg{m: 0x12})
		return 0, 0
	case "SetTimer":
		h, id, ms := num(a[0]), num(a[1]), num(a[2])
		if q := sim.timers[id]; q != nil {
			close(q)
		}
		q := make(chan bool)
		sim.timers[id] = q
		go func() {
			t := time.NewTicker(time.Duration(ms) * time.Millisecond / time.Duration(speed))
			defer t.Stop()
			for {
				select {
				case <-q:
					return
				case <-t.C:
					sim.mu.Lock()
					if !sim.pend[id] {
						sim.pend[id] = true
						simPost(simMsg{h: h, m: 0x113, wp: id})
					}
					sim.mu.Unlock()
				}
			}
		}()
		return 1, 0
	case "KillTimer":
		if q := sim.timers[num(a[1])]; q != nil {
			close(q)
			delete(sim.timers, num(a[1]))
		}
		return 1, 0
	case "RegisterHotKey":
		k := [2]int{int(num(a[2])), int(num(a[3]))}
		if sim.taken[k] {
			return 0, 1409
		}
		sim.keys[num(a[1])] = k
		return 1, 0
	case "UnregisterHotKey":
		delete(sim.keys, num(a[1]))
		return 1, 0
	case "MessageBeep":
		sim.beeps++
		return 1, 0
	case "Shell_NotifyIconW":
		n := at[notifyIcon](a[1])
		if n.Size != 976 {
			panic("tray struct")
		}
		switch num(a[0]) {
		case 0:
			sim.icon = true
		case 2:
			sim.icon = false
		case 1:
			if n.Flags&0x10 != 0 {
				sim.balloon = narrow(n.Title[:]) + "|" + narrow(n.Info[:])
			}
			if n.Flags&4 != 0 {
				sim.tip = narrow(n.Tip[:])
			}
		}
		return 1, 0
	case "SHAppBarMessage":
		b := at[appBar](a[1])
		if num(a[0]) == 10 {
			sim.barHide = b.LP == 1
			return 1, 0
		}
		return b2(sim.barHide), 0
	case "ShellExecuteW":
		sim.opened = append(sim.opened, str(a[2]))
		return 42, 0
	case "CreateToolhelp32Snapshot":
		sim.snap, sim.snapAt = nil, 0
		for id := range sim.procs {
			sim.snap = append(sim.snap, id)
		}
		sort.Slice(sim.snap, func(i, j int) bool { return sim.snap[i] < sim.snap[j] })
		return 600, 0
	case "Process32FirstW", "Process32NextW":
		e := at[procEntry](a[1])
		if e.Size != 568 || sim.snapAt >= len(sim.snap) {
			return 0, 18
		}
		e.PID = sim.snap[sim.snapAt]
		e.Exe = [260]uint16{}
		put(e.Exe[:], sim.procs[e.PID])
		sim.snapAt++
		return 1, 0
	case "RegGetValueW", "RegSetKeyValueW", "RegDeleteKeyValueW":
		k := str(a[1]) + `\` + str(a[2])
		switch name {
		case "RegSetKeyValueW":
			sim.reg[k] = slices.Clone(unsafe.Slice(at[byte](a[4]), int(num(a[5]))))
			return 0, 0
		case "RegDeleteKeyValueW":
			delete(sim.reg, k)
			return 0, 0
		}
		val, ok := sim.reg[k]
		for _, m := range sim.mons {
			if q := strings.Split(m.id, "#"); strings.HasPrefix(k, `SYSTEM\CurrentControlSet\Enum\DISPLAY\`+q[1]+`\`+q[2]+`\`) {
				val, ok = m.edid, true
			}
		}
		if !ok {
			return 2, 0
		}
		if q, is := a[5].(unsafe.Pointer); is && q != nil {
			n := at[uint32](a[6])
			copy(unsafe.Slice((*byte)(q), int(*n)), val)
			*n = uint32(len(val))
		}
		return 0, 0
	case "GetMonitorInfoW":
		m, mi := mon(num(a[0])), at[monInfo](a[1])
		if m == nil || mi.Size != 104 {
			return 0, 0
		}
		mi.Mon, mi.Work, mi.Flags = m.rc, m.rc, uint32(b2(m.primary))
		put(mi.Dev[:], m.dev)
		return 1, 0
	case "EnumDisplayDevicesW":
		m, dd := byDev(str(a[0])), at[dispDev](a[2])
		if m == nil || dd.Size != 840 || num(a[3]) != 1 || num(a[1]) > 1 {
			return 0, 0
		}
		if num(a[1]) == 0 { // a monitor that was plugged in before and isn't any more
			put(dd.Str[:], "Old monitor")
			put(dd.ID[:], `\\?\DISPLAY#OLD0001#4&0&0&UID1#{e6f07b5f}`)
			return 1, 0
		}
		dd.Flags = 1
		put(dd.Str[:], m.str)
		put(dd.ID[:], m.id)
		return 1, 0
	case "EnumDisplaySettingsExW":
		m, dm, i := byDev(str(a[0])), at[devMode](a[2]), uint32(num(a[1]))
		if m == nil || dm.Size != 220 {
			return 0, 0
		}
		dm.W, dm.H, dm.Hz = uint32(m.rc.w()), uint32(m.rc.h()), m.hz
		if i != 0xFFFFFFFF {
			if int(i) >= len(m.rates)*2 {
				return 0, 0
			}
			dm.Hz = m.rates[int(i)/2]
			if i%2 == 1 {
				dm.W, dm.H = 1920, 1080
			}
		}
		return 1, 0
	case "ChangeDisplaySettingsExW":
		m, fl := byDev(str(a[0])), num(a[3])
		if q, ok := a[1].(unsafe.Pointer); ok {
			hz := (*devMode)(q).Hz
			if fl == 2 {
				return 0, 0
			}
			m.hz = hz
			if fl == 1 {
				m.regHz = hz
			}
		} else {
			m.hz = m.regHz
		}
		simPost(simMsg{h: hMain, m: 0x7E})
		return 0, 0
	case "GetDisplayConfigBufferSizes":
		*at[uint32](a[1]), *at[uint32](a[2]) = uint32(len(sim.mons)), uint32(len(sim.mons)*2)
		return 0, 0
	case "QueryDisplayConfig":
		ps := unsafe.Slice(at[dcPath](a[2]), len(sim.mons))
		for i := range ps {
			ps[i].Tgt[2] = uint32(i + 1)
		}
		return 0, 0
	case "DisplayConfigGetDeviceInfo":
		h := at[dcHead](a[0])
		m := sim.mons[h.ID-1]
		switch {
		case h.Type == 2 && h.Size == 420:
			put(at[dcName](a[0]).Path[:], strings.ToUpper(m.id))
		case h.Type == 9 && h.Size == 32:
			at[dcColor](a[0]).Value = 1 | uint32(b2(m.hdr))<<1
		default:
			return 87, 0
		}
		return 0, 0
	case "GetNumberOfPhysicalMonitorsFromHMONITOR":
		*at[uint32](a[1]) = 1
		return 1, 0
	case "GetPhysicalMonitorsFromHMONITOR":
		at[physMon](a[2]).H = num(a[0]) + 1000
		return 1, 0
	case "DestroyPhysicalMonitor":
		return 1, 0
	case "GetCurrentPackageFullName":
		if os.Getenv("STORE") != "" {
			return 122, 0
		}
		return 15700, 0
	case "GetCapabilitiesStringLength":
		*at[uint32](a[1]) = uint32(len(mon(num(a[0])-1000).caps) + 1)
		return 1, 0
	case "CapabilitiesRequestAndCapabilitiesReply":
		m := mon(num(a[0]) - 1000)
		s := m.caps
		if m.capReads++; m.capReads%2 == 1 { // sometimes arrives half
			s = s[:len(s)*2/3]
		}
		copy(unsafe.Slice(at[byte](a[1]), int(num(a[2]))), s)
		return 1, 0
	case "GetVCPFeatureAndVCPFeatureReply", "SetVCPFeature":
		m, code := mon(num(a[0])-1000), byte(num(a[1]))
		if name[0] == 'S' {
			val := uint32(num(a[2]))
			if code == 0xEB && m.extra != nil {
				for k, x := range m.extra {
					if val == 0xA1 {
						m.vcp[k] = x
					} else {
						delete(m.vcp, k)
					}
				}
				return 1, 0
			}
			if x := m.vcp[code]; x != nil && !m.deaf[code] {
				x.cur = val
				if code == 0x2D { // the picture mode resets colors and sharpness
					m.vcp[0x16].cur, m.vcp[0x18].cur, m.vcp[0x1A].cur, m.vcp[0x87].cur = 50, 50, 50, 10
				}
			}
			return 1, 0
		}
		x := m.vcp[code]
		if x == nil {
			return 0, 0xC0262584
		}
		*at[uint32](a[3]), *at[uint32](a[4]) = x.cur, x.max
		return 1, 0
	case "RegOpenKeyExW":
		path := str(a[1])
		if sim.regKeys[path] == nil {
			ok := false
			for k := range sim.reg {
				if strings.HasPrefix(k, path+`\`) {
					ok = true
					break
				}
			}
			if !ok {
				return 2, 0 // ERROR_FILE_NOT_FOUND
			}
		}
		sim.next++
		sim.regH[sim.next] = path
		*at[uintptr](a[4]) = sim.next
		return 0, 0
	case "RegEnumKeyExW":
		path := sim.regH[num(a[0])]
		i := int(num(a[1]))
		kids := sim.regKeys[path]
		if i >= len(kids) {
			return 259, 0 // ERROR_NO_MORE_ITEMS
		}
		pn := at[uint32](a[3])
		put(unsafe.Slice(at[uint16](a[2]), int(*pn)), kids[i])
		*pn = uint32(len([]rune(kids[i])))
		return 0, 0
	case "RegCloseKey":
		delete(sim.regH, num(a[0]))
		return 0, 0
	}
	panic("call missing from the simulation: " + name)
}

// simServe is the separate port the tests use to drive the fake screen.
func simServe(port int) {
	q := func(r *http.Request, k string) string { return r.URL.Query().Get(k) }
	n := func(r *http.Request, k string) int { x, _ := strconv.Atoi(q(r, k)); return x }
	http.ListenAndServe(fmt.Sprintf("127.0.0.1:%d", port), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/open":
			simOpen(q(r, "exe"), q(r, "title"), rect{400, 200, 1900, 1200}, q(r, "full") == "1")
		case "/close":
			simClose(q(r, "exe"))
		case "/cursor":
			sim.mu.Lock()
			sim.cur, sim.input = point{int32(n(r, "x")), int32(n(r, "y"))}, simTicks()
			sim.mu.Unlock()
		case "/idle":
			sim.mu.Lock()
			sim.input = simTicks() - uint32(n(r, "s"))*1000
			sim.mu.Unlock()
		case "/key":
			simPost(simMsg{h: hMain, m: 0x312, wp: uintptr(n(r, "i"))})
		case "/use":
			a.mu.Lock()
			m, _ := a.selLocked()
			a.cfg.Usage[m.ID] = int64(n(r, "s"))
			a.mu.Unlock()
		case "/vcp":
			sim.mu.Lock()
			for k, x := range sim.mons[n(r, "m")].vcp {
				fmt.Fprintf(w, "%02X=%d ", k, x.cur)
			}
			sim.mu.Unlock()
		case "/apo":
			b, _ := os.ReadFile(sim.apoDir + "/config/nitdeck.txt")
			w.Write(b)
		case "/unplug": // unplug the device, plug it back in
			ss.mu.Lock()
			ss.gone[q(r, "id")] = n(r, "on") == 1
			ss.mu.Unlock()
		case "/battery":
			ss.mu.Lock()
			ss.wl = [3]int{n(r, "p"), n(r, "c"), n(r, "u")}
			ss.mu.Unlock()
		case "/color":
			ss.mu.Lock()
			fmt.Fprintf(w, "nv=%d mag=%.3f es=%x com=%d", ss.nvCur, ss.mag[0][0], ss.es, len(ss.live))
			ss.mu.Unlock()
		case "/ramp":
			sim.mu.Lock()
			rm := sim.ramp[sim.mons[0].dev]
			sim.mu.Unlock()
			fmt.Fprintf(w, "%d %d %d", rm[0][0]/257, rm[0][10]/257, rm[0][128]/257)
		case "/opened":
			sim.mu.Lock()
			fmt.Fprint(w, strings.Join(sim.opened, "\n"))
			sim.mu.Unlock()
		case "/token":
			fmt.Fprint(w, a.token)
		case "/shot":
			sim.mu.Lock()
			im := simShot(sim.mons[n(r, "m")].rc, true)
			sim.mu.Unlock()
			png.Encode(w, im)
		case "/px":
			sim.mu.Lock()
			x, y := int32(n(r, "x")), int32(n(r, "y"))
			c := simShot(rect{x, y, x + 1, y + 1}, true).Pix
			sim.mu.Unlock()
			fmt.Fprint(w, c[0], " ", c[1], " ", c[2])
		case "/info":
			sim.mu.Lock()
			fmt.Fprintf(w, "layers=%d visible=%d balloon=%q tip=%q beeps=%d power=%v hz=%d", len(simLayers(false)), len(simLayers(true)), sim.balloon, sim.tip, sim.beeps, sim.power, sim.mons[0].hz)
			sim.mu.Unlock()
		}
	}))
}
func runCmd(name string, args ...string) error {
	sim.mu.Lock()
	sim.opened = append(sim.opened, "CMD "+name+" "+strings.Join(args, " "))
	sim.mu.Unlock()
	return nil
}
func openTarget(target string) {
	sim.mu.Lock()
	sim.opened = append(sim.opened, "OPEN "+target)
	sim.mu.Unlock()
}

func init() {
	if k := os.Getenv("SIM"); k != "" {
		simSetup(k)
		sim.input = simTicks()
		go simServe(8766)
	}
}
