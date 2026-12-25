package main

import (
	"encoding/json"
	"math"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"
)

// Panel map. Every few seconds the screen is shrunk to 64x36 cells and the light of each cell is
// added up in hours. No image is kept, only the totals.
const gw, gh = 64, 36

type heatmap struct {
	Hours float64   `json:"hours"`
	Heat  []float64 `json:"heat"`

	last   [gw * gh]uint8
	still  [gw * gh]float64 // minutes without a change
	base   [gw * gh]uint8   // first value after dimming was applied
	mask   [gw * gh]bool
	seen   bool
	settle bool // dimming just changed, the next sample only takes the reference
}

func newHeat() *heatmap { return &heatmap{Heat: make([]float64, gw*gh)} }
func loadHeat(id string) *heatmap {
	h := newHeat()
	if b := readFile(mapFile(id)); b != nil {
		t := newHeat()
		if json.Unmarshal(b, t) == nil && len(t.Heat) == gw*gh && t.Hours >= 0 {
			h = t
		}
	}
	return h
}
func (h *heatmap) save(id string) {
	if b, err := json.Marshal(h); err == nil {
		writeFile(mapFile(id), b)
	}
}

func diff(x, y uint8) int {
	if x > y {
		return int(x - y)
	}
	return int(y - x)
}

// add takes in one sample. bri is brightness 0..1, cut is the share of light left in dimmed cells.
// Returns true when the set of dimmed cells changed.
func (h *heatmap) add(l []uint8, bri float64, dt time.Duration, stillOn bool, after, cut float64) bool {
	hrs := dt.Hours()
	h.Hours += hrs
	changed := false
	for i, v := range l[:gw*gh] {
		lum := math.Pow(float64(v)/255, 2.2) * bri
		if h.mask[i] {
			lum *= cut
		}
		h.Heat[i] += lum * hrs
		switch {
		case !h.seen:
			h.still[i] = 0
		case h.settle:
			if h.mask[i] {
				h.base[i] = v
			}
		case h.mask[i]:
			if diff(v, h.base[i]) > 8 || !stillOn {
				h.mask[i], h.still[i], changed = false, 0, true
			}
		case diff(v, h.last[i]) > 8:
			h.still[i] = 0
		default:
			h.still[i] += dt.Minutes()
			if stillOn && h.still[i] >= after && v >= 110 {
				h.mask[i], changed = true, true
			}
		}
		h.last[i] = v
	}
	h.seen, h.settle = true, changed
	return changed
}

// rest resets the counters after a gap in which the screen could not be read (a game, the black screen).
func (h *heatmap) rest() bool {
	had := false
	for i := range h.mask {
		had = had || h.mask[i]
		h.mask[i], h.still[i] = false, 0
	}
	h.seen, h.settle = false, false
	return had
}
func (h *heatmap) masked() (n int) {
	for _, m := range h.mask {
		if m {
			n++
		}
	}
	return
}

// alphas returns the dimming mask with soft edges (0..1).
func (h *heatmap) alphas() []float64 {
	m := make([]float64, gw*gh)
	for i, on := range h.mask {
		if on {
			m[i] = 1
		}
	}
	t := make([]float64, gw*gh)
	for y := 0; y < gh; y++ {
		for x := 0; x < gw; x++ {
			s, n := 0.0, 0.0
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					if X, Y := x+dx, y+dy; X >= 0 && X < gw && Y >= 0 && Y < gh {
						k := float64((2 - dx*dx) * (2 - dy*dy))
						s, n = s+m[Y*gw+X]*k, n+k
					}
				}
			}
			t[y*gw+x] = s / n
		}
	}
	return t
}

type heatView struct {
	Hours float64 `json:"hours"`
	Cells []int   `json:"cells"` // 0..255, the most worn cell is 255
	Ratio float64 `json:"ratio"` // how many times the average the most worn region is
	Zone  string  `json:"zone"`
	Bar   bool    `json:"bar"` // is the most worn region the taskbar strip
}

func (h *heatmap) view() heatView {
	v := heatView{Hours: h.Hours, Cells: make([]int, gw*gh)}
	top, sum := 0.0, 0.0
	for _, x := range h.Heat {
		top, sum = max(top, x), sum+x
	}
	if top <= 0 {
		return v
	}
	for i, x := range h.Heat {
		v.Cells[i] = int(math.Round(x / top * 255))
	}
	// Compares nine regions and the thin strip at the bottom.
	mean := sum / (gw * gh)
	part := func(x0, y0, x1, y1 int) float64 {
		s := 0.0
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				s += h.Heat[y*gw+x]
			}
		}
		return s / float64((x1-x0)*(y1-y0)) / mean
	}
	rows, cols := []string{"top", "middle", "bottom"}, []string{"left", "center", "right"}
	for r := 0; r < 3; r++ {
		for c := 0; c < 3; c++ {
			if k := part(c*gw/3, r*gh/3, (c+1)*gw/3, (r+1)*gh/3); k > v.Ratio {
				v.Ratio, v.Zone = k, rows[r]+" "+cols[c]
				if r == 1 && c == 1 {
					v.Zone = "center"
				}
			}
		}
	}
	if k := part(0, gh-2, gw, gh); k > v.Ratio*1.15 {
		v.Ratio, v.Zone, v.Bar = k, "bottom strip", true
	}
	return v
}

var (
	heatMu     sync.Mutex
	heat       = newHeat()
	heatID     string
	stillWant  atomic.Pointer[[]float64] // nil: no dimming
	stillRev   atomic.Int64
	stillShown bool
	stillSeen  int64
)

// grab shrinks the screen to 64x36 cells and returns their brightness.
func grab(mon rect) ([]uint8, bool) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	sdc := call(user32, "GetDC", 0)
	if sdc == 0 {
		return nil, false
	}
	mdc := call(gdi32, "CreateCompatibleDC", sdc)
	bi := bmpInfo{Size: 40, W: gw, H: -gh, Planes: 1, Bpp: 32}
	var bits unsafe.Pointer
	dib := call(gdi32, "CreateDIBSection", sdc, p(&bi), 0, p(&bits), 0, 0)
	out := make([]uint8, gw*gh)
	ok := false
	if dib != 0 && bits != nil {
		old := call(gdi32, "SelectObject", mdc, dib)
		call(gdi32, "SetStretchBltMode", mdc, 4)
		call(gdi32, "SetBrushOrgEx", mdc, 0, 0, 0)
		ok = uint32(call(gdi32, "StretchBlt", mdc, 0, 0, gw, gh, sdc, mon.L, mon.T, mon.w(), mon.h(), 0x00CC0020)) != 0
		call(gdi32, "GdiFlush")
		b := unsafe.Slice((*byte)(bits), gw*gh*4)
		for i := range out {
			out[i] = uint8((int(b[i*4])*29 + int(b[i*4+1])*150 + int(b[i*4+2])*77) >> 8)
		}
		call(gdi32, "SelectObject", mdc, old)
	}
	if dib != 0 {
		call(gdi32, "DeleteObject", dib)
	}
	call(gdi32, "DeleteDC", mdc)
	call(user32, "ReleaseDC", 0, sdc)
	return out, ok
}

// heatLoop stops in protected games and in every full screen app, it doesn't read the screen then.
func heatLoop() {
	last, saved := time.Now(), time.Now()
	for {
		pause(1000)
		safe(func() {
			a.mu.Lock()
			c := a.cfg
			m, ok := a.selLocked()
			bri := 1.0
			if v, have := a.vals["bri"]; have && v.Max > 0 {
				bri = max(.05, float64(v.V)/float64(v.Max))
			}
			a.mu.Unlock()
			lv := live.Load()
			heatMu.Lock()
			defer heatMu.Unlock()
			if ok && heatID != m.ID {
				if heatID != "" {
					heat.save(heatID)
				}
				heat, heatID = loadHeat(m.ID), m.ID
			}
			if !ok || lv == nil || !(c.Map || c.Still) || guard.on.Load() || lv.Full || lv.Dark > 50 {
				if heat.rest() {
					pushStill()
				}
				last = time.Now()
				return
			}
			every := 10 * time.Second
			if heat.masked() > 0 || heat.settle {
				every = 2 * time.Second
			}
			dt := time.Since(last)
			if dt < every {
				return
			}
			last = time.Now()
			if dt > time.Minute { // back from sleep
				heat.rest()
				return
			}
			l, good := grab(m.rc)
			if !good {
				return
			}
			if heat.add(l, bri, dt, c.Still, float64(c.StillMinutes), 1-float64(c.StillLevel)/100) {
				pushStill()
			}
			if time.Since(saved) > 5*time.Minute {
				heat.save(heatID)
				saved = time.Now()
			}
		})
	}
}

func pushStill() {
	if heat.masked() == 0 {
		stillWant.Store(nil)
	} else {
		m := heat.alphas()
		stillWant.Store(&m)
	}
	stillRev.Add(1)
}

// showStill dims bright areas that have not moved for a long time, with a soft-edged layer.
func showStill(c *config, mon rect, v view) {
	l := &layers[lStill]
	want := stillWant.Load()
	if !c.Still || v.full || want == nil {
		l.hide()
		stillShown = false
		return
	}
	rev := stillRev.Load()
	if stillShown && rev == stillSeen {
		return
	}
	w, h := int(mon.w()), int(mon.h())
	if l.picture(stillPixels(*want, w, h, float64(c.StillLevel)/100), mon.L, mon.T, int32(w), int32(h), 255) {
		stillShown, stillSeen = true, rev
	}
}
func stillPixels(m []float64, w, h int, level float64) []byte {
	px := make([]byte, w*h*4)
	type lerp struct {
		a, b int
		k    float64
	}
	axis := func(n, g int) []lerp {
		o := make([]lerp, n)
		for i := range o {
			f := (float64(i)+.5)*float64(g)/float64(n) - .5
			lo := int(f+1) - 1
			o[i] = lerp{clamp(lo, 0, g-1), clamp(lo+1, 0, g-1), min(1, max(0, f-float64(lo)))}
		}
		return o
	}
	xs, ys := axis(w, gw), axis(h, gh)
	row := make([]float64, gw)
	for y := 0; y < h; y++ {
		q, any := ys[y], false
		for x := range row {
			row[x] = m[q.a*gw+x]*(1-q.k) + m[q.b*gw+x]*q.k
			any = any || row[x] > 0
		}
		if !any {
			continue
		}
		for x := 0; x < w; x++ {
			t := xs[x]
			px[(y*w+x)*4+3] = byte((row[t.a]*(1-t.k) + row[t.b]*t.k) * level * 255)
		}
	}
	return px
}
