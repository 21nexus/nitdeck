//go:build !windows || sim

package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestPhones(t *testing.T) {
	if n := len(phones()); n < 5500 {
		t.Fatal("archive", n)
	}
	for q, want := range map[string]string{"dt990 pro": dt990, "hyperx cloud 2": "HyperX Cloud II", "hyprx cloud ii": "HyperX Cloud II", "sennheiser hd600": "Sennheiser HD 600"} {
		if l := findPhones(q); len(l) == 0 || l[0].Name != want {
			t.Errorf("%s: %+v", q, l)
		}
	}
	if len(findPhones("zzqqxx")) != 0 || len(findPhones("")) != 0 {
		t.Error("found headphones that do not exist")
	}
	for _, p := range phones() { // every entry must be readable and even the longest profile must fit in 20 bands
		if n := len(strings.Fields(p.eq)); n == 0 || n+len(stepOpenBands()) > 20 {
			t.Fatal(p.Name, n)
		}
	}
	s := eqSide{Phone: "HyperX Cloud II"}
	for _, n := range outPresets {
		s.load(n)
		if top := eqPeak(s.Bands) + s.pre(); top > .001 {
			t.Error(n, top)
		}
	}
	for _, b := range factory("footstep", s.Phone)[len(phoneBands(s.Phone)):] {
		if b.Kind == "PK" && b.Fc > 5000 {
			t.Error("DT990 cut stayed on other headphones", b)
		}
	}
}

// Switching headphones must not mix up manual changes, and switching back must bring the old ones.
func TestPhoneSwitch(t *testing.T) {
	reset(t, "g61")
	if a.cfg.Guided || !defaults().Guided {
		t.Error("the guide should only show on the first start")
	}
	o := &a.cfg.Mix.Out
	o.Bands[0].Gain = 3
	o.remember()
	pick := func(n string) error { return a.do("phone", &req{Name: n}) }
	if err := pick("HyperX Cloud II"); err != nil || o.Bands[0].Gain == 3 || len(o.Bands) != len(phoneBands("HyperX Cloud II"))+2 {
		t.Error(err, o.Bands)
	}
	if pick("Madeup 9000") == nil || o.Phone != "HyperX Cloud II" {
		t.Error("accepted headphones that are not in the list")
	}
	pick("")
	if len(o.Bands) != 2 {
		t.Error("without correction", o.Bands)
	}
	pick(dt990)
	if o.Bands[0].Gain != 3 {
		t.Error("manual change lost")
	}
}

func TestUpdate(t *testing.T) {
	if !newer("3.7", "4.0") || !newer("4.0", "4.0.1") || !newer("4.9", "4.10") || newer("4.0", "4.0") || newer("4.1", "4.0.9") {
		t.Error("version compare")
	}
	tag := "v99.1"
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"tag_name":"` + tag + `"}`)) }))
	defer s.Close()
	defer newVer.Store("")
	if checkUpdate(s.URL); newVer.Load() != "99.1" {
		t.Error(newVer.Load())
	}
	for _, tag = range []string{"v" + version, "<b>99", "v0.1"} {
		if checkUpdate(s.URL); newVer.Load() != "" {
			t.Error(tag, newVer.Load())
		}
	}
}

// In the Store version the app must not look for updates itself, and the two switches open Windows Settings.
func TestStore(t *testing.T) {
	reset(t, "g61")
	state := func() string {
		w := httptest.NewRecorder()
		a.state(w, "")
		return w.Body.String()
	}
	if s := state(); !strings.Contains(s, `"store":false`) || !strings.Contains(s, `"repo":true`) {
		t.Error("normal version")
	}
	t.Setenv("STORE", "1")
	if s := state(); !strings.Contains(s, `"store":true`) || !strings.Contains(s, `"repo":false`) {
		t.Error("Store version")
	}
	updateLoop() // must return at once
	if openKnown("startup") != nil || openKnown("colors") != nil || !slices.Contains(sim.opened, "OPEN ms-settings:startupapps") {
		t.Error("Windows Settings", sim.opened)
	}
}

// Every text on the page and in the error messages must have a Turkish translation.
func TestTurkish(t *testing.T) {
	d := trDict()
	b, _ := os.ReadFile("ui/index.html")
	html := regexp.MustCompile(`(?s)<script.*|<!--.*?-->|<title>.*?</title>`).ReplaceAllString(string(b), "")
	var want []string
	for _, m := range regexp.MustCompile(`>([^<>]+)<|(?:aria-label|title|placeholder)="([^"]+)"`).FindAllStringSubmatch(html, -1) {
		want = append(want, strings.TrimSpace(m[1]+m[2]))
	}
	fs, _ := os.ReadDir(".")
	for _, f := range fs {
		if n := f.Name(); strings.HasSuffix(n, ".go") && !strings.HasSuffix(n, "_test.go") && !strings.HasPrefix(n, "sys_sim") {
			b, _ := os.ReadFile(n)
			for _, m := range regexp.MustCompile(`(?:Errorf|errors\.New)\("([A-Z%](?:[^"\\]|\\.)*)"`).FindAllStringSubmatch(string(b), -1) {
				s, i := strings.ReplaceAll(m[1], `\"`, `"`), 0
				want = append(want, regexp.MustCompile(`%[svd]|%08X`).ReplaceAllStringFunc(s, func(string) string { i++; return "{" + string(rune('0'+i-1)) + "}" }))
			}
		}
	}
	letters := regexp.MustCompile(`\pL{2}`)
	for _, s := range want {
		if _, ok := d[s]; !ok && letters.MatchString(s) {
			t.Errorf("not translated: %q", s)
		}
	}
}
