package main

// Windows sound levels: device and app volumes, live meters.
// All COM calls happen on one thread.

import (
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
	"unsafe"
)

var (
	clsEnum     = newGuid("{BCDE0395-E52F-467C-8E3D-C4579291692E}")
	iidEnum     = newGuid("{A95664D2-9614-4F35-A746-DE8DB63617E6}")
	iidClient   = newGuid("{1CB9AD4C-DBFA-4C32-B178-C2F568A703B2}")
	iidVolume   = newGuid("{5CDF2C82-841E-4546-9722-0CF74078229A}")
	iidMeter    = newGuid("{C02216F6-8C67-4B5B-9D00-D008E73E0064}")
	iidSessMgr  = newGuid("{77AA99A0-1BD6-484F-8BC7-2C654C9A9B6F}")
	iidSessCtl2 = newGuid("{BFB7FF88-7239-4FC9-8FA2-07C950BE9C6D}")
	iidSimple   = newGuid("{87CE5498-68D6-44E5-9215-6DA47EF883D8}")
)

// Order of the functions in the interfaces (mmdeviceapi.h, endpointvolume.h, audiopolicy.h, audioclient.h)
const (
	fnQuery, fnRelease                     = 0, 2
	enDefault, enDevice                    = 4, 5
	devActivate, devGetID                  = 3, 5
	volSet, volGet, volSetMute, volGetMute = 7, 9, 14, 15
	metPeak, metCount, metPeaks            = 3, 4, 5
	mgrSessions                            = 5
	lstCount, lstItem                      = 3, 4
	ctlState, ctlPid, ctlSystem            = 3, 14, 15
	simSet, simGet, simSetMute, simGetMute = 3, 4, 5, 6
	cliFormat                              = 8
)

type obj = unsafe.Pointer

func drop(o obj) {
	if o != nil {
		comCall(o, fnRelease)
	}
}
func okHR(hr uint32) bool { return hr&0x80000000 == 0 }

func comInit() { call(ole32, "CoInitializeEx", 0, 0) } // multithreaded
func enumerator() obj {
	var e obj
	if !okHR(uint32(call(ole32, "CoCreateInstance", p(clsEnum), 0, 23, p(iidEnum), p(&e)))) {
		return nil
	}
	return e
}
func openEndpoint(e obj, id string) obj {
	var d obj
	if e == nil || !okHR(comCall(e, enDevice, wp(id), p(&d))) {
		return nil
	}
	return d
}
func activate(d obj, iid *guid) obj {
	var o obj
	if d == nil || !okHR(comCall(d, devActivate, p(iid), 23, 0, p(&o))) {
		return nil
	}
	return o
}
func query(o obj, iid *guid) obj {
	var q obj
	if o == nil || !okHR(comCall(o, fnQuery, p(iid), p(&q))) {
		return nil
	}
	return q
}
func defaultID(e obj, flow int) string {
	var d, s obj
	if e == nil || !okHR(comCall(e, enDefault, flow, 0, p(&d))) || d == nil {
		return ""
	}
	defer drop(d)
	if !okHR(comCall(d, devGetID, p(&s))) {
		return ""
	}
	id := pwstr(s)
	call(ole32, "CoTaskMemFree", s)
	return id
}

type strip struct {
	ID    string  `json:"id"`
	Name  string  `json:"name"`
	Kind  string  `json:"kind"` // out, in, app
	Vol   int     `json:"vol"`  // 0..100
	Mute  bool    `json:"mute"`
	Peak  float64 `json:"peak"`
	Peak2 float64 `json:"peak2"`
	Focus bool    `json:"focus"`
	Def   bool    `json:"def"`
	Rate  int     `json:"rate"`
	Ch    int     `json:"ch"`
	vol   obj
	met   obj
	app   bool
}

var audio struct {
	once sync.Once
	ch   chan func()
	enum obj
	list []*strip
	at   time.Time
}

// audioDo runs f on the audio thread and waits for it.
func audioDo(f func()) {
	audio.once.Do(func() {
		audio.ch = make(chan func(), 16)
		go func() {
			runtime.LockOSThread()
			comInit()
			audio.enum = enumerator()
			for f := range audio.ch {
				safe(f)
			}
		}()
	})
	done := make(chan struct{})
	audio.ch <- func() { defer close(done); f() }
	<-done
}
func (s *strip) close() { drop(s.vol); drop(s.met); s.vol, s.met = nil, nil }

// openStrip opens the volume and meter interfaces of an audio device.
func openStrip(d audioDev, kind string) *strip {
	dev := openEndpoint(audio.enum, d.endpoint())
	if dev == nil {
		return nil
	}
	defer drop(dev)
	s := &strip{ID: d.ID, Name: d.Full, Kind: kind, Focus: d.Focus, vol: activate(dev, iidVolume), met: activate(dev, iidMeter)}
	if c := activate(dev, iidClient); c != nil {
		if f := mixFormat(c); f != nil {
			s.Rate, s.Ch = int(f.Rate), int(f.Ch)
		}
		drop(c)
	}
	flow := 1
	if d.Render {
		flow = 0
	}
	s.Def = strings.EqualFold(defaultID(audio.enum, flow), d.endpoint())
	if s.vol == nil {
		s.close()
		return nil
	}
	return s
}

// openAppStrips finds the apps playing through the headphones.
func openAppStrips(d audioDev, names map[uint32]string) []*strip {
	dev := openEndpoint(audio.enum, d.endpoint())
	if dev == nil {
		return nil
	}
	defer drop(dev)
	mgr := activate(dev, iidSessMgr)
	if mgr == nil {
		return nil
	}
	defer drop(mgr)
	var l obj
	if !okHR(comCall(mgr, mgrSessions, p(&l))) || l == nil {
		return nil
	}
	defer drop(l)
	var n int32
	comCall(l, lstCount, p(&n))
	by := map[string]*strip{}
	for i := 0; i < int(n) && i < 64; i++ {
		var c obj
		if !okHR(comCall(l, lstItem, i, p(&c))) || c == nil {
			continue
		}
		c2 := query(c, iidSessCtl2)
		var state int32
		var pid uint32
		comCall(c, ctlState, p(&state))
		if c2 != nil {
			comCall(c2, ctlPid, p(&pid))
			sys := comCall(c2, ctlSystem) == 0
			drop(c2)
			exe := strings.ToLower(names[pid])
			if sys {
				exe = "windows"
			}
			if state != 2 && exe != "" && by[exe] == nil {
				s := &strip{ID: exe, Name: appName(exe), Kind: "app", app: true, vol: query(c, iidSimple), met: query(c, iidMeter)}
				if s.vol != nil {
					by[exe] = s
				} else {
					s.close()
				}
			}
		}
		drop(c)
	}
	var out []*strip
	for _, s := range by {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
func appName(exe string) string {
	if exe == "windows" {
		return "Windows"
	}
	if g, ok := knownByExe[exe]; ok {
		return g.Name
	}
	s := strings.TrimSuffix(filepath.Base(exe), ".exe")
	if s == "" {
		return exe
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// readMixer refreshes the strips and reads the meters. The device list is renewed every 2 seconds.
func (a *app) readMixer() []strip {
	a.mu.Lock()
	m := a.cfg.Mix
	a.mu.Unlock()
	out := []strip{}
	audioDo(func() {
		if time.Since(audio.at) > 2*time.Second/time.Duration(speed) {
			devs, names := audioDevices(), refreshProcs(2*time.Second)
			for _, s := range audio.list {
				s.close()
			}
			audio.list, audio.at = nil, time.Now()
			if d, ok := m.Out.device(devs, true); ok {
				if s := openStrip(d, "out"); s != nil {
					audio.list = append(audio.list, s)
				}
				audio.list = append(audio.list, openAppStrips(d, names)...)
			}
			if d, ok := m.In.device(devs, false); ok {
				if s := openStrip(d, "in"); s != nil {
					audio.list = append(audio.list, s)
				}
			}
		}
		for _, s := range audio.list {
			s.read()
			out = append(out, *s)
		}
	})
	return out
}
func (s *strip) read() {
	var v float32
	var m int32
	if s.app {
		comCall(s.vol, simGet, p(&v))
		comCall(s.vol, simGetMute, p(&m))
	} else {
		comCall(s.vol, volGet, p(&v))
		comCall(s.vol, volGetMute, p(&m))
	}
	s.Vol, s.Mute = int(math.Round(float64(v)*100)), m != 0
	s.Peak, s.Peak2 = 0, 0
	if s.met == nil {
		return
	}
	var n uint32
	comCall(s.met, metCount, p(&n))
	if n >= 2 && n <= 32 {
		pk := make([]float32, n)
		if okHR(comCall(s.met, metPeaks, n, p(&pk[0]))) {
			s.Peak, s.Peak2 = float64(pk[0]), float64(pk[1])
			return
		}
	}
	var one float32
	comCall(s.met, metPeak, p(&one))
	s.Peak, s.Peak2 = float64(one), float64(one)
}

// writeStrip changes the volume or mute of a strip. v < 0: mute only.
func writeStrip(id string, v int, mute bool) error {
	err := errors.New("This sound channel is gone")
	audioDo(func() {
		for _, s := range audio.list {
			if s.ID != id {
				continue
			}
			var hr uint32
			on := 0
			if mute {
				on = 1
			}
			switch {
			case v >= 0 && s.app:
				hr = comCall(s.vol, simSet, float32(clamp(v, 0, 100))/100, 0)
			case v >= 0:
				hr = comCall(s.vol, volSet, float32(clamp(v, 0, 100))/100, 0)
			case s.app:
				hr = comCall(s.vol, simSetMute, on, 0)
			default:
				hr = comCall(s.vol, volSetMute, on, 0)
			}
			if err = nil; !okHR(hr) {
				err = fmt.Errorf("Windows didn't change this volume (%08X)", hr)
			}
			return
		}
	})
	return err
}

// waveFmt is WAVEFORMATEXTENSIBLE. It has no gaps in Windows and Go lays it out the same way.
type waveFmt struct {
	Tag, Ch    uint16
	Rate, Avg  uint32
	Align, Bit uint16
	Extra      uint16
	Valid      uint16
	Mask       [2]uint16
	Sub        guid
}

var (
	_ [40 - unsafe.Sizeof(waveFmt{})]byte
	_ [unsafe.Sizeof(waveFmt{}) - 40]byte
)

// mixFormat returns the format the device runs at in Windows.
func mixFormat(cli obj) *waveFmt {
	var q obj
	if !okHR(comCall(cli, cliFormat, p(&q))) || q == nil {
		return nil
	}
	defer call(ole32, "CoTaskMemFree", q)
	var f waveFmt
	n := 18
	if e := *(*uint16)(unsafe.Add(q, 16)); e >= 22 {
		n = 40
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(&f)), n), unsafe.Slice((*byte)(q), n))
	return &f
}
