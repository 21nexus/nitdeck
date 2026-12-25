//go:build !windows || sim

package main

import (
	"bytes"
	"math"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// The published DT 990 correction has a preamp of -6.7 dB. Our own calculation must land in the same place.
func TestPreamp(t *testing.T) {
	s := eqSide{Auto: true, Bands: phoneBands(dt990)}
	if p := s.pre(); p > -6 || p < -7.6 {
		t.Errorf("DT990 preamp %.1f", p)
	}
	for _, n := range slices.Concat(outPresets, inPresets) {
		s := eqSide{Phone: dt990}
		s.load(n)
		if top := eqPeak(s.Bands) + s.pre(); top > 0.001 || s.pre() < -12 {
			t.Errorf("%s: preamp %.1f, peak %.2f", n, s.pre(), top)
		}
	}
	if p := (eqSide{Auto: true}).pre(); p != 0 {
		t.Error("preamp on a flat profile", p)
	}
}

func TestAPOText(t *testing.T) {
	reset(t, "g61")
	d := audioDevices()
	if len(d) != 6 || !d[0].Focus || d[0].Full != "Headphones (Scarlett Solo 4th Gen)" {
		t.Fatalf("%+v", d)
	}
	if cardDriver() != "windows" {
		t.Error("driver", cardDriver())
	}
	a.cfg.Mix.On = true
	if err := a.mixDone(); err != nil {
		t.Fatal(err)
	}
	read := func() string { b, _ := os.ReadFile(apoConfigDir() + "/nitdeck.txt"); return string(b) }
	x := read()
	for _, w := range []string{
		"Device: 11111111-aaaa-4bbb-8ccc-000000000001; Headphones Scarlett Solo 4th Gen\n",
		"Device: 11111111-aaaa-4bbb-8ccc-000000000002; Analogue 1 + 2 Scarlett Solo 4th Gen\n",
		"Filter 1: ON LSC Fc 105 Hz Gain 10.1 dB Q 0.70\n", "Filter 1: ON HP Fc 80 Hz\n", "\nDevice: all\n",
	} {
		if !strings.Contains(x, w) {
			t.Errorf("missing: %q\n%s", w, x)
		}
	}
	a.mixDone()
	if b, _ := os.ReadFile(apoConfigDir() + "/config.txt"); strings.Count(string(b), "Include: nitdeck.txt") != 1 {
		t.Errorf("config.txt %q", b)
	}
	a.cfg.Mix.On = false
	a.mixDone()
	if x = read(); strings.Contains(x, "Filter") {
		t.Error("filters stayed while off", x)
	}
	// The id changes with another USB port, the device must be found by name
	s := eqSide{Dev: "{old}", Name: "Headphones (Scarlett Solo 4th Gen)"}
	if g, ok := s.device(d, true); !ok || g.ID != gOut {
		t.Error("not found by name", g)
	}
	setUsbSuspend(true)
	if c := strings.Join(sim.opened, "\n"); !strings.Contains(c, "SCHEME_CURRENT 2a737441-1930-4402-8d77-b2bebba308a3 48e6b7a6-50f5-4782-a5d4-53bb8f07e226 0") {
		t.Error(c)
	}
}

// Changes must stay in their profile and survive a visit to another one.
func TestProfiles(t *testing.T) {
	reset(t, "g61")
	s := &a.cfg.Mix.Out
	*s = s.fix(outPresets)
	s.remember()
	if len(s.Own) != 0 {
		t.Error("an untouched profile counted as changed")
	}
	s.Bands[0].Gain = 3
	s.remember()
	s.load("footstep")
	if len(s.Bands) != 6 {
		t.Error("footsteps")
	}
	s.load("music")
	if s.Bands[0].Gain != 3 {
		t.Error("change lost")
	}
	delete(s.Own, s.ownKey("music"))
	s.load("music")
	if s.Bands[0].Gain != 10.1 {
		t.Error("not reset")
	}
}

func TestStrips(t *testing.T) {
	reset(t, "g61")
	for _, n := range []string{"discord.exe", "spotify.exe", "robloxplayerbeta.exe"} {
		simProc(n)
	}
	audio.at = time.Time{}
	l := a.readMixer()
	var names []string
	for _, s := range l {
		names = append(names, s.Kind+":"+s.Name)
	}
	if want := []string{"out:Headphones (Scarlett Solo 4th Gen)", "app:Discord", "app:Roblox", "app:Spotify", "app:Windows", "in:Analogue 1 + 2 (Scarlett Solo 4th Gen)"}; !slices.Equal(names, want) {
		t.Fatal(names)
	}
	if l[0].Rate != 48000 || !l[0].Def || l[0].Vol != 72 || l[0].Peak <= 0 || l[5].Ch != 4 {
		t.Errorf("%+v", l[0])
	}
	if err := writeStrip("spotify.exe", 31, false); err != nil {
		t.Error(err)
	}
	writeStrip(gMic, -1, true)
	l = a.readMixer()
	if l[3].Vol != 31 || l[1].Vol != 72 || !l[5].Mute || l[0].Mute {
		t.Errorf("%+v", l)
	}
	if writeStrip("none.exe", 10, false) == nil {
		t.Error("missing channel")
	}
}

func TestSaturation(t *testing.T) {
	reset(t, "g61")
	a.refreshSat()
	runJobs()
	if sat.magOn {
		t.Error("Windows filter turned on while neutral")
	}
	a.setCurve(curve{Sat: 160})
	runJobs()
	if m := ss.mag; math.Abs(float64(m[0][0])-1.47244) > .001 || math.Abs(float64(m[0][1]+.12756)) > .001 {
		t.Error(m)
	}
	for _, c := range []curve{{Sat: 300}, {Hue: 90}, {Vision: 1}, {Vision: 2}, {Vision: 3}, {SR: 180, SB: 30}, {Sat: 250, Vib: 150, Hue: -40, Vision: 1}} {
		m := c.colorMat(true)
		for j := 0; j < 3; j++ { // gray must stay gray
			if s := m[0][j] + m[1][j] + m[2][j]; math.Abs(float64(s)-1) > .002 {
				t.Error("gray shifted", c, j, s)
			}
		}
	}
	guard.on.Store(true)
	a.refreshSat()
	runJobs()
	if ss.mag != satMatrix(100) || sat.magOn {
		t.Error("filter stayed in a protected game")
	}
	guard.on.Store(false)
	a.refreshSat()
	runJobs()
	if !sat.magOn {
		t.Error("did not come back after the game")
	}
	restoreSat()

	t.Setenv("NV", "1")
	reset(t, "g61")
	ss.nvCur = 55
	a.setCurve(curve{Vib: 200, Sat: 150})
	runJobs()
	if ss.nvCur != 100 || ss.mag != satMatrix(150) {
		t.Error("NVIDIA", ss.nvCur, ss.mag[0][0])
	}
	a.setCurve(curve{Sat: 150})
	if ss.nvCur != 55 {
		t.Error("neutral", ss.nvCur)
	}
	a.setCurve(curve{Sat: 1}) // black and white stays on one monitor: the Windows filter isn't opened
	runJobs()
	if ss.nvCur > 1 || sat.magOn {
		t.Error("black and white", ss.nvCur, sat.magOn)
	}
	a.setCurve(curve{Sat: 150})
	guard.on.Store(true) // with the filter gone the driver takes over the saturation
	a.refreshSat()
	if ss.nvCur != 78 {
		t.Error("driver in a protected game", ss.nvCur)
	}
	restoreSat()
	if ss.nvCur != 55 {
		t.Error("old value did not come back", ss.nvCur)
	}
}

// The night key must work in protected games too and leave the user's own settings exactly as they were.
func TestNightKey(t *testing.T) {
	reset(t, "g61")
	dev := sim.mons[0].dev
	a.setCurve(curve{Sat: 150, High: -20})
	runJobs()
	was, cfg := sim.ramp[dev], a.cfg.Curve
	simOpen("cs2.exe", "CS", rect{}, true)
	spin(1)
	toggleNight()
	if !guard.on.Load() || sim.ramp[dev][0][20] <= was[0][20] || sim.ramp[dev][0][0] != was[0][0] || a.cfg.Curve != cfg {
		t.Error("night vision did not turn on", guard.on.Load(), was[0][20], sim.ramp[dev][0][20])
	}
	a.setCurve(curve{Sat: 150, High: -20, Warm: 30}) // night stays on when a setting changes
	if sim.ramp[dev][0][20] <= was[0][20] {
		t.Error("a setting turned night vision off")
	}
	a.setCurve(cfg)
	toggleNight()
	if sim.ramp[dev] != was {
		t.Error("old color did not come back")
	}
	if err := a.do("key", &req{K: "night", VK: 0x79, Label: "F10"}); err != nil && !strings.Contains(err.Error(), "another program") {
		t.Error("a single F key was not accepted", err)
	}
}

// As soon as the Rust launcher shows up the app must close itself and leave no layer, tray icon, color or window.
func TestRustQuits(t *testing.T) {
	for _, exe := range []string{"Rust.exe", "RustClient.exe"} {
		reset(t, "g61")
		dev := sim.mons[0].dev
		clean := identityRamp()
		a.cfg.Taskbar, a.cfg.Mix.On, a.cfg.Mix.Swap = true, true, true
		a.setCurve(curve{Sat: 200, Gamma: 130})
		toggleNight()
		spin(3)
		if len(simLayers(false)) == 0 || !sat.magOn || sim.ramp[dev] == clean {
			t.Fatal("test setup failed")
		}
		sim.procs[4242] = strings.ToLower(exe)
		procs.at = time.Time{}
		quit := func() (hit bool) {
			for len(simQ) > 0 {
				if m := <-simQ; m.m == 0x12 {
					hit = true
				}
			}
			return
		}
		for i := 0; i < 11 && !leaving.Load(); i++ {
			tick()
		}
		if !leaving.Load() || !quit() {
			t.Fatal(exe, "Nitdeck did not close when it started")
		}
		if len(simLayers(false)) != 0 || sat.magOn || ss.mag != satMatrix(100) || sim.ramp[dev] != clean {
			t.Error(exe, "left something behind")
		}
		if a.cfg.Mix.Out.Preset != "footstep" {
			t.Error("the footstep profile should be on for the game", a.cfg.Mix.Out.Preset)
		}
		n := sim.calls["CreateWindowExW"]
		spin(30)
		if sim.calls["CreateWindowExW"] != n {
			t.Error("a window opened while closing")
		}
		if !rustAtStart(true) {
			t.Error("Nitdeck started while Rust was open")
		}
	}
	if rustOpen(map[uint32]string{1: "rustc.exe", 2: "trust.exe"}) {
		t.Error("another program was taken for Rust")
	}
}

// Removing the driver changes the card's name and id. The app must move to the new device and see the APO hook correctly.
func TestDriverSwap(t *testing.T) {
	reset(t, "g61")
	const oldDev, newDev = "{22222222-aaaa-4bbb-8ccc-000000000001}", gOut
	s := &a.cfg.Mix.Out
	s.Dev, s.Name, a.cfg.Mix.On = oldDev, "Speakers (Focusrite USB Audio)", true
	simAudio(oldDev, true, "Speakers", "Focusrite USB Audio", 1)
	sim.reg[mmRender+`\`+newDev+`\DeviceState`] = u32le(4)
	last := cardCheck("")
	read := func() string { b, _ := os.ReadFile(apoConfigDir() + "/nitdeck.txt"); return string(b) }
	if !strings.Contains(read(), strings.Trim(oldDev, "{}")) {
		t.Fatal(read())
	}
	gen := cardGen.Load()
	if cardCheck(last); cardGen.Load() != gen {
		t.Error("fired without a change")
	}
	sim.reg[mmRender+`\`+oldDev+`\DeviceState`] = u32le(4) // Focusrite driver removed
	sim.reg[mmRender+`\`+newDev+`\DeviceState`] = u32le(1)
	cardCheck(last)
	if !strings.Contains(read(), strings.Trim(newDev, "{}")) || cardGen.Load() != gen+1 {
		t.Error("did not move to the new device", read())
	}
	d := audioDevices()
	if s.attached(d, true) {
		t.Error("attached while not attached")
	}
	const apo = "{EACD2258-FCAC-4FF4-B36D-419E924A6D79}"
	sim.reg[mmRender+`\`+newDev+`\FxProperties\`+propFx+"13"] = append(u16le("{00000000-0000-0000-0000-000000000009}"), append(u16le(apo), 0, 0)...)
	sim.reg[`SOFTWARE\Classes\CLSID\`+apo+`\InprocServer32\`] = u16le(`C:\Program Files\EqualizerAPO\EqualizerAPO.dll`)
	if !s.attached(d, true) {
		t.Error("attachment not seen")
	}
}

func TestPower(t *testing.T) {
	s := eqSide{Auto: true, Power: 50, Bands: []eqBand{{true, "PK", 3000, 8, 1}, {true, "HP", 80, 0, 0}}}
	var b strings.Builder
	writeSide(&b, s)
	if !strings.Contains(b.String(), "Gain 4 dB") || s.pre() < -4.3 || s.Bands[0].Gain != 8 {
		t.Error(b.String())
	}
}

// At the extremes of every tone setting the curve must keep rising, black must stay black and the Windows limit must hold.
func TestTone(t *testing.T) {
	for _, sh := range []int{-100, 0, 100} {
		for _, hi := range []int{-100, 0, 100} {
			for _, co := range []int{50, 100, 150} {
				for _, br := range []int{50, 100, 150} {
					for _, ga := range []int{50, 100, 200} {
						for _, wa := range []int{-100, 100} {
							r := curve{Shad: sh, High: hi, Cont: co, Bright: br, Gamma: ga, Warm: wa, Lift: 100, R: 150, B: 50, Tint: wa, ShW: wa, HiW: -wa}.ramp()
							for k := range r {
								for i := range r[k] {
									if r[k][0] != 0 || i > 0 && r[k][i] < r[k][i-1] || float64(r[k][i]) > 32895+float64(i)*128 {
										t.Fatal(sh, hi, co, br, ga, wa, k, i)
									}
								}
							}
						}
					}
				}
			}
		}
	}
}

func TestLift(t *testing.T) {
	for b := 0; b <= 100; b += 20 {
		for l := 0; l <= 100; l += 5 {
			for g := 70; g <= 140; g += 10 {
				r := curve{Black: b, Gamma: g, Warm: 0, Lift: l, Sat: 100}.ramp()
				for i := range r[0] {
					if i > 0 && r[0][i] < r[0][i-1] || float64(r[0][i]) > 32895+float64(i)*128 || r[0][0] != 0 {
						t.Fatal(b, l, g, i, r[0][i])
					}
				}
			}
		}
	}
	if r := (curve{Black: 0, Gamma: 100, Warm: 0, Lift: 100, Sat: 100}).ramp(); r[0][10]/257 < 30 || r[0][200]/257 > 203 {
		t.Error("dark tone", r[0][10]/257, "light tone", r[0][200]/257)
	}
}

func TestCareColors(t *testing.T) {
	reset(t, "g61")
	speed = 1
	sim.input = 0
	startCare(careCfg{Colors: []string{"ff0000", "0000ff", "broken"}, Seconds: 2, Minutes: 1})
	runJobs()
	tick()
	c := func() [3]byte { im := simShot(sim.mons[0].rc, true); return [3]byte{im.Pix[0], im.Pix[1], im.Pix[2]} }
	if c() != [3]byte{255, 0, 0} || ss.es != 0x80000003 {
		t.Error("red", c())
	}
	care.from -= 2100
	tick()
	if c() != [3]byte{0, 0, 255} {
		t.Error("blue", c())
	}
	sim.input = simTicks() + 5000 // the mouse moved
	tick()
	if care.on || layers[lCare].shown || ss.es != 0x80000000 {
		t.Error("did not end on touch")
	}
	startCare(careCfg{Seconds: 5, Minutes: 1})
	runJobs()
	guard.on.Store(true)
	dropLayers()
	if care.on {
		t.Error("kept going in a protected game")
	}
	if len(careColors) != 9 || careColors[0] != "ff0000" {
		t.Error("color list broken", careColors)
	}
}

func TestBattery(t *testing.T) {
	reset(t, "g61")
	readBatteries()
	l := batteries()
	if len(l) != 3 || l[0].Kind != "mouse" || l[0].Pct != 82 || l[0].Name != "WLmouse Beast X Mini Pro" ||
		l[1].Kind != "keyboard" || l[1].Pct != 45 || l[2].Kind != "headset" || l[2].Name != "WH-1000XM4" {
		t.Fatalf("%+v", l)
	}
	q := make([]byte, 65)
	q[3], q[4], q[6] = 2, 2, 0x83
	if len(ss.wlSet) != 1 || !bytes.Equal(ss.wlSet[0], q) {
		t.Errorf("question sent to the mouse: %x", ss.wlSet)
	}
	ss.wl = [3]int{0, 0, 1} // mouse asleep, keep the last value
	readBatteries()
	if l = batteries(); l[0].Pct != 82 || !l[0].Sleep {
		t.Errorf("%+v", l[0])
	}
	n := ss.hidOp
	guard.on.Store(true)
	readBatteries()
	if ss.hidOp != n {
		t.Error("asked the device in a protected game")
	}
}

func TestMixAuto(t *testing.T) {
	reset(t, "g61")
	a.cfg.Mix.On, a.cfg.Mix.Swap = true, true
	step := func(v view) {
		for i := 0; i < 3; i++ {
			tickNo = 5
			a.mu.Lock()
			c := a.cfg
			a.mu.Unlock()
			mixAuto(&c, v)
		}
		time.Sleep(60 * time.Millisecond)
	}
	preset := func() string { a.mu.Lock(); defer a.mu.Unlock(); return a.cfg.Mix.Out.Preset }
	step(view{exe: "chrome.exe"})
	step(view{exe: "game.exe", full: true})
	if preset() != "footstep" {
		t.Error("in game", preset())
	}
	a.mu.Lock()
	a.cfg.Mix.Out.load("correction")
	a.mu.Unlock()
	// a manual choice must stay while the game runs
	step(view{exe: "game.exe", full: true})
	if preset() != "correction" {
		t.Error("manual choice overwritten")
	}
	step(view{exe: "chrome.exe", full: true}) // a full screen video is not a game
	if preset() != "music" {
		t.Error("after the game", preset())
	}
}

// A broken accent color falls back to the default, the bar of the notice is drawn in the chosen one.
func TestAccent(t *testing.T) {
	c := defaults()
	c.Accent = "red;}"
	if c.fix(); c.Accent != "4db5ff" {
		t.Fatal(c.Accent)
	}
	p := drawHud("Brightness", "50", .5, "5ad6a0").px[(109*hudW+300)*4:]
	if p[0] > .4 || p[1] < .8 || p[3] != 1 {
		t.Fatal("bar color", p[:4])
	}
}
