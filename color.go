package main

// Saturation and color care. The dark boost is part of the curve in core.go.

import (
	"bytes"
	"math"
	"slices"
	"strconv"
	"sync"
	"time"
	"unsafe"
)

// There are two ways. On NVIDIA the driver's own digital vibrance is used, the same slider as in its
// control panel, and nothing is added to the screen. On other cards it is the color filter of Windows
// (Magnification), which covers all screens and is turned off in protected games.
const (
	nvInit, nvEnum, nvName = 0x0150E828, 0x9ABDD40D, 0x22A78B05
	nvGetDVC, nvSetDVC     = 0x0E45002D, 0x4A82C2B1
)

type dvcInfo struct {
	Ver                uint32
	Cur, Min, Max, Def int32
}

var sat struct {
	sync.Mutex
	probed bool
	nv     bool
	orig   map[string]int32 // driver value before we touched it, put back on exit
	magOn  bool
	last   map[string]int
}

func nvFn(id uint32) uintptr {
	if !has(nvapi, "nvapi_QueryInterface") {
		return 0
	}
	return call(nvapi, "nvapi_QueryInterface", id)
}

// nvDisplay finds the driver's display handle from the Windows name ("\\.\DISPLAY1").
func nvDisplay(dev string) uintptr {
	enum, name := nvFn(nvEnum), nvFn(nvName)
	if enum == 0 || name == 0 {
		return 0
	}
	for i := 0; i < 16; i++ {
		var h uintptr
		if ptrCall(enum, i, p(&h)) != 0 {
			return 0
		}
		var b [64]byte
		if ptrCall(name, h, p(&b)) == 0 && string(b[:max(0, bytes.IndexByte(b[:], 0))]) == dev {
			return h
		}
	}
	return 0
}
func nvGet(h uintptr) (dvcInfo, bool) {
	d := dvcInfo{Ver: uint32(unsafe.Sizeof(dvcInfo{})) | 1<<16}
	f := nvFn(nvGetDVC)
	return d, h != 0 && f != 0 && ptrCall(f, h, 0, p(&d)) == 0 && d.Max > d.Min
}

// satWay tells which way this computer uses.
func satWay() string {
	sat.Lock()
	defer sat.Unlock()
	if !sat.probed {
		sat.probed, sat.orig, sat.last = true, map[string]int32{}, map[string]int{}
		if f := nvFn(nvInit); f != 0 && ptrCall(f) == 0 {
			sat.nv = true
		}
		for _, l := range bytes.Split(readFile("vibrance-before"), []byte("\n")) { // in case the last session didn't close properly
			if k, v, ok := bytes.Cut(l, []byte("=")); ok {
				if n, err := strconv.Atoi(string(v)); err == nil {
					sat.orig[string(k)] = int32(n)
				}
			}
		}
	}
	if sat.nv {
		return "nv"
	}
	return "mag"
}

// setVib sets the digital vibrance of the NVIDIA driver. Returns false if the driver doesn't have the screen.
func setVib(dev string, v int) bool {
	if satWay() != "nv" {
		return false
	}
	sat.Lock()
	defer sat.Unlock()
	if last, ok := sat.last[dev]; ok && last == v {
		return true
	}
	h := nvDisplay(dev)
	d, ok := nvGet(h)
	if !ok {
		return false
	}
	orig, had := sat.orig[dev]
	if !had && v == 100 {
		return true
	}
	if !had {
		orig = d.Cur
		sat.orig[dev] = orig
		var b []byte
		for k, x := range sat.orig {
			b = append(b, k+"="+strconv.Itoa(int(x))+"\n"...)
		}
		writeFile("vibrance-before", b)
	}
	sat.last[dev] = v
	d.Cur = satLevel(d, orig, v)
	if r := ptrCall(nvFn(nvSetDVC), h, 0, p(&d)); r != 0 {
		logf("vibrance: driver refused %d", int32(r))
	}
	return true
}

// satLevel: 100 is the value the user had, 200 the highest the driver allows, 0 the lowest.
func satLevel(d dvcInfo, orig int32, v int) int32 {
	if v >= 100 {
		return orig + int32(math.Round(float64(d.Max-orig)*float64(v-100)/100))
	}
	return d.Min + int32(math.Round(float64(orig-d.Min)*float64(v)/100))
}

// satMatrix is a 5x5 matrix that moves colors towards or away from gray without changing brightness.
func satMatrix(v int) [5][5]float32 { return toMag(satMat(float64(v) / 100)) }

type mat3 [3][3]float64 // [in][out]

var luma = [3]float64{.2126, .7152, .0722}

func (a mat3) then(b mat3) (o mat3) {
	for i := range o {
		for j := range o {
			for k := range o {
				o[i][j] += a[i][k] * b[k][j]
			}
		}
	}
	return
}
func satMat(s float64) (m mat3) {
	for i := range m {
		for j := range m {
			m[i][j] = (1 - s) * luma[i]
		}
		m[i][i] += s
	}
	return
}

// hueMat rotates colors and keeps gray in place (same as hueRotate in SVG).
func hueMat(deg float64) (m mat3) {
	c, s := math.Cos(deg*math.Pi/180), math.Sin(deg*math.Pi/180)
	k := mat3{{-.2126, .143, -.7874}, {-.7152, .140, .7152}, {.9278, -.283, .0722}}
	for i := range m {
		for j := range m {
			m[i][j] = luma[i]*(1-c) + s*k[i][j]
		}
		m[i][i] += c
	}
	return
}

// visionMat moves differences that can't be told apart into channels that can. Simulation: Machado 2009.
func visionMat(k int) mat3 {
	m := mat3{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
	if k < 1 || k > 3 {
		return m
	}
	sim := [3]mat3{ // row: out, column: in
		{{.152, 1.053, -.205}, {.115, .786, .099}, {-.004, -.048, 1.052}},
		{{.367, .861, -.228}, {.280, .673, .047}, {-.012, .043, .969}},
		{{1.256, -.077, -.179}, {-.078, .931, .147}, {.005, .691, .304}}}[k-1]
	e := mat3{{0, 0, 0}, {.7, 1, 0}, {.7, 0, 1}}
	if k == 3 {
		e = mat3{{1, 0, .7}, {0, 1, .7}, {0, 0, 0}}
	}
	id := m
	for out := range m {
		for in := range m {
			for q := range m {
				m[in][out] += e[out][q] * (id[q][in] - sim[q][in])
			}
		}
	}
	return m
}

// chanMat moves each channel away from gray separately, gray stays in place.
func chanMat(s [3]float64) (m mat3) {
	for i := range m {
		for j := range m {
			m[i][j] = (1 - s[j]) * luma[i]
		}
		m[i][i] += s[i]
	}
	return
}

// colorMat puts all color settings into one matrix. Same as colorMat() in the UI.
func (c curve) colorMat(vib bool) [5][5]float32 {
	c = c.fix()
	s := float64(c.Sat) / 100
	if vib {
		s *= float64(c.Vib) / 100
	}
	return toMag(satMat(s).then(chanMat([3]float64{float64(c.SR) / 100, float64(c.SG) / 100, float64(c.SB) / 100})).then(hueMat(float64(c.Hue))).then(visionMat(c.Vision)))
}
func toMag(a mat3) (m [5][5]float32) {
	for i := range a {
		for j := range a {
			m[i][j] = float32(a[i][j])
		}
	}
	m[3][3], m[4][4] = 1, 1
	return
}
func magSet(m [5][5]float32) {
	runUI(func() {
		id := satMatrix(100)
		if guard.on.Load() {
			m = id
		}
		if m == id {
			magOff()
			return
		}
		if !sat.magOn {
			if !has(magnif, "MagSetFullscreenColorEffect") || uint32(call(magnif, "MagInitialize")) == 0 {
				logf("color: the Windows filter didn't open")
				return
			}
			sat.magOn = true
		}
		if uint32(call(magnif, "MagSetFullscreenColorEffect", p(&m))) == 0 {
			logf("color: Windows refused the filter")
		}
	})
}

// refreshSat applies the colors again. In protected games the Windows filter is removed. On NVIDIA
// the driver takes over part of the saturation.
func (a *app) refreshSat() {
	a.mu.Lock()
	c := a.cfg.Curve.fix()
	m, ok := a.selLocked()
	a.mu.Unlock()
	if !ok {
		return
	}
	v := c.Vib
	low := c.Sat < 100 // lowering it in the driver only affects the chosen monitor
	if low || guard.on.Load() {
		v = clamp(c.Vib*c.Sat/100, 1, 200)
	}
	nv := setVib(m.Dev, v)
	if nv && low {
		c.Sat = 100
	}
	magSet(c.colorMat(!nv))
}

// magOff removes the Windows color filter. Window thread only.
func magOff() {
	if sat.magOn {
		m := satMatrix(100)
		call(magnif, "MagSetFullscreenColorEffect", p(&m))
		call(magnif, "MagUninitialize")
		sat.magOn = false
	}
}

// restoreSat puts the graphics card back to where it was before the app.
func restoreSat() {
	sat.Lock()
	defer sat.Unlock()
	for dev, o := range sat.orig {
		if h := nvDisplay(dev); h != 0 {
			if d, ok := nvGet(h); ok {
				d.Cur = o
				ptrCall(nvFn(nvSetDVC), h, 0, p(&d))
			}
		}
	}
	removeFile("vibrance-before")
	sat.orig, sat.last = map[string]int32{}, map[string]int{}
}

// careCfg is for color care: the screen is filled with plain colors one after another. Ends when the mouse or keyboard is touched.
type careCfg struct {
	Colors  []string `json:"colors"`  // "ff0000" ...
	Seconds int      `json:"seconds"` // time per color
	Minutes int      `json:"minutes"` // total
}

var careColors = []string{"ff0000", "00ff00", "0000ff", "000000", "ffffff", "00ffff", "ff00ff", "ffff00", "808080"}

func (c careCfg) fix() careCfg {
	var l []string
	for _, x := range c.Colors {
		if slices.Contains(careColors, x) && !slices.Contains(l, x) {
			l = append(l, x)
		}
	}
	if len(l) == 0 {
		l = append(l, careColors...)
	}
	return careCfg{l, clamp(c.Seconds, 2, 60), clamp(c.Minutes, 1, 15)}
}

var care struct {
	on     bool
	cfg    careCfg
	from   uint32
	shown  int
	rc     rect
	px     []byte
	ending time.Time
}

func startCare(c careCfg) {
	runUI(func() {
		if guard.on.Load() {
			return
		}
		care.on, care.cfg, care.from, care.shown = true, c.fix(), ticks(), -1
		call(kernel32, "SetThreadExecutionState", uint32(0x80000003)) // keep the screen awake while it runs
	})
}
func stopCare() {
	if care.on {
		care.on, care.px = false, nil
		layers[lCare].hide()
		call(kernel32, "SetThreadExecutionState", uint32(0x80000000))
	}
}

// careStep is called ten times a second on the window thread.
func careStep(mon rect, input uint32) {
	if !care.on {
		return
	}
	el := ticks() - care.from
	if int32(input-(care.from+1200)) > 0 || el > uint32(care.cfg.Minutes)*60000 || guard.on.Load() {
		stopCare()
		return
	}
	i := int(el/1000) / care.cfg.Seconds % len(care.cfg.Colors)
	if i == care.shown && care.rc == mon {
		if tickNo%10 == 0 {
			layers[lCare].place(mon)
		}
		return
	}
	n, _ := strconv.ParseUint(care.cfg.Colors[i], 16, 32)
	if need := int(mon.w()) * int(mon.h()) * 4; len(care.px) != need {
		care.px = make([]byte, need)
	}
	px := care.px
	px[0], px[1], px[2], px[3] = byte(n), byte(n>>8), byte(n>>16), 255
	for k := 4; k < len(px); k *= 2 {
		copy(px[k:], px[:k])
	}
	if layers[lCare].picture(px, mon.L, mon.T, mon.w(), mon.h(), 255) {
		care.shown, care.rc = i, mon
	}
}
