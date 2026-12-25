package main

// Color curve of the graphics card.

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
)

var curveMu sync.Mutex
var curveOrig = map[string][3][256]uint16{} // the curve before we touched it, put back on exit

func gammaDC(dev string, f func(dc uintptr) bool) bool {
	dc := call(gdi32, "CreateDCW", wp("DISPLAY"), wp(dev), 0, 0)
	if dc == 0 {
		return false
	}
	defer call(gdi32, "DeleteDC", dc)
	return f(dc)
}
func identityRamp() (r [3][256]uint16) {
	for k := range r {
		for i := range r[k] {
			r[k][i] = uint16(i * 257)
		}
	}
	return
}

// mixRamp puts our curve on top of the user's calibration.
func mixRamp(orig, mine [3][256]uint16) (out [3][256]uint16) {
	for k := range out {
		for i := range out[k] {
			f := float64(mine[k][i]) / 257
			lo := min(254, int(f))
			t := f - float64(lo)
			out[k][i] = uint16(float64(orig[k][lo])*(1-t) + float64(orig[k][lo+1])*t + .5)
		}
	}
	return
}
func writeCurve(dev string, c curve) error {
	curveMu.Lock()
	defer curveMu.Unlock()
	orig, touched := curveOrig[dev]
	if !touched {
		if c.neutral() {
			return nil
		}
		orig = identityRamp()
		var r [3][256]uint16
		if _, err := os.Stat(filepath.Join(dataDir(), "curve-open")); err != nil && // the last session closed properly
			gammaDC(dev, func(dc uintptr) bool { return uint32(call(gdi32, "GetDeviceGammaRamp", dc, p(&r))) != 0 }) && r[0][255] > 32768 {
			orig = r
		}
		curveOrig[dev] = orig
		writeFile("curve-open", []byte("1"))
	}
	r := mixRamp(orig, c.ramp())
	if !gammaDC(dev, func(dc uintptr) bool { return uint32(call(gdi32, "SetDeviceGammaRamp", dc, p(&r))) != 0 }) {
		logf("color curve refused: %+v", c)
		return errors.New("Windows didn't accept this color curve")
	}
	return nil
}
func (a *app) refreshCurve() {
	a.mu.Lock()
	c := a.cfg.seen()
	m, ok := a.selLocked()
	a.mu.Unlock()
	if ok && !c.neutral() {
		writeCurve(m.Dev, c)
	}
}
func restoreCurves() {
	curveMu.Lock()
	defer curveMu.Unlock()
	for dev, r := range curveOrig {
		r := r
		gammaDC(dev, func(dc uintptr) bool { return uint32(call(gdi32, "SetDeviceGammaRamp", dc, p(&r))) != 0 })
	}
	curveOrig = map[string][3][256]uint16{}
	os.Remove(filepath.Join(dataDir(), "curve-open"))
}
