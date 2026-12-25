//go:build !windows || sim

package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

func reset(t *testing.T, kind string) {
	t.Helper()
	d := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", d)
	t.Setenv("APPDATA", d)
	speed = 100
	for len(simQ) > 0 {
		<-simQ
	}
	sim.wins, sim.dcs, sim.bmps = map[uintptr]*simWin{}, map[uintptr]*simDC{}, map[uintptr]*simBmp{}
	sim.reg, sim.procs = map[string][]byte{}, map[uint32]string{4: "System", 10: "explorer.exe", 77: "Nitdeck.exe"}
	sim.taken, sim.calls, sim.touched = map[[2]int]bool{}, map[string]int{}, map[uintptr]map[string]int{}
	sim.balloon, sim.beeps, sim.es, sim.power, sim.barHide = "", 0, 0, true, false
	sim.regKeys, sim.opened = map[string][]string{}, nil
	sim.apoDir = t.TempDir()
	os.MkdirAll(sim.apoDir+"/config", 0o755)
	simSetup(kind)
	sim.input = simTicks()
	sat.probed, sat.nv, sat.magOn, care.on, mixWas.now, mixWas.seen = false, false, false, false, 0, 0
	batt.list = nil
	a = &app{vals: map[string]value{}, cfg: loadConfig()}
	a.cfg.Mix.Out.Phone = dt990
	a.cfg.Mix.Out.load("music")
	layers = [lCount]layer{}
	guard.on.Store(false)
	guard.miss, guard.aim = 0, false
	tickNo, idleAlpha, blackOn, awayTicks, heldNow, useAcc, wasFull = 0, 0, false, 0, false, 0, false
	autoCand, autoWait = "", 0
	live.Store(nil)
	crossTest.Store(0)
	leaving.Store(false)
	crossShown, crossPic.px, hudNow.on = crossKey{}, nil, false
	stillWant.Store(nil)
	stillShown = false
	heat, heatID = newHeat(), ""
	procs.names = nil
	curveOrig = map[string][3][256]uint16{}
	jobs = nil
	if !openWindows() {
		t.Fatal("window")
	}
	a.scan(false)
}
func pump() {
	for len(simQ) > 0 {
		m := <-simQ
		if m.m != 0x113 && m.m != 0x12 {
			wndProc(m.h, uintptr(m.m), m.wp, m.lp)
		}
	}
}
func spin(n int) {
	for i := 0; i < n; i++ {
		tick()
	}
	pump()
}
func moveTo(x, y int32) { sim.cur, sim.input = point{x, y}, simTicks() }
func dot(size int) []byte {
	im := image.NewNRGBA(image.Rect(0, 0, size, size))
	im.Set(size/2, size/2, color.NRGBA{0, 255, 102, 255})
	var b bytes.Buffer
	png.Encode(&b, im)
	return b.Bytes()
}

func TestCore(t *testing.T) {
	c := parseCaps("(prot(monitor)cmds(01 02)vcp(02 10 12 14(05 08 0B) 60( 0F 11)2D F8")
	if len(c[0x14]) != 3 || c[0x14][2] != 0x0B || len(c[0x60]) != 2 {
		t.Error("value lists", c)
	}
	if _, x := c[0x05]; x {
		t.Error("a sub value was taken for a code")
	}
	if _, x := c[0xF8]; !x || len(parseCaps("")) != 0 {
		t.Error("truncated text")
	}
	m := rect{0, 0, 2560, 1440}
	area := func(r rect) int64 { return int64(max(0, r.w())) * int64(max(0, r.h())) }
	for _, w := range []rect{{100, 100, 900, 700}, {-8, -8, 1280, 1448}, m, {3000, 0, 4000, 900}} {
		s := area(w.inter(m))
		for _, r := range focusRects(m, w) {
			if !r.empty() {
				s += area(r)
			}
		}
		if s != area(m) {
			t.Error("focus area", w, s)
		}
	}
	for _, x := range []struct {
		f, to, n int
		want     bool
	}{{1380, 420, 1400, true}, {1380, 420, 60, true}, {1380, 420, 420, false}, {600, 700, 650, true}, {600, 600, 600, false}} {
		if inNight(x.f, x.to, x.n) != x.want {
			t.Error("night", x)
		}
	}
}

// The curve must keep pure black, never fall and never cross the limit Windows accepts.
func TestCurve(t *testing.T) {
	for b := 0; b <= 100; b += 5 {
		for g := 70; g <= 140; g += 5 {
			for w := 0; w <= 100; w += 10 {
				r := curve{Black: b, Gamma: g, Warm: w, Lift: 0, Sat: 100}.ramp()
				for k := range r {
					if r[k][0] != 0 {
						t.Fatal("black got lighter")
					}
					for i := range r[k] {
						if i > 0 && r[k][i] < r[k][i-1] {
							t.Fatal("falling curve", b, g, w, k, i)
						}
						if x := float64(r[k][i]); x < float64(i)*128 || x > 32895+float64(i)*128 {
							t.Fatal("Windows would refuse", b, g, w, k, i, x)
						}
					}
				}
			}
		}
	}
	if (curve{Black: 0, Gamma: 100, Warm: 0, Lift: 0, Sat: 100}).ramp() != identityRamp() {
		t.Error("neutral curve is not linear")
	}
}

func TestScanModels(t *testing.T) {
	reset(t, "g61")
	m, _ := a.selLocked()
	if m.Model != "G61SD" || !m.Samsung || m.MaxHz != 240 || m.Hz != 60 || m.HDR != 1 || m.Edid.Year != 2024 {
		t.Errorf("%+v", m)
	}
	for _, k := range []string{"bri", "con", "sharp", "tone", "red", "green", "blue"} {
		if _, ok := a.vals[k]; !ok {
			t.Error("missing", k)
		}
	}
	for _, k := range []string{"pic", "be", "aim", "sync", "eye", "light"} {
		if _, ok := a.vals[k]; ok {
			t.Error("a missing setting showed up", k)
		}
	}
	if o := a.vals["tone"].Opts; len(o) != 4 || o[0] != 5 {
		t.Error("tone options", o)
	}
	if a.set("be", 5) == nil || a.set("eb", 1) == nil || a.set("tone", 3) == nil {
		t.Error("wrote an unsupported setting")
	}
	if err := a.set("bri", 999); err != nil || sim.mons[0].vcp[0x10].cur != 50 {
		t.Error("limit", err)
	}
	reset(t, "g60")
	if a.vals["be"].V != 5 || a.vals["light"].Max != 1 || a.vals["pic"].Proof != "" {
		t.Error("g60", a.vals)
	}
	if err := a.set("pic", 6); err != nil || a.vals["pic"].Proof != "ok" || a.vals["blue"].V != 50 {
		t.Error("picture mode", err, a.vals["pic"], a.vals["blue"])
	}
	reset(t, "old")
	if err := a.set("be", 9); err == nil || a.vals["be"].Proof != "no" || a.vals["be"].V != 5 {
		t.Error("an ignored write went unnoticed", err, a.vals["be"])
	}
	reset(t, "g61open")
	if _, ok := a.vals["aim"]; ok {
		t.Error("early")
	}
	if err := a.wideSet(true); err != nil || a.vals["aim"].Max != 7 {
		t.Error("wide set", err)
	}
	a.wideSet(false)
	if _, ok := a.vals["aim"]; ok {
		t.Error("not reverted")
	}
	reset(t, "g61")
	a.cfg.Monitor = sim.mons[1].id
	a.scan(false)
	if m, _ := a.selLocked(); m.Name != "L27i-4A" || a.vals["bri"].Max != 100 || a.cfg.vendorOn(m) {
		t.Error("Lenovo", m, a.vals)
	}
}

func TestLayers(t *testing.T) {
	reset(t, "g61")
	a.cfg.Taskbar, a.cfg.Focus = true, true
	spin(3)
	l := simLayers(true)
	if len(l) != 5 {
		t.Fatal("layer count", len(l))
	}
	var bar *simWin
	for _, w := range l {
		if w.ex != 0x080800A8 {
			t.Error("a layer blocks clicks")
		}
		if w.rc == (rect{0, 1392, 2560, 1440}) {
			bar = w
		}
	}
	if bar == nil || bar.alpha != 60*255/100 {
		t.Fatal("no taskbar layer")
	}
	moveTo(500, 1410)
	spin(1)
	if bar.vis {
		t.Error("stayed dark under the mouse")
	}
	moveTo(900, 500)
	h := simOpen("movie.exe", "Film", rect{}, true)
	spin(2)
	if len(simLayers(true)) != 0 {
		t.Error("layer over a full screen window")
	}
	// With the taskbar hidden, a maximized window must not count as full screen.
	sim.wins[h].style, sim.wins[h].zoom = 0x15CF0000, true
	spin(1)
	if live.Load().Full {
		t.Error("a maximized window was taken for full screen")
	}
	simClose("movie.exe")
	// Idle
	a.cfg.Focus, a.cfg.Taskbar = false, false
	sim.input = simTicks() - 200000
	spin(40)
	if l := simLayers(true); len(l) != 1 || l[0].alpha != 92*255/100 || l[0].rc != sim.mons[0].rc {
		t.Error("idle dimming")
	}
	moveTo(901, 500)
	spin(1)
	if len(simLayers(true)) != 0 {
		t.Error("did not light up when the mouse moved")
	}
	sim.input, sim.es = simTicks()-200000, 2
	tickNo = 0
	spin(40)
	if len(simLayers(true)) != 0 {
		t.Error("dimmed during a video")
	}
	// Moving to the other screen
	sim.es, tickNo = 0, 0
	a.cfg.Away, a.cfg.AwaySeconds = true, 5
	simOpen("notes.exe", "Notes", rect{2700, 300, 3600, 900}, false)
	moveTo(3000, 500)
	spin(80)
	if l := simLayers(true); len(l) != 1 || l[0].rc != sim.mons[0].rc {
		t.Error("did not dim while on the other screen", len(l))
	}
	moveTo(100, 100)
	spin(1)
	if len(simLayers(true)) != 0 {
		t.Error("did not light up on return")
	}
}

// The main promise: while a protected game runs there is no window of ours on the screen, the game is asked nothing and the screen isn't read.
func TestGuard(t *testing.T) {
	for _, exe := range []string{"VALORANT-Win64-Shipping.exe", "League of Legends.exe", "cs2.exe", "cod25-cod.exe"} {
		reset(t, "g60")
		a.cfg.Taskbar, a.cfg.Focus, a.cfg.Aim = true, true, aim{2, true}
		setCrossPNG(dot(65), 100)
		a.cfg.Cross.On, a.cfg.Cross.Apps = true, []string{strings.ToLower(exe)}
		spin(2)
		if len(simLayers(false)) == 0 {
			t.Fatal("there should be a layer first")
		}
		h := simOpen(exe, "Game", rect{}, true)
		tick() // the first moment it comes to the front
		if n := len(simLayers(false)); n != 0 || !guard.on.Load() {
			t.Fatal(exe, "a window stayed while it was open", n)
		}
		before := sim.calls["CreateWindowExW"] + sim.calls["StretchBlt"] + sim.calls["GetDC"]
		blackout()
		hud("Test", "5", .5)
		spin(200)
		if after := sim.calls["CreateWindowExW"] + sim.calls["StretchBlt"] + sim.calls["GetDC"]; after != before || len(simLayers(false)) != 0 {
			t.Error(exe, "touched the screen while protected")
		}
		for q := range sim.touched[h] {
			if q != "GetWindowThreadProcessId" {
				t.Error("asked the game window:", q)
			}
		}
		time.Sleep(60 * time.Millisecond)
		if sim.mons[0].vcp[0xED].cur != 2 {
			t.Error("monitor crosshair did not turn on")
		}
		// Going to the desktop changes nothing, the protection lasts as long as the game runs
		simFocus(func() uintptr {
			for h, w := range sim.wins {
				if w.title == "News" {
					return h
				}
			}
			return 0
		}())
		spin(60)
		if len(simLayers(false)) != 0 {
			t.Error("layer came back while the game was in the background")
		}
		simClose(exe)
		procs.at = time.Time{}
		for i := 0; i < 4; i++ {
			procs.at = time.Time{}
			spin(25)
		}
		if guard.on.Load() || len(simLayers(true)) == 0 {
			t.Error("did not come back after the game closed")
		}
		time.Sleep(60 * time.Millisecond)
		if sim.mons[0].vcp[0xED].cur != 0 {
			t.Error("monitor crosshair did not turn off")
		}
	}
}

func TestCross(t *testing.T) {
	reset(t, "g61")
	setCrossPNG(dot(64), 100)
	simOpen("adventure.exe", "Adventure", rect{}, true)
	a.cfg.Cross.On = true
	spin(2)
	if len(simLayers(true)) != 0 {
		t.Error("drawn in a game that is not allowed")
	}
	toggleCross()
	spin(2)
	l := simLayers(true)
	if len(l) != 1 || l[0].rc != (rect{1280 - 32, 720 - 32, 1280 + 32, 720 + 32}) {
		t.Fatal("crosshair is not centered", l)
	}
	if i := (32*64 + 32) * 4; l[0].pic[i+1] != 255 || l[0].pic[i+2] != 0 || l[0].pic[i] != 102 {
		t.Error("color order", l[0].pic[i:i+4])
	}
	toggleCross()
	spin(1)
	if len(simLayers(true)) != 0 {
		t.Error("did not turn off")
	}
	simClose("adventure.exe")
	simOpen("windowed.exe", "P", rect{400, 200, 1400, 1000}, false)
	a.cfg.Cross.Apps = []string{"windowed.exe"}
	a.cfg.Cross.On, a.cfg.Cross.X = true, 3
	spin(1)
	if l := simLayers(true); len(l) != 1 || l[0].rc.L != 900-32+3 || l[0].rc.T != (244+1000)/2-32 {
		t.Error("wrong center in a windowed game", l[0].rc)
	}
	// In a browser the hotkey only shows a preview and doesn't add the browser to the games
	simClose("windowed.exe")
	a.cfg.Cross.Apps = nil
	spin(1)
	toggleCross()
	spin(1)
	if len(a.cfg.Cross.Apps) != 0 || len(simLayers(true)) != 1 {
		t.Error("a browser was taken for a game", a.cfg.Cross.Apps)
	}
	crossTest.Store(0)
	// Hotkey in a protected game: if the monitor has no crosshair, only a sound
	simOpen("VALORANT-Win64-Shipping.exe", "V", rect{}, true)
	spin(1)
	toggleCross()
	if sim.beeps != 1 || len(simLayers(false)) != 0 {
		t.Error("beeps", sim.beeps)
	}
}

func TestSixHours(t *testing.T) {
	reset(t, "g61")
	m, _ := a.selLocked()
	sec := func(n int64) {
		for i := int64(0); i < n; i++ {
			useAcc += time.Second
			spin(1)
		}
	}
	a.cfg.Usage[m.ID] = 6*3600 - 2
	sec(1)
	if sim.balloon != "" {
		t.Error("early")
	}
	sec(2)
	if !strings.HasPrefix(sim.balloon, "Screen on for 6 h") {
		t.Error("no reminder after 6 hours", sim.balloon)
	}
	sim.balloon = ""
	sec(5)
	if sim.balloon != "" {
		t.Error("repeated right away")
	}
	a.cfg.Usage[m.ID] = 12*3600 - 1
	simOpen("game.exe", "Game", rect{}, true)
	sec(8)
	if sim.balloon != "" {
		t.Error("interrupted a full screen app")
	}
	simClose("game.exe")
	sec(2)
	if !strings.HasPrefix(sim.balloon, "Screen on for 12 h") {
		t.Error("no reminder after the game", sim.balloon)
	}
	a.cfg.Lit[m.ID] = time.Now().Unix() - 2000
	sec(1)
	if a.cfg.Usage[m.ID] > 5 || a.cfg.Snooze[m.ID] != 6*3600 {
		t.Error("did not reset after a half hour rest", a.cfg.Usage[m.ID])
	}
	a.cfg.Usage[m.ID] = 20000
	a.do("care", &req{Op: "done"})
	if a.cfg.Usage[m.ID] != 0 || a.cfg.Snooze[m.ID] != 6*3600 {
		t.Error("not reset")
	}
	a.cfg.Usage[m.ID] = 7000
	a.do("care", &req{Op: "snooze"})
	if a.cfg.Snooze[m.ID] != 10600 {
		t.Error("snooze")
	}
	a.do("cfg", &req{Cfg: json.RawMessage(`{"careHours":2}`)})
	if a.cfg.Snooze[m.ID] != 7200 {
		t.Error("interval change", a.cfg.Snooze[m.ID])
	}
}

func TestRules(t *testing.T) {
	reset(t, "g60")
	a.cfg.Rules = []rule{{"game.exe", "Game", 0, "1920x1080@240"}}
	a.set("bri", 20)
	simOpen("game.exe", "Game", rect{}, true)
	spin(30)
	time.Sleep(60 * time.Millisecond)
	if a.vals["bri"].V != 50 || a.cfg.AutoKey != "r:game.exe" || a.cfg.Curve.Black != 35 {
		t.Error("rule not applied", a.vals["bri"], a.cfg.AutoKey, a.cfg.Curve)
	}
	if sim.ramp[`\\.\DISPLAY1`] == identityRamp() {
		t.Error("curve not written")
	}
	if m := sim.mons[0]; m.hz != 240 || m.regHz != 360 {
		t.Error("game resolution was not applied temporarily", m.hz, m.regHz)
	}
	simClose("game.exe")
	spin(30)
	if a.cfg.AutoKey == "" {
		t.Error("went back without waiting")
	}
	spin(40)
	time.Sleep(60 * time.Millisecond)
	if a.vals["bri"].V != 20 || a.cfg.AutoKey != "" || !a.cfg.Curve.neutral() || sim.mons[0].hz != 360 {
		t.Error("old settings did not come back", a.vals["bri"], a.cfg.Curve)
	}
}

// If the computer shuts down in night mode, the old brightness must be back in the morning.
func TestNightSurvivesRestart(t *testing.T) {
	reset(t, "g61")
	a.set("bri", 35)
	a.switchAuto("night", 4)
	if a.vals["bri"].V != 8 {
		t.Fatal("night", a.vals["bri"].V)
	}
	a = &app{vals: map[string]value{}, cfg: loadConfig()}
	a.scan(false)
	if a.cfg.AutoKey != "night" || a.cfg.AutoSave == nil {
		t.Fatal("no record")
	}
	a.switchAuto("", -1)
	if a.vals["bri"].V != 35 || a.cfg.AutoSave != nil {
		t.Error("morning", a.vals["bri"].V)
	}
}

func TestCurveKeepsCalibration(t *testing.T) {
	reset(t, "g61")
	cal := identityRamp()
	for i := range cal[2] {
		cal[2][i] = uint16(float64(cal[2][i]) * .9)
	}
	sim.ramp[`\\.\DISPLAY1`] = cal
	a.setCurve(curve{Black: 0, Gamma: 100, Warm: 0, Lift: 0, Sat: 100})
	if sim.calls["SetDeviceGammaRamp"] != 0 {
		t.Error("neutral curve written for nothing")
	}
	if err := a.setCurve(curve{Black: 50, Gamma: 110, Warm: 40, Lift: 0, Sat: 100}); err != nil {
		t.Fatal(err)
	}
	if sim.ramp[`\\.\DISPLAY1`] == cal {
		t.Error("not written")
	}
	restoreCurves()
	if sim.ramp[`\\.\DISPLAY1`] != cal {
		t.Error("calibration did not come back")
	}
}

func TestHeat(t *testing.T) {
	h := newHeat()
	l := make([]uint8, gw*gh)
	for x := 0; x < gw; x++ {
		l[(gh-1)*gw+x], l[(gh-2)*gw+x] = 230, 230
	}
	for i := 0; i < 200 && h.masked() == 0; i++ {
		h.add(l, 1, 10*time.Second, true, 15, .65)
	}
	if h.Hours < .24 || h.Hours > .27 {
		t.Error("wait time", h.Hours)
	}
	if v := h.view(); !v.Bar || v.Zone != "bottom strip" || v.Cells[gw*gh-1] != 255 || v.Cells[0] != 0 {
		t.Error(v.Zone, v.Ratio)
	}
	if h.masked() != gw*2 {
		t.Error("still area", h.masked())
	}
	// Dimming darkens the captured image, that must not switch it off again
	d := slices.Clone(l)
	for i := range d {
		d[i] = uint8(int(d[i]) * 65 / 100)
	}
	for i := 0; i < 5; i++ {
		h.add(d, 1, 2*time.Second, true, 15, .65)
	}
	if h.masked() != gw*2 {
		t.Error("dimming flickered", h.masked())
	}
	d[gw*gh-1] = 20
	h.add(d, 1, 2*time.Second, true, 15, .65)
	if h.masked() != gw*2-1 {
		t.Error("changed area did not light up")
	}
	px := stillPixels(h.alphas(), 640, 360, .35)
	if px[(359*640+300)*4+3] < 60 || px[3] != 0 {
		t.Error("mask", px[(359*640+300)*4+3])
	}
}

func TestHz(t *testing.T) {
	reset(t, "g61")
	if a.setHz(500) == nil {
		t.Error("missing rate")
	}
	if err := a.setHz(240); err != nil || sim.mons[0].hz != 240 || sim.mons[0].regHz != 60 {
		t.Error("temporary change", err)
	}
	if a.keepHz() != nil || sim.mons[0].regHz != 240 {
		t.Error("not kept")
	}
	if a.keepHz() == nil {
		t.Error("second confirm")
	}
	a.setHz(144)
	time.Sleep(60 * time.Millisecond)
	a.setHz(120)
	time.Sleep(300 * time.Millisecond) // both timers have run out
	if sim.mons[0].hz != 240 {
		t.Error("an unconfirmed rate stayed", sim.mons[0].hz)
	}
}

func TestHudAndKeys(t *testing.T) {
	reset(t, "g61")
	spin(1)
	a.nudge(1)
	pump()
	if a.vals["bri"].V != 32 || len(simLayers(true)) != 1 {
		t.Error("brightness shortcut", a.vals["bri"].V, len(simLayers(true)))
	}
	hudNow.from = time.Now().Add(-5 * time.Second)
	hudStep()
	if len(simLayers(true)) != 0 {
		t.Error("hud did not close")
	}
	sim.taken[[2]int{6, 'K'}] = true
	if a.do("key", &req{K: "cross", Mods: 0, VK: 'K'}) == nil || a.do("key", &req{K: "cross", Mods: 3, VK: 'N'}) == nil {
		t.Error("invalid shortcut accepted")
	}
	go func() {
		for i := 0; i < 50; i++ {
			time.Sleep(5 * time.Millisecond)
			pump()
		}
	}()
	if err := a.do("key", &req{K: "cross", Mods: 6, VK: 'K', Label: "Ctrl + Shift + K"}); err == nil {
		t.Error("taken shortcut went unnoticed")
	}
}

func TestServer(t *testing.T) {
	reset(t, "g61")
	a.url, a.token = "http://127.0.0.1:8765", "secret"
	do := func(m, path, host, tok, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(m, "http://"+host+path, strings.NewReader(body))
		r.Header.Set("X-N", tok)
		w := httptest.NewRecorder()
		a.handler().ServeHTTP(w, r)
		return w
	}
	ok := "127.0.0.1:8765"
	if do("GET", "/api/state", ok, "wrong", "").Code != 403 || do("GET", "/api/state", "evil.site", "secret", "").Code != 403 {
		t.Error("unauthorized access")
	}
	var s map[string]any
	if w := do("GET", "/api/state", ok, "secret", ""); w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &s) != nil || s["guard"] != "" {
		t.Error("state", w.Code)
	}
	do("POST", "/api/cfg", ok, "secret", `{"cfg":{"focusLevel":9999,"usage":{"x":5},"modes":[],"caps":{"a":"b"},"cross":{"alpha":50,"apps":["evil.exe"]}}}`)
	if a.cfg.FocusLevel != 95 || a.cfg.Usage["x"] != 0 || len(a.cfg.Modes) != 5 || a.cfg.Caps["a"] != "" || a.cfg.Cross.Alpha != 50 || len(a.cfg.Cross.Apps) != 0 {
		t.Error("patch limits", a.cfg.FocusLevel, a.cfg.Cross)
	}
	if w := do("POST", "/api/guard", ok, "secret", `{"exe":"valorant-win64-shipping.exe","on":false}`); !strings.Contains(w.Body.String(), "Riot games") {
		t.Error("Riot lock")
	}
	do("POST", "/api/guard", ok, "secret", `{"exe":"cs2.exe","on":false}`)
	if _, on := a.cfg.guarded("cs2.exe"); on {
		t.Error("protection did not turn off")
	}
	do("POST", "/api/guard", ok, "secret", `{"exe":"C:\\Games\\Fresh.exe","name":"Fresh","op":"add"}`)
	if g, on := a.cfg.guarded("fresh.exe"); !on || !g.User {
		t.Error("added game")
	}
	if w := do("POST", "/api/app", ok, "secret", `{"exe":"fresh.exe","on":true}`); !strings.Contains(w.Body.String(), "protected") {
		t.Error("crosshair allowed in a protected game")
	}
	if c := do("GET", "/", ok, "", "").Code; c != http.StatusOK {
		t.Error("page", c)
	}
}

func TestSaveLoad(t *testing.T) {
	reset(t, "g61")
	a.cfg.Modes[1].Name = "Short\nname that is way too long"
	a.cfg.CareHours = 6
	a.cfg.fix()
	a.saveLocked()
	c := loadConfig()
	if c.Modes[1].Name != "Shortname that" || c.CareHours != 6 || len(c.Keys) != 7 {
		t.Errorf("%q %d", c.Modes[1].Name, c.CareHours)
	}
	os.WriteFile(dataDir()+"/settings.json", []byte("{broken"), 0o600)
	if c = loadConfig(); len(c.Modes) != 5 {
		t.Error("damaged file")
	}
}

// A bright still area dims after 1 minute, a dark one never does.
func TestStillMinute(t *testing.T) {
	c := defaults()
	c.StillMinutes = 1
	c.fix()
	h, l := newHeat(), make([]uint8, gw*gh)
	l[0], l[1] = 200, 40
	for i := 0; i < 7; i++ {
		if h.add(l, 1, 10*time.Second, true, float64(c.StillMinutes), .5); i == 5 && h.mask[0] {
			t.Fatal("dimmed too early")
		}
	}
	h.add(l, 1, 10*time.Second, true, float64(c.StillMinutes), .5)
	if !h.mask[0] || h.mask[1] {
		t.Fatal(h.mask[0], h.mask[1])
	}
}
