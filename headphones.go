package main

// Headphone corrections based on the measurements published by the AutoEq project (MIT, see licenses).
// They ship inside the exe, searching needs no internet.

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"io"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode"
)

//go:embed assets/headphones.gz
var phoneGz []byte

const dt990 = "Beyerdynamic DT 990 Pro" // the step profiles were tuned on this one

type phone struct {
	Name string `json:"name"`
	By   string `json:"by"` // who measured it
	eq   string
	key  string // plain name used for searching
}

var phones = sync.OnceValue(func() []phone {
	z, err := gzip.NewReader(bytes.NewReader(phoneGz))
	if err != nil {
		return nil
	}
	b, _ := io.ReadAll(z)
	var out []phone
	for _, l := range strings.Split(string(b), "\n") {
		if f := strings.Split(l, "\t"); len(f) == 3 {
			out = append(out, phone{f[0], f[1], f[2], squash(f[0])})
		}
	}
	return out
})

// squash turns "HyperX Cloud II" and "hyperx cloud 2" into the same text.
func squash(s string) string {
	w := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	for i, x := range w {
		if n, ok := map[string]string{"ii": "2", "iii": "3", "iv": "4"}[x]; ok {
			w[i] = n
		}
	}
	return strings.Join(w, "")
}

// findPhones returns the headphones closest to what was typed. It compares pairs of letters,
// so small typos don't break the search.
func findPhones(q string) []phone {
	r := []rune(squash(cleanName(q, 60)))
	if len(r) < 2 {
		return []phone{}
	}
	key, pairs := string(r), map[string]bool{}
	for i := 0; i+1 < len(r); i++ {
		pairs[string(r[i:i+2])] = true
	}
	type hit struct {
		p phone
		s float64
	}
	var l []hit
	for _, p := range phones() {
		n := 0
		for x := range pairs {
			if strings.Contains(p.key, x) {
				n++
			}
		}
		s := float64(n) / float64(len(pairs))
		if s < .6 {
			continue
		}
		s += float64(n) / float64(len(p.key)) / 2 // longer names go last
		if strings.Contains(p.key, key) {
			s++
		}
		l = append(l, hit{p, s})
	}
	sort.SliceStable(l, func(i, j int) bool { return l[i].s > l[j].s })
	out := []phone{}
	for i := 0; i < len(l) && i < 12; i++ {
		out = append(out, l[i].p)
	}
	return out
}

// phoneBands returns the correction bands of a headphone, or nothing if it is not in the list. Nothing is made up.
func phoneBands(name string) []eqBand {
	out := []eqBand{}
	if name == "" {
		return out
	}
	for _, p := range phones() {
		if p.Name != name {
			continue
		}
		for _, f := range strings.Fields(p.eq) {
			v := strings.Split(f[1:], ",")
			if len(v) != 3 {
				continue
			}
			fc, _ := strconv.ParseFloat(v[0], 64)
			g, _ := strconv.ParseFloat(v[1], 64)
			q, _ := strconv.ParseFloat(v[2], 64)
			out = append(out, eqBand{true, map[byte]string{'L': "LSC", 'H': "HSC"}[f[0]], fc, g, q}.fix())
		}
		break
	}
	return out
}
