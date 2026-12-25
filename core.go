package main

import (
	"math"
	"strconv"
	"strings"
)

type rect struct{ L, T, R, B int32 }

func (r rect) w() int32    { return r.R - r.L }
func (r rect) h() int32    { return r.B - r.T }
func (r rect) empty() bool { return r.R <= r.L || r.B <= r.T }
func (r rect) area() int64 { return int64(max(0, r.w())) * int64(max(0, r.h())) }
func (r rect) inter(o rect) rect {
	return rect{max(r.L, o.L), max(r.T, o.T), min(r.R, o.R), min(r.B, o.B)}
}
func (r rect) covers(o rect) bool  { return r.L <= o.L && r.T <= o.T && r.R >= o.R && r.B >= o.B }
func (r rect) has(x, y int32) bool { return x >= r.L && x < r.R && y >= r.T && y < r.B }

func clamp[T int | float64](v, a, b T) T { return max(a, min(b, v)) }

// focusRects returns the four strips around the active window.
func focusRects(mon, win rect) [4]rect {
	w := win.inter(mon)
	if w.empty() {
		return [4]rect{mon}
	}
	return [4]rect{
		{mon.L, mon.T, mon.R, w.T},
		{mon.L, w.B, mon.R, mon.B},
		{mon.L, w.T, w.L, w.B},
		{w.R, w.T, mon.R, w.B},
	}
}

// parseCaps reads the vcp(...) codes and their allowed values from the DDC/CI capability string.
// Some monitors cut the string short, so an unclosed bracket is not an error.
func parseCaps(s string) map[byte][]byte {
	out := map[byte][]byte{}
	low := strings.ToLower(s)
	i := strings.Index(low, "vcp(")
	if i < 0 {
		if i = strings.Index(low, "vcp ("); i < 0 {
			return out
		}
		i++
	}
	depth, last, have, tok := 1, byte(0), false, ""
	flush := func() {
		for k := 0; k+2 <= len(tok); k += 2 {
			v, err := strconv.ParseUint(tok[k:k+2], 16, 8)
			if err != nil {
				break
			}
			switch {
			case depth == 1:
				last, have = byte(v), true
				if _, dup := out[last]; !dup {
					out[last] = nil
				}
			case depth == 2 && have:
				out[last] = append(out[last], byte(v))
			}
		}
		tok = ""
	}
	for _, c := range s[i+4:] {
		switch c {
		case '(':
			flush()
			depth++
		case ')':
			flush()
			if depth--; depth == 0 {
				return out
			}
		case ' ', '\t', '\r', '\n', 0:
			flush()
		default:
			tok += string(c)
		}
	}
	flush()
	return out
}

type edid struct {
	Maker      string `json:"maker"`
	Product    int    `json:"product"`
	Name       string `json:"name"`
	Year, Week int
}

func parseEDID(e []byte) edid {
	var d edid
	if len(e) < 128 {
		return d
	}
	id := int(e[8])<<8 | int(e[9])
	for _, sh := range []int{10, 5, 0} {
		if c := id >> sh & 31; c > 0 && c <= 26 {
			d.Maker += string(rune('A' + c - 1))
		}
	}
	d.Product = int(e[11])<<8 | int(e[10])
	if e[17] > 0 {
		d.Year = 1990 + int(e[17])
	}
	if e[16] > 0 && e[16] <= 54 {
		d.Week = int(e[16])
	}
	for o := 54; o+18 <= len(e) && o <= 108; o += 18 {
		if e[o] == 0 && e[o+1] == 0 && e[o+2] == 0 && e[o+3] == 0xFC {
			d.Name = strings.TrimSpace(strings.SplitN(string(e[o+5:o+18]), "\n", 2)[0])
		}
	}
	return d
}

// curve holds all settings of the color page. Tone is done with the graphics card's gamma ramp,
// color with the matrix in color.go. Pure black always stays black.
type curve struct {
	Black  int `json:"black"`  // 0..100 open up dark areas
	Gamma  int `json:"gamma"`  // 50..200, 100 is neutral, higher is lighter
	Warm   int `json:"warm"`   // -100 cold .. 100 warm
	Lift   int `json:"lift"`   // 0..100 night vision
	Bright int `json:"bright"` // 50..150
	Cont   int `json:"cont"`   // 50..150
	High   int `json:"high"`   // -100..100 highlights
	Shad   int `json:"shad"`   // -100..100 shadows, negative deepens black
	R      int `json:"r"`      // 50..150 channel gains
	G      int `json:"g"`
	B      int `json:"b"`
	Sat    int `json:"sat"`    // 1..300 saturation
	Vib    int `json:"vib"`    // 1..200 vibrance, done by the driver on NVIDIA
	Hue    int `json:"hue"`    // -180..180 hue
	Vision int `json:"vision"` // 0 normal, 1 red, 2 green, 3 blue weak
	Tint   int `json:"tint"`   // -100 green .. 100 magenta
	ShW    int `json:"shw"`    // -100 cold .. 100 warm, shadows only
	HiW    int `json:"hiw"`    // same, highlights only
	SR     int `json:"sr"`     // 1..200 saturation per channel
	SG     int `json:"sg"`
	SB     int `json:"sb"`
}

func (c curve) fix() curve {
	for _, v := range []*int{&c.Gamma, &c.Bright, &c.Cont, &c.R, &c.G, &c.B, &c.Sat, &c.Vib, &c.SR, &c.SG, &c.SB} {
		if *v == 0 { // field missing from the file
			*v = 100
		}
	}
	for _, x := range []struct {
		v    *int
		a, b int
	}{{&c.Black, 0, 100}, {&c.Gamma, 50, 200}, {&c.Warm, -100, 100}, {&c.Lift, 0, 100}, {&c.Bright, 50, 150}, {&c.Cont, 50, 150}, {&c.High, -100, 100}, {&c.Shad, -100, 100},
		{&c.R, 50, 150}, {&c.G, 50, 150}, {&c.B, 50, 150}, {&c.Sat, 1, 300}, {&c.Vib, 1, 200}, {&c.Hue, -180, 180}, {&c.Vision, 0, 3},
		{&c.Tint, -100, 100}, {&c.ShW, -100, 100}, {&c.HiW, -100, 100}, {&c.SR, 1, 200}, {&c.SG, 1, 200}, {&c.SB, 1, 200}} {
		*x.v = clamp(*x.v, x.a, x.b)
	}
	return c
}

// neutral tells whether the tone curve is untouched.
func (c curve) neutral() bool {
	c = c.fix()
	n := curve{}.fix()
	c.Sat, c.Vib, c.Hue, c.Vision, c.SR, c.SG, c.SB = 100, 100, 0, 0, 100, 100, 100
	return c == n
}

// ramp uses the same formula as the preview in the UI (draw.js, curveLUT).
// Windows rejects a curve that strays too far from the straight line, so values stay inside that band.
func (c curve) ramp() (out [3][256]uint16) {
	c = c.fix()
	pc := func(v int) float64 { return float64(v) / 100 }
	w := pc(c.Warm)
	gain := [3]float64{pc(c.R), pc(c.G) * (1 - .20*w), pc(c.B) * (1 - .47*w)}
	if w < 0 {
		gain = [3]float64{pc(c.R) * (1 + .35*w), pc(c.G) * (1 + .12*w), pc(c.B)}
	}
	if t := pc(c.Tint); t > 0 {
		gain[1] *= 1 - .2*t
	} else {
		gain[0], gain[2] = gain[0]*(1+.2*t), gain[2]*(1+.2*t)
	}
	split := func(k, v int, w float64) float64 { // warm cuts blue, cold cuts red
		if v > 0 && k == 2 || v < 0 && k == 0 {
			return 1 - .3*math.Abs(pc(v))*w
		}
		return 1
	}
	for i := 0; i < 256; i++ {
		x := float64(i) / 255
		y := x + pc(c.Black)*.35*math.Sqrt(x)*math.Pow(1-x, 3) + pc(c.Lift)*.55*math.Sqrt(x)*math.Pow(1-x, 4)
		y += pc(c.Shad) * .9 * y * math.Pow(max(0, 1-y), 3)
		y += pc(c.High) * .33 * y * y * y
		if y = min(1, y); c.Cont != 100 { // S curve that keeps black and white in place
			if y < .5 {
				y = .5 * math.Pow(2*y, pc(c.Cont))
			} else {
				y = 1 - .5*math.Pow(2*(1-y), pc(c.Cont))
			}
		}
		y = math.Pow(min(1, y*pc(c.Bright)), 1/pc(c.Gamma))
		for k := range gain {
			v := math.Round(min(1, max(0, y*gain[k]*split(k, c.ShW, (1-y)*(1-y))*split(k, c.HiW, y*y))) * 65535)
			out[k][i] = uint16(min(65535, max(float64(i)*128, min(32895+float64(i)*128, v))))
		}
	}
	return
}

// inNight also works when the range crosses midnight. Values are minutes of the day.
func inNight(from, to, now int) bool {
	if from == to {
		return false
	}
	if from < to {
		return now >= from && now < to
	}
	return now >= from || now < to
}
