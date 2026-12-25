package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"image"
	"image/png"
	"math"
	"strconv"
	"sync"
	"time"
)

//go:embed assets/glyphs.png
var glyphPNG []byte

//go:embed assets/glyphs.json
var glyphJSON []byte

//go:embed assets/n96.png
var nPNG []byte

//go:embed assets/n32.png
var iconPNG []byte

// The on-screen notice. Shows what a hotkey changed, bottom center, for a moment. Never drawn over a full
// screen app or a protected game. Drawn at double size and scaled down to fit the monitor.
const hudW, hudH = 760, 176

type glyphs struct {
	Asc, Desc int
	G         map[string][7]float64
}

var hudArt struct {
	sync.Once
	atlas *image.Gray
	fonts map[string]glyphs
	n     image.Image
}

func loadArt() {
	hudArt.Do(func() {
		if im, err := png.Decode(bytes.NewReader(glyphPNG)); err == nil {
			b := im.Bounds()
			g := image.NewGray(b)
			for y := b.Min.Y; y < b.Max.Y; y++ {
				for x := b.Min.X; x < b.Max.X; x++ {
					g.Set(x, y, im.At(x, y))
				}
			}
			hudArt.atlas = g
		}
		json.Unmarshal(glyphJSON, &hudArt.fonts)
		hudArt.n, _ = png.Decode(bytes.NewReader(nPNG))
	})
}

type rgb struct{ r, g, b float64 }

// board is a small canvas of premultiplied colors in 0..1.
type board struct {
	w, h int
	px   []float64
}

func newBoard(w, h int) *board { return &board{w, h, make([]float64, w*h*4)} }
func (b *board) over(x, y int, c rgb, al float64) {
	if x < 0 || y < 0 || x >= b.w || y >= b.h || al <= 0 {
		return
	}
	q := b.px[(y*b.w+x)*4:]
	k := 1 - al
	q[0], q[1], q[2], q[3] = c.r*al+q[0]*k, c.g*al+q[1]*k, c.b*al+q[2]*k, al+q[3]*k
}

// box is a rounded rectangle (r is at least 1).
func (b *board) box(x, y, w, h, r float64, c rgb, al float64) {
	for py := int(y); py < int(math.Ceil(y+h)); py++ {
		for px := int(x); px < int(math.Ceil(x+w)); px++ {
			dx := max(0, math.Abs(float64(px)+.5-x-w/2)-w/2+r)
			dy := max(0, math.Abs(float64(py)+.5-y-h/2)-h/2+r)
			b.over(px, py, c, al*min(1, r+.5-math.Hypot(dx, dy)))
		}
	}
}
func (b *board) text(s, font string, x, base float64, c rgb, draw bool) float64 {
	f, ok := hudArt.fonts[font]
	if !ok || hudArt.atlas == nil {
		return 0
	}
	x0 := x
	for _, r := range s {
		g, ok := f.G[string(r)]
		if !ok {
			g = f.G["?"]
		}
		if draw {
			for gy := 0; gy < int(g[3]); gy++ {
				ly := g[5] + float64(gy)
				sx := x + g[4]
				ix := math.Floor(sx)
				t := sx - ix
				for gx := 0; gx <= int(g[2]); gx++ {
					at := func(i int) float64 {
						if i < 0 || i >= int(g[2]) {
							return 0
						}
						return float64(hudArt.atlas.GrayAt(int(g[0])+i, int(g[1])+gy).Y) / 255
					}
					b.over(int(ix)+gx, int(base+ly), c, at(gx)*(1-t)+at(gx-1)*t)
				}
			}
		}
		x += g[6]
	}
	return x - x0
}

var (
	cHot  = rgb{.95, .95, .953}
	cMute = rgb{.65, .65, .68}
)

// drawHud draws the notice. With frac < 0 there is no bar and the label is drawn large.
func drawHud(label, val string, frac float64, accent string) *board {
	loadArt()
	v, _ := strconv.ParseUint(accent, 16, 32)
	acc := rgb{float64(v>>16&255) / 255, float64(v>>8&255) / 255, float64(v&255) / 255}
	b := newBoard(hudW, hudH)
	b.box(4, 4, hudW-8, hudH-8, 28, rgb{.055, .058, .066}, .96)
	if hudArt.n != nil { // red parts of n96.png take the accent color, white parts stay white
		r := hudArt.n.Bounds()
		for y := 0; y < r.Dy(); y++ {
			for x := 0; x < r.Dx(); x++ {
				q, g, _, al := hudArt.n.At(r.Min.X+x, r.Min.Y+y).RGBA()
				if q > 0 {
					t := float64(g) / float64(q)
					b.over(48+x, (hudH-r.Dy())/2+y, rgb{acc.r + (cHot.r-acc.r)*t, acc.g + (cHot.g-acc.g)*t, acc.b + (cHot.b-acc.b)*t}, float64(al)/65535)
				}
			}
		}
	}
	const left = 222.0
	if frac < 0 {
		f := "mid"
		if b.text(label, f, 0, 0, cHot, false) > hudW-left-50 {
			f = "txt"
		}
		b.text(label, f, left, 104, cHot, true)
		return b
	}
	b.text(label, "txt", left, 68, cMute, true)
	w := b.text(val, "big", 0, 0, cHot, false)
	b.text(val, "big", hudW-52-w, 112, cHot, true)
	b.box(left, 104, 300, 10, 5, rgb{.17, .18, .2}, 1)
	if frac > 0 {
		b.box(left, 104, max(10, 300*min(1, frac)), 10, 5, acc, 1)
	}
	return b
}

// shrink scales by area average, up or down, and returns BGRA.
func (b *board) shrink(w, h int) []byte {
	mid := make([]float64, w*b.h*4)
	span := func(i, n, src int) (int, int, float64, float64) {
		lo, hi := float64(i)*float64(src)/float64(n), float64(i+1)*float64(src)/float64(n)
		return int(lo), min(src-1, int(math.Ceil(hi))-1), lo, hi
	}
	for x := 0; x < w; x++ {
		s, e, lo, hi := span(x, w, b.w)
		for y := 0; y < b.h; y++ {
			for k := s; k <= e; k++ {
				c := (min(hi, float64(k+1)) - max(lo, float64(k))) / (hi - lo)
				for q := 0; q < 4; q++ {
					mid[(y*w+x)*4+q] += b.px[(y*b.w+k)*4+q] * c
				}
			}
		}
	}
	out := make([]byte, w*h*4)
	for y := 0; y < h; y++ {
		s, e, lo, hi := span(y, h, b.h)
		for x := 0; x < w; x++ {
			var v [4]float64
			for k := s; k <= e; k++ {
				c := (min(hi, float64(k+1)) - max(lo, float64(k))) / (hi - lo)
				for q := range v {
					v[q] += mid[(k*w+x)*4+q] * c
				}
			}
			o := out[(y*w+x)*4:]
			o[0], o[1], o[2], o[3] = byte(v[2]*255+.5), byte(v[1]*255+.5), byte(v[0]*255+.5), byte(v[3]*255+.5)
		}
	}
	return out
}

var hudNow struct { // window thread only
	px   []byte
	rc   rect
	from time.Time
	on   bool
}

const hudStay, hudFade = 1400 * time.Millisecond, 260 * time.Millisecond

func hud(label, val string, frac float64) {
	a.mu.Lock()
	on, acc, lang := a.cfg.Hud, a.cfg.Accent, a.cfg.Lang
	m, ok := a.selLocked()
	a.mu.Unlock()
	lv := live.Load()
	if !on || !ok || guard.on.Load() || lv == nil || lv.Full {
		return
	}
	s := min(2, max(.75, float64(m.H)/1440)) / 2
	w, h := int32(hudW*s), int32(hudH*s)
	px := drawHud(tr(lang, label), val, frac, acc).shrink(int(w), int(h))
	x, y := m.rc.L+(m.rc.w()-w)/2, m.rc.T+m.rc.h()*84/100-h/2
	runUI(func() {
		if guard.on.Load() {
			return
		}
		hudNow.px, hudNow.rc, hudNow.from, hudNow.on = px, rect{x, y, x + w, y + h}, time.Now(), true
		layers[lHud].picture(px, x, y, w, h, 255)
		call(user32, "SetTimer", hMain, 2, 16, 0)
	})
}
func hudStep() {
	t := time.Since(hudNow.from) - hudStay
	switch {
	case !hudNow.on || guard.on.Load() || t >= hudFade:
		hudNow.on, hudNow.px = false, nil
		call(user32, "KillTimer", hMain, 2)
		if !guard.on.Load() {
			layers[lHud].hide()
		}
	case t > 0:
		r := hudNow.rc
		layers[lHud].picture(hudNow.px, r.L, r.T, r.w(), r.h(), int(255*(1-float64(t)/float64(hudFade))))
	}
}
