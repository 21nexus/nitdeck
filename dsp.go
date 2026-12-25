package main

// Equalizer math. Nothing here touches Windows.

import "math"

// biq is a second order filter from the RBJ formulas. The graph in the UI (mixer.js) uses the same ones.
type biq struct {
	b0, b1, b2, a1, a2 float64
}

func newBiq(kind string, fc, gain, q, fs float64) biq {
	fc = math.Min(fc, fs*.49)
	if q <= 0 || kind == "HP" || kind == "LP" {
		q = math.Sqrt2 / 2
	}
	A := math.Pow(10, gain/40)
	w := 2 * math.Pi * fc / fs
	c, al := math.Cos(w), math.Sin(w)/(2*q)
	t := 2 * math.Sqrt(A) * al
	var b0, b1, b2, a0, a1, a2 float64
	switch kind {
	case "LSC":
		b0, b1, b2 = A*((A+1)-(A-1)*c+t), 2*A*((A-1)-(A+1)*c), A*((A+1)-(A-1)*c-t)
		a0, a1, a2 = (A+1)+(A-1)*c+t, -2*((A-1)+(A+1)*c), (A+1)+(A-1)*c-t
	case "HSC":
		b0, b1, b2 = A*((A+1)+(A-1)*c+t), -2*A*((A-1)+(A+1)*c), A*((A+1)+(A-1)*c-t)
		a0, a1, a2 = (A+1)-(A-1)*c+t, 2*((A-1)-(A+1)*c), (A+1)-(A-1)*c-t
	case "HP":
		b0, b1, b2, a0, a1, a2 = (1+c)/2, -(1 + c), (1+c)/2, 1+al, -2*c, 1-al
	case "LP":
		b0, b1, b2, a0, a1, a2 = (1-c)/2, 1-c, (1-c)/2, 1+al, -2*c, 1-al
	default: // PK
		b0, b1, b2, a0, a1, a2 = 1+al*A, -2*c, 1-al*A, 1+al/A, -2*c, 1-al/A
	}
	return biq{b0: b0 / a0, b1: b1 / a0, b2: b2 / a0, a1: a1 / a0, a2: a2 / a0}
}

// db is the gain of the filter at one frequency.
func (f biq) db(hz, fs float64) float64 {
	w := 2 * math.Pi * hz / fs
	c1, s1, c2, s2 := math.Cos(w), math.Sin(w), math.Cos(2*w), math.Sin(2*w)
	nr, ni := f.b0+f.b1*c1+f.b2*c2, f.b1*s1+f.b2*s2
	dr, di := 1+f.a1*c1+f.a2*c2, f.a1*s1+f.a2*s2
	return 10 * math.Log10((nr*nr+ni*ni)/(dr*dr+di*di)+1e-30)
}

// eqPeak finds the highest point of the combined curve of all bands, in dB.
func eqPeak(bands []eqBand) float64 {
	const fs = 48000
	var fl []biq
	for _, b := range bands {
		if b.On {
			fl = append(fl, newBiq(b.Kind, b.Fc, b.Gain, b.Q, fs))
		}
	}
	top := 0.0
	for i := 0; i <= 480; i++ {
		hz, d := 20*math.Pow(1000, float64(i)/480), 0.0
		for _, f := range fl {
			d += f.db(hz, fs)
		}
		top = math.Max(top, d)
	}
	return top
}
