//go:build !windows || sim

package main

// Imitation of Windows audio, HID and the graphics driver. Not part of the exe.

import (
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
	"sync"
	"time"
	"unsafe"
)

type simVol struct {
	v    float32
	mute int32
}
type simObj struct {
	kind, dev string // enum, dev, vol, meter, client, mgr, list, ctl, ctl2, app
	ref       int
}

var ss = struct {
	mu    sync.Mutex
	live  map[*simObj]bool
	mem   map[unsafe.Pointer][]uint16
	vol   map[string]*simVol
	gone  map[string]bool // unplugged device
	nvOn  bool
	nvCur int32
	mag   [5][5]float32
	wl    [3]int // percent, charging, asleep
	wlSet [][]byte
	hidOp int
	es    uint32
	apps  []string
}{live: map[*simObj]bool{}, mem: map[unsafe.Pointer][]uint16{}, vol: map[string]*simVol{}, gone: map[string]bool{}}

const (
	gOut   = "{11111111-aaaa-4bbb-8ccc-000000000001}"
	gMic   = "{11111111-aaaa-4bbb-8ccc-000000000002}"
	gSpk   = "{11111111-aaaa-4bbb-8ccc-000000000003}"
	gCabIn = "{11111111-aaaa-4bbb-8ccc-000000000004}"
	gCabOu = "{11111111-aaaa-4bbb-8ccc-000000000005}"
	gCam   = "{11111111-aaaa-4bbb-8ccc-000000000006}"
)

func simAudioSetup() {
	ss.mu.Lock()
	ss.vol, ss.gone = map[string]*simVol{}, map[string]bool{}
	ss.nvOn, ss.nvCur, ss.mag, ss.wl, ss.wlSet, ss.hidOp = os.Getenv("NV") != "", 50, satMatrix(100), [3]int{82, 0, 0}, nil, 0
	ss.apps = []string{"windows", "discord.exe", "spotify.exe", "robloxplayerbeta.exe"}
	ss.mu.Unlock()
	simAudio(gOut, true, "Headphones", "Scarlett Solo 4th Gen", 1)
	simAudio(gSpk, true, "Speakers", "Realtek(R) Audio", 1)
	simAudio(gMic, false, "Analogue 1 + 2", "Scarlett Solo 4th Gen", 1)
	simAudio(gCam, false, "Microphone", "HD Webcam", 8)
	if os.Getenv("NOCABLE") == "" {
		simAudio(gCabIn, true, "CABLE Input", "VB-Audio Virtual Cable", 1)
		simAudio(gCabOu, false, "CABLE Output", "VB-Audio Virtual Cable", 1)
	}
	usb := `SYSTEM\CurrentControlSet\Enum\USB`
	sim.regKeys[usb] = []string{"VID_36A7&PID_A868", "VID_1235&PID_8218", "VID_1235&PID_8218&MI_00"}
	sim.regKeys[usb+`\VID_1235&PID_8218`] = []string{"S1ABC"}
	sim.regKeys[usb+`\VID_1235&PID_8218&MI_00`] = []string{"6&1"}
	sim.reg[usb+`\VID_1235&PID_8218\S1ABC\Service`] = u16le("usbccgp")
	sim.reg[usb+`\VID_1235&PID_8218&MI_00\6&1\Service`] = u16le("usbaudio2")
}

// simAudio adds an audio device to the registry.
func simAudio(guid string, render bool, conn, card string, state uint32) {
	root := mmCapture
	if render {
		root = mmRender
	}
	sim.regKeys[root] = append(sim.regKeys[root], guid)
	sim.reg[root+`\`+guid+`\DeviceState`] = u32le(state)
	sim.reg[root+`\`+guid+`\Properties\`+propConn] = u16le(conn)
	sim.reg[root+`\`+guid+`\Properties\`+propCard] = u16le(card)
}
func elevate(exe, args string) {
	sim.mu.Lock()
	sim.opened = append(sim.opened, "ADMIN "+exe+" "+args)
	sim.mu.Unlock()
}

// floatFormat is 32-bit float at the given rate and channel count.
func floatFormat(rate, ch int, mask [2]uint16) *waveFmt {
	al := uint16(ch * 4)
	return &waveFmt{Tag: 0xFFFE, Ch: uint16(ch), Rate: uint32(rate), Avg: uint32(rate) * uint32(al), Align: al, Bit: 32, Extra: 22, Valid: 32, Mask: mask, Sub: *newGuid("{00000003-0000-0010-8000-00AA00389B71}")}
}
func newObj(kind, dev string) *simObj {
	o := &simObj{kind: kind, dev: dev, ref: 1}
	ss.live[o] = true
	return o
}
func give(x any, o *simObj) { *at[unsafe.Pointer](x) = unsafe.Pointer(o) }
func simV(id string) *simVol {
	if ss.vol[id] == nil {
		ss.vol[id] = &simVol{v: .72}
	}
	return ss.vol[id]
}
func comCall(q unsafe.Pointer, i int, a ...any) uint32 {
	for _, x := range a {
		num(x)
	}
	ss.mu.Lock()
	defer ss.mu.Unlock()
	o := (*simObj)(q)
	if !ss.live[o] {
		panic("released COM object: " + o.kind)
	}
	const gone = 0x88890004
	if i == fnRelease {
		if o.ref--; o.ref == 0 {
			delete(ss.live, o)
		}
		return 0
	}
	id := o.dev
	if g := strings.Index(id, "}.{"); g > 0 {
		id = id[g+2:]
	}
	if ss.gone[id] && o.kind != "enum" {
		return gone
	}
	iid := func(k int) guid { return *at[guid](a[k]) }
	switch fmt.Sprint(o.kind, i) {
	case fmt.Sprint("enum", enDefault):
		if num(a[0]) == 0 {
			give(a[2], newObj("dev", "{0.0.0.00000000}."+gOut))
		} else {
			give(a[2], newObj("dev", "{0.0.1.00000000}."+gMic))
		}
	case fmt.Sprint("enum", enDevice):
		s := str(a[0])
		if g := strings.Index(s, "}.{"); g < 0 || ss.gone[s[g+2:]] {
			return 0x80070490
		}
		give(a[1], newObj("dev", s))
	case fmt.Sprint("dev", devGetID):
		u := wide(o.dev)
		ss.mem[unsafe.Pointer(&u[0])] = u
		*at[unsafe.Pointer](a[0]) = unsafe.Pointer(&u[0])
	case fmt.Sprint("dev", devActivate):
		k := map[guid]string{*iidVolume: "vol", *iidMeter: "meter", *iidClient: "client", *iidSessMgr: "mgr"}[iid(0)]
		if k == "" {
			return 0x80004002
		}
		give(a[3], newObj(k, o.dev))
	case fmt.Sprint("vol", volSet), fmt.Sprint("app", simSet):
		v := a[0].(float32)
		if v < 0 || v > 1 {
			return 0x80070057
		}
		simV(o.dev).v = v
	case fmt.Sprint("vol", volGet), fmt.Sprint("app", simGet):
		*at[float32](a[0]) = simV(o.dev).v
	case fmt.Sprint("vol", volSetMute), fmt.Sprint("app", simSetMute):
		simV(o.dev).mute = int32(num(a[0]))
	case fmt.Sprint("vol", volGetMute), fmt.Sprint("app", simGetMute):
		*at[int32](a[0]) = simV(o.dev).mute
	case fmt.Sprint("meter", metCount):
		n := uint32(2)
		if strings.HasSuffix(o.dev, gMic) {
			n = 4
		}
		*at[uint32](a[0]) = n
	case fmt.Sprint("meter", metPeaks):
		p := unsafe.Slice(at[float32](a[1]), int(num(a[0])))
		t := float64(time.Now().UnixMilli()) / 1000
		for k := range p {
			h := float64(len(o.dev)*7%11) + float64(k)*.13
			p[k] = simV(o.dev).v * float32(.25+.45*math.Abs(math.Sin(t*2.3+h))*math.Abs(math.Sin(t*5.1+h*2)))
		}
	case fmt.Sprint("mgr", mgrSessions):
		give(a[0], newObj("list", o.dev))
	case fmt.Sprint("list", lstCount):
		*at[int32](a[0]) = int32(len(ss.apps))
	case fmt.Sprint("list", lstItem):
		give(a[1], newObj("ctl", ss.apps[int(num(a[0]))]))
	case fmt.Sprint("ctl", fnQuery):
		k := map[guid]string{*iidSessCtl2: "ctl2", *iidSimple: "app", *iidMeter: "meter"}[iid(0)]
		if k == "" {
			return 0x80004002
		}
		give(a[1], newObj(k, o.dev))
	case fmt.Sprint("ctl", ctlState):
		*at[int32](a[0]) = 1
	case fmt.Sprint("ctl2", ctlPid):
		for k, n := range sim.procs {
			if n == o.dev {
				*at[uint32](a[0]) = k
			}
		}
	case fmt.Sprint("ctl2", ctlSystem):
		if o.dev == "windows" {
			return 0
		}
		return 1
	case fmt.Sprint("client", cliFormat):
		ch, mask := 2, [2]uint16{3, 0}
		if strings.HasSuffix(o.dev, gMic) {
			ch, mask = 4, [2]uint16{0x33, 0}
		}
		f := floatFormat(48000, ch, mask)
		u := make([]uint16, 20)
		*(*waveFmt)(unsafe.Pointer(&u[0])) = *f
		ss.mem[unsafe.Pointer(&u[0])] = u
		*at[unsafe.Pointer](a[0]) = unsafe.Pointer(&u[0])
	default:
		panic(fmt.Sprint("COM call missing from the simulation: ", o.kind, " ", i))
	}
	return 0
}

// ptrCall: here the function address is the NvAPI id itself.
func ptrCall(fn uintptr, a ...any) uint32 {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	switch uint32(fn) {
	case nvInit:
	case nvEnum:
		if num(a[0]) > 1 {
			return 0xFFFFFFF9
		}
		*at[uintptr](a[1]) = num(a[0]) + 40
	case nvName:
		b := at[[64]byte](a[1])
		copy(b[:], fmt.Sprintf(`\\.\DISPLAY%d`, num(a[0])-39)+"\x00")
	case nvGetDVC, nvSetDVC:
		d := at[dvcInfo](a[2])
		if d.Ver != 0x10014 || num(a[1]) != 0 {
			return 0xFFFFFFF7
		}
		if uint32(fn) == nvGetDVC {
			d.Cur, d.Min, d.Max, d.Def = ss.nvCur, 0, 100, 50
		} else {
			ss.nvCur = d.Cur
		}
	default:
		panic("NvAPI")
	}
	return 0
}

type simNode struct {
	enum, id, name, class, box string
	batt                       int
	conn                       int
}

var simNodes = []simNode{
	{"BTHENUM", `BTHENUM\{0000111E}_LOCALMFG&0002\7&1`, "WH-1000XM4 Hands-Free AG", "MEDIA", "AAAA", 70, 1},
	{"BTHENUM", `BTHENUM\{0000110B}_LOCALMFG&0002\7&2`, "WH-1000XM4 Stereo", "MEDIA", "AAAA", 70, 1},
	{"BTHLE", `BTHLE\DEV_112233445566\7&3`, "K3 Max", "Bluetooth", "BBBB", 45, 1},
	{"BTHENUM", `BTHENUM\DEV_99\7&4`, "JBL Tune", "Bluetooth", "CCCC", 90, 0},
	{"HID", `HID\{00001812}\8&5`, "HID Keyboard Device", "Keyboard", "BBBB", -1, -1},
}
var simHid = []string{
	`\\?\HID#VID_36A7&PID_A868&MI_00#8&1#{4d1e55b2}`, `\\?\HID#VID_36A7&PID_A868&MI_01&Col05#8&2#{4d1e55b2}`,
	`\\?\HID#VID_36A7&PID_A869&MI_01&Col05#8&3#{4d1e55b2}`, `\\?\HID#VID_046D&PID_C33A&MI_00#8&4#{4d1e55b2}`}

// simExtra answers the calls the main imitation doesn't know.
func simExtra(d dll, name string, a []any) (r uintptr, ok bool) {
	ok = true
	multi := func(l []string) []uint16 {
		var u []uint16
		for _, s := range l {
			u = append(u, wide(s)...)
		}
		return append(u, 0)
	}
	pick := func(enum string) (l []string) {
		for _, n := range simNodes {
			if n.enum == enum {
				l = append(l, n.id)
			}
		}
		return
	}
	ss.mu.Lock()
	defer ss.mu.Unlock()
	switch name {
	case "CoInitializeEx", "HidD_FreePreparsedData", "HidD_GetHidGuid":
	case "MagInitialize", "MagUninitialize":
		r = 1
	case "CoCreateInstance":
		if *at[guid](a[0]) != *clsEnum || *at[guid](a[3]) != *iidEnum {
			return 0x80040154, true
		}
		give(a[4], newObj("enum", ""))
	case "CoTaskMemFree":
		q := a[0].(unsafe.Pointer)
		if ss.mem[q] == nil {
			panic("CoTaskMemFree: unknown memory")
		}
		delete(ss.mem, q)
	case "SetThreadExecutionState":
		ss.es = uint32(num(a[0]))
	case "MagSetFullscreenColorEffect":
		ss.mag, r = *at[[5][5]float32](a[0]), 1
	case "nvapi_QueryInterface":
		r = num(a[0])
	case "CM_Get_Device_Interface_List_SizeW":
		*at[uint32](a[0]) = uint32(len(multi(simHid)))
	case "CM_Get_Device_Interface_ListW":
		copy(unsafe.Slice(at[uint16](a[2]), int(num(a[3]))), multi(simHid))
	case "CreateFileW":
		ss.hidOp++
		for i, h := range simHid {
			if h == str(a[0]) {
				return uintptr(700 + i), true
			}
		}
		r = badHandle
	case "HidD_GetPreparsedData":
		*at[uintptr](a[1]) = num(a[0])
		r = 1
	case "HidP_GetCaps":
		c := at[hidCaps](a[1])
		if strings.Contains(simHid[num(a[0])-700], "Col05") {
			c.Page, c.Usage, c.Feature = 0xFFFF, 0, 65
		} else {
			c.Page, c.Usage = 1, 2
		}
		r = 0x00110000
	case "HidD_SetFeature":
		ss.wlSet = append(ss.wlSet, slices.Clone(unsafe.Slice(at[byte](a[1]), int(num(a[2])))))
		r = 1
	case "HidD_GetFeature":
		b := unsafe.Slice(at[byte](a[1]), int(num(a[2])))
		q := ss.wlSet[len(ss.wlSet)-1]
		copy(b, q)
		b[1] = 0xA1
		if ss.wl[2] != 0 {
			b[1] = 0xA4
		}
		b[7], b[8] = byte(ss.wl[1]), byte(ss.wl[0])
		r = 1
	case "CM_Get_Device_ID_List_SizeW":
		*at[uint32](a[0]) = uint32(len(multi(pick(str(a[1])))))
	case "CM_Get_Device_ID_ListW":
		copy(unsafe.Slice(at[uint16](a[1]), int(num(a[2]))), multi(pick(str(a[0]))))
	case "CM_Locate_DevNodeW":
		r = 13
		for i, n := range simNodes {
			if n.id == str(a[1]) {
				*at[uint32](a[0]), r = uint32(i+1), 0
			}
		}
	case "CM_Get_DevNode_PropertyW":
		n, k := simNodes[num(a[0])-1], *at[propKey](a[1])
		var b []byte
		switch k {
		case *keyBattery:
			if n.batt >= 0 {
				b = []byte{byte(n.batt)}
			}
		case *keyConnected:
			if n.conn == 0 {
				b = []byte{0}
			} else if n.conn == 1 {
				b = []byte{255}
			}
		case *keyFriendly:
			b = u16le(n.name)
		case *keyClass:
			b = u16le(n.class)
		case *keyContainer:
			b = []byte(n.box)
		}
		if b == nil {
			return 0x25, true
		}
		*at[uint32](a[2]) = 1
		copy(unsafe.Slice(at[byte](a[3]), 1024), b)
		*at[uint32](a[4]) = uint32(len(b))
	default:
		return 0, false
	}
	return r, true
}
