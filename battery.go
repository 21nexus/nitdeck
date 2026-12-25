package main

// Battery level of wireless devices. Only the ones connected wirelessly are listed, a device on its cable is left out.
// The only thing sent is the "how full are you" question, no setting is changed. Nothing is asked during a protected game.

import (
	"sort"
	"strings"
	"sync"
	"time"
	"unsafe"
)

type battery struct {
	Kind   string `json:"kind"` // mouse, keyboard, headset, other
	Name   string `json:"name"`
	Pct    int    `json:"pct"`
	Charge bool   `json:"charge"`
	Sleep  bool   `json:"sleep"` // asleep, this is the last known value
	key    string
	seen   time.Time
}

var batt struct {
	sync.Mutex
	list []battery
	at   time.Time
	busy bool
}

// 65-byte feature report: [0]=0 report id, [3]=2, [4]=2, [6]=0x83 "status".
// Answer: [1]=0xA1 done, [6]=0x83, [7]=charging, [8]=percent.
const wlVendor = "36a7"

var wlCable = map[string]bool{"a869": true, "a861": true} // mouse on its cable
var wlNames = map[string]string{
	"a868": "WLmouse Beast X Mini Pro",
	"a887": "WLmouse Beast X",
	"a880": "WLmouse Beast X Max",
	"a856": "WLmouse Beast X V2",
	"a860": "WLmouse Beast G",
}

type hidCaps struct {
	Usage, Page      uint16
	In, Out, Feature uint16
	_                [17]uint16
	_                [10]uint16
}

var _ [64 - unsafe.Sizeof(hidCaps{})]byte

// multiSZ splits the list of strings Windows returns in one block.
func multiSZ(b []uint16) (l []string) {
	for len(b) > 0 && b[0] != 0 {
		s := narrow(b)
		l = append(l, s)
		b = b[min(len(b), len(wide(s))):]
	}
	return
}
func hidPaths() []string {
	var g guid
	call(hidDll, "HidD_GetHidGuid", p(&g))
	var n uint32
	if call(cfgmgr, "CM_Get_Device_Interface_List_SizeW", p(&n), p(&g), 0, 0) != 0 || n < 2 {
		return nil
	}
	b := make([]uint16, n+64)
	if call(cfgmgr, "CM_Get_Device_Interface_ListW", p(&g), 0, p(&b[0]), len(b), 0) != 0 {
		return nil
	}
	return multiSZ(b)
}
func between(s, after string, n int) string {
	i := strings.Index(s, after)
	if i < 0 || i+len(after)+n > len(s) {
		return ""
	}
	return s[i+len(after) : i+len(after)+n]
}

const badHandle = ^uintptr(0)

func openHID(path string, access uint32) uintptr {
	return call(kernel32, "CreateFileW", wp(path), access, 3, 0, 3, 0, 0)
}
func capsOf(h uintptr) (c hidCaps, ok bool) {
	var pre uintptr
	if byte(call(hidDll, "HidD_GetPreparsedData", h, p(&pre))) == 0 {
		return
	}
	defer call(hidDll, "HidD_FreePreparsedData", pre)
	return c, uint32(call(hidDll, "HidP_GetCaps", pre, p(&c))) == 0x00110000
}

// wlRead asks for the battery of the mouse behind the receiver.
func wlRead(path string) (pct int, charge, asleep, ok bool) {
	h := openHID(path, 0xC0000000)
	if h == badHandle { // if another program holds it, opening without access rights is enough to ask
		if h = openHID(path, 0); h == badHandle {
			return
		}
	}
	defer call(kernel32, "CloseHandle", h)
	c, good := capsOf(h)
	if !good || c.Page != 0xFFFF || c.Usage != 0 || c.Feature < 9 || c.Feature > 65 {
		return
	}
	for try := 0; try < 3; try++ {
		var q [65]byte
		q[3], q[4], q[6] = 2, 2, 0x83
		if byte(call(hidDll, "HidD_SetFeature", h, p(&q), int(c.Feature))) == 0 {
			return
		}
		pause(60)
		var r [65]byte
		if byte(call(hidDll, "HidD_GetFeature", h, p(&r), int(c.Feature))) == 0 {
			return
		}
		if r[1] == 0xA1 && r[6] == 0x83 && r[8] >= 1 && r[8] <= 100 {
			return int(r[8]), r[7] == 1, false, true
		}
		asleep = true // receiver plugged in, mouse not answering
		pause(60)
	}
	return
}
func wlBatteries() (out []battery) {
	done := map[string]bool{}
	for _, path := range hidPaths() {
		low := strings.ToLower(path)
		pid := between(low, "pid_", 4)
		if between(low, "vid_", 4) != wlVendor || wlCable[pid] || done[pid] {
			continue
		}
		pct, ch, asleep, ok := wlRead(path)
		if !ok && !asleep {
			continue
		}
		done[pid] = true
		name := wlNames[pid]
		if name == "" {
			name = "WLmouse"
		}
		out = append(out, battery{Kind: "mouse", Name: name, Pct: pct, Charge: ch, Sleep: asleep && !ok, key: "wl" + pid})
	}
	return
}

// Same value as on the Settings page of Windows.
type propKey struct {
	ID  guid
	Pid uint32
}

func mkKey(g string, pid uint32) *propKey { return &propKey{*newGuid(g), pid} }

var (
	keyBattery   = mkKey("{104EA319-6EE2-4701-BD47-8DDBF425BBE5}", 2)
	keyConnected = mkKey("{83DA6326-97A6-4088-9453-A1923F573B29}", 15)
	keyFriendly  = mkKey("{A45C254E-DF1C-4EFD-8020-67D146A850E0}", 14)
	keyDesc      = mkKey("{A45C254E-DF1C-4EFD-8020-67D146A850E0}", 2)
	keyClass     = mkKey("{A45C254E-DF1C-4EFD-8020-67D146A850E0}", 9)
	keyContainer = mkKey("{8C7ED206-3F8A-4827-B3AB-AE9E1FAEFC6C}", 2)
)

func devProp(inst uint32, k *propKey) []byte {
	b := make([]byte, 1024)
	n, t := uint32(len(b)), uint32(0)
	if uint32(call(cfgmgr, "CM_Get_DevNode_PropertyW", inst, p(k), p(&t), p(&b[0]), p(&n), 0)) != 0 || t == 0 {
		return nil
	}
	return b[:min(int(n), len(b))]
}
func devText(inst uint32, k *propKey) string {
	b := devProp(inst, k)
	if len(b) < 2 {
		return ""
	}
	return narrow(unsafe.Slice((*uint16)(unsafe.Pointer(&b[0])), len(b)/2))
}

// devices returns the ids of the connected devices under a path ("BTHENUM", "HID"...).
func devices(enum string) []string {
	var n uint32
	const flags = 0x101 // FILTER_ENUMERATOR | FILTER_PRESENT
	if uint32(call(cfgmgr, "CM_Get_Device_ID_List_SizeW", p(&n), wp(enum), flags)) != 0 || n < 2 {
		return nil
	}
	b := make([]uint16, n+64)
	if uint32(call(cfgmgr, "CM_Get_Device_ID_ListW", wp(enum), p(&b[0]), len(b), flags)) != 0 {
		return nil
	}
	return multiSZ(b)
}
func locate(id string) (inst uint32, ok bool) {
	return inst, uint32(call(cfgmgr, "CM_Locate_DevNodeW", p(&inst), wp(id), 0)) == 0
}

var kindWords = []struct {
	kind  string
	words []string
}{
	{"headset", []string{"hands-free", "headset", "headphone", "buds", "airpods", "earbuds", "wh-1000", "wf-1000", "soundcore", "arctis", "handsfree"}},
	{"keyboard", []string{"keyboard", "keychron", "mx keys", " kb"}},
	{"mouse", []string{"mouse", "mx master", "mx anywhere", "trackball"}},
}

func kindOf(name string, classes map[string]bool) string {
	low := strings.ToLower(name)
	for _, k := range kindWords {
		for _, w := range k.words {
			if strings.Contains(low, w) {
				return k.kind
			}
		}
	}
	switch { // if the name doesn't tell, see what Windows counts the devices in that box as
	case classes["AudioEndpoint"] || classes["MEDIA"]:
		return "headset"
	case classes["Mouse"]:
		return "mouse"
	case classes["Keyboard"]:
		return "keyboard"
	}
	return "other"
}

func btBatteries() (out []battery) {
	type found struct {
		name, box string
		pct       int
	}
	var fs []found
	for _, en := range []string{"BTHENUM", "BTHLE", "BTHLEDEVICE", "BTHHFENUM"} {
		for _, id := range devices(en) {
			inst, ok := locate(id)
			if !ok {
				continue
			}
			b := devProp(inst, keyBattery)
			if len(b) < 1 || b[0] > 100 {
				continue
			}
			if c := devProp(inst, keyConnected); len(c) > 0 && c[0] == 0 { // paired but not connected
				continue
			}
			name := devText(inst, keyFriendly)
			if name == "" {
				name = devText(inst, keyDesc)
			}
			fs = append(fs, found{name, string(devProp(inst, keyContainer)), int(b[0])})
		}
	}
	if len(fs) == 0 {
		return nil
	}
	classes := map[string]map[string]bool{}
	for _, en := range []string{"HID", "BTHENUM", "BTHHFENUM", "SWD"} {
		for _, id := range devices(en) {
			if inst, ok := locate(id); ok {
				if box := string(devProp(inst, keyContainer)); box != "" {
					if classes[box] == nil {
						classes[box] = map[string]bool{}
					}
					classes[box][devText(inst, keyClass)] = true
				}
			}
		}
	}
	done := map[string]bool{}
	for _, f := range fs {
		k := f.box
		if k == "" {
			k = f.name
		}
		if done[k] { // a headset shows up twice, once for music and once for hands-free
			continue
		}
		done[k] = true
		name := f.name
		for _, cut := range []string{" Hands-Free AG", " Hands-Free", " Stereo", " Avrcp Transport"} {
			name = strings.TrimSuffix(name, cut)
		}
		out = append(out, battery{Kind: kindOf(f.name, classes[f.box]), Name: name, Pct: f.pct, key: "bt" + k})
	}
	return
}

func readBatteries() {
	if guard.on.Load() { // nothing is asked of the devices during a protected game
		return
	}
	batt.Lock()
	if batt.busy {
		batt.Unlock()
		return
	}
	batt.busy = true
	old := batt.list
	batt.Unlock()
	now := time.Now()
	l := append(wlBatteries(), btBatteries()...)
	var out []battery
	for _, b := range l {
		b.seen = now
		if b.Sleep { // a sleeping mouse shows its last value, if there is none it isn't listed
			ok := false
			for _, o := range old {
				if o.key == b.key {
					b.Pct, b.seen, ok = o.Pct, o.seen, true
				}
			}
			if !ok || now.Sub(b.seen) > 12*time.Hour {
				continue
			}
		}
		out = append(out, b)
	}
	order := map[string]int{"mouse": 0, "keyboard": 1, "headset": 2, "other": 3}
	sort.SliceStable(out, func(i, j int) bool { return order[out[i].Kind] < order[out[j].Kind] })
	batt.Lock()
	if len(out) != len(old) {
		logf("wireless devices: %d", len(out))
	}
	batt.list, batt.at, batt.busy = out, now, false
	batt.Unlock()
}
func batteries() []battery {
	batt.Lock()
	defer batt.Unlock()
	if batt.list == nil {
		return []battery{}
	}
	return batt.list
}
func batteryLoop() {
	pause(1500)
	for {
		safe(readBatteries)
		pause(45000)
	}
}
