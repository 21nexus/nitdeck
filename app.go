package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"maps"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"time"
)

const version = "4.0"

type app struct {
	mu       sync.Mutex
	cfg      config
	mons     []monitor
	vals     map[string]value
	scanning bool
	scanned  bool
	badKeys  []string // hotkeys already taken by another program
	url      string
	token    string
	greeted  bool // the intro has played in this session
	hzWait   int  // refresh rate waiting to be confirmed
	ddc      sync.Mutex
}

var a = &app{vals: map[string]value{}, cfg: defaults()}

var (
	logMu    sync.Mutex
	logLines []string
)

func logf(f string, v ...any) {
	s := time.Now().Format("15:04:05 ") + fmt.Sprintf(f, v...)
	logMu.Lock()
	defer logMu.Unlock()
	if logLines = append(logLines, s); len(logLines) > 160 {
		logLines = logLines[len(logLines)-160:]
	}
}
func logText() string {
	logMu.Lock()
	defer logMu.Unlock()
	return strings.Join(logLines, "\n")
}

// safe keeps a panic in one goroutine from taking the program down and writes it to a file.
func safe(f func()) {
	defer func() {
		if r := recover(); r != nil {
			crash(r)
		}
	}()
	f()
}
func crash(r any) {
	logf("crash: %v", r)
	b := fmt.Sprintf("Nitdeck %s\n%s\n%v\n\n%s\n\n%s\n", version, time.Now().Format(time.RFC3339), r, debug.Stack(), logText())
	writeFile("crash.txt", []byte(b))
}

// saveLocked is called with a.mu held.
func (a *app) saveLocked() {
	b, err := json.MarshalIndent(a.cfg, "", " ")
	if err == nil {
		err = writeFile("settings.json", b)
	}
	if err != nil {
		logf("settings not saved: %v", err)
	}
}

// selLocked returns the chosen monitor. Without a choice: a G6 first, then any Samsung, then the primary screen.
func (a *app) selLocked() (monitor, bool) {
	for _, m := range a.mons {
		if m.ID == a.cfg.Monitor {
			return m, true
		}
	}
	for _, want := range []func(monitor) bool{
		func(m monitor) bool { return m.Model != "" },
		func(m monitor) bool { return m.Samsung },
		func(m monitor) bool { return m.Primary },
		func(m monitor) bool { return true },
	} {
		for _, m := range a.mons {
			if want(m) {
				return m, true
			}
		}
	}
	return monitor{}, false
}

// currentLocked returns the settings in use right now as a mode.
func (a *app) currentLocked(name string) mode {
	pc := func(k string) int {
		if v, ok := a.vals[k]; ok && v.Max > 0 && !v.Off {
			return int((v.V*100 + v.Max/2) / v.Max)
		}
		return -1
	}
	raw := func(k string) int {
		if v, ok := a.vals[k]; ok && !v.Off && v.Proof == "ok" {
			return int(v.V)
		}
		return -1
	}
	return mode{name, pc("bri"), pc("con"), pc("sharp"), a.cfg.Curve, raw("pic"), raw("be")}
}

// applyMode applies a mode. The picture mode goes first because it can change the other settings.
func (a *app) applyMode(m mode) error {
	var first error
	keep := func(err error) {
		if err != nil && first == nil {
			first = err
		}
	}
	a.mu.Lock()
	vals := maps.Clone(a.vals)
	a.mu.Unlock()
	same := func(k string, v uint32) bool { return vals[k].V == v }
	if v, ok := vals["pic"]; ok && m.Pic >= 0 && v.Proof == "ok" && !same("pic", uint32(m.Pic)) {
		keep(a.set("pic", uint32(m.Pic)))
		a.mu.Lock()
		vals = maps.Clone(a.vals)
		a.mu.Unlock()
	}
	for _, x := range []struct {
		k  string
		pc int
	}{{"bri", m.Bri}, {"con", m.Con}, {"sharp", m.Sharp}} {
		if v, ok := vals[x.k]; ok && x.pc >= 0 && !same(x.k, uint32((x.pc*int(v.Max)+50)/100)) {
			keep(a.pct(x.k, x.pc))
		}
	}
	if v, ok := vals["be"]; ok && m.BE >= 0 && v.Proof == "ok" && !same("be", uint32(m.BE)) {
		keep(a.set("be", uint32(m.BE)))
	}
	keep(a.setCurve(m.Curve))
	return first
}

// setCurve stores the color curve and writes it to the graphics card.
func (a *app) setCurve(c curve) error {
	c = c.fix()
	a.mu.Lock()
	a.cfg.Curve = c
	c = a.cfg.seen()
	m, ok := a.selLocked()
	a.mu.Unlock()
	if !ok {
		return nil
	}
	err := writeCurve(m.Dev, c)
	a.refreshSat()
	return err
}

func (a *app) pickMode(i int, byHand bool) error {
	a.mu.Lock()
	if i < 0 || i >= len(a.cfg.Modes) {
		a.mu.Unlock()
		return errors.New("No such mode")
	}
	m := a.cfg.Modes[i]
	a.mu.Unlock()
	err := a.applyMode(m)
	a.mu.Lock()
	a.cfg.Active = i
	a.saveLocked()
	a.mu.Unlock()
	logf("mode: %s (by hand %v) %v", m.Name, byHand, err)
	return err
}
func (a *app) saveMode(i int) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if i < 0 || i >= len(a.cfg.Modes) {
		return errors.New("No such mode")
	}
	a.cfg.Modes[i] = a.currentLocked(a.cfg.Modes[i].Name).fix(a.cfg.Modes[i])
	a.cfg.Active = i
	a.saveLocked()
	return nil
}

// wantedLocked tells which rule applies right now. A game rule beats the night rule.
func (a *app) wantedLocked(exe string, now time.Time) (string, int) {
	for _, r := range a.cfg.Rules {
		if exe != "" && r.Exe == exe {
			return "r:" + r.Exe, r.Mode
		}
	}
	n := a.cfg.Night
	if n.On && inNight(n.From, n.To, now.Hour()*60+now.Minute()) {
		return "night", n.Mode
	}
	return "", -1
}

// switchAuto applies the mode when the rule changes and puts the old settings back when it ends.
func (a *app) switchAuto(key string, idx int) {
	a.mu.Lock()
	old := a.cfg.AutoKey // "r:game.exe", "night" or empty
	if old == key || !a.scanned {
		a.mu.Unlock()
		return
	}
	if old == "" {
		s := a.currentLocked("")
		a.cfg.AutoSave = &s
	}
	a.cfg.AutoKey = key
	back := a.cfg.AutoSave
	if key == "" {
		a.cfg.AutoSave = nil
	}
	a.saveLocked()
	a.mu.Unlock()
	logf("auto: %q -> %q", old, key)
	if key != "" {
		a.pickMode(idx, false)
		a.mu.Lock()
		name := a.cfg.Modes[clamp(idx, 0, len(a.cfg.Modes)-1)].Name
		a.mu.Unlock()
		hud(name, "", -1)
	} else if back != nil {
		a.applyMode(*back)
		a.mu.Lock()
		a.cfg.Active = -1
		a.saveLocked()
		a.mu.Unlock()
	}
}

func (a *app) nudge(d int) {
	a.mu.Lock()
	v, ok := a.vals["bri"]
	a.mu.Unlock()
	if !ok {
		return
	}
	step := max(1, int(v.Max)/20)
	want := clamp(int(v.V)+d*step, 0, int(v.Max))
	if err := a.set("bri", uint32(want)); err != nil {
		hud("The monitor refused it", "", -1)
		return
	}
	a.mu.Lock()
	a.cfg.Active = -1
	a.mu.Unlock()
	hud("Brightness", fmt.Sprint(want), float64(want)/float64(v.Max))
}
func (a *app) nextMode() {
	a.mu.Lock()
	i := (a.cfg.Active + 1) % len(a.cfg.Modes)
	name := a.cfg.Modes[i].Name
	a.mu.Unlock()
	hud(name, "", -1)
	a.pickMode(i, true)
}

// aimSet turns the monitor's own crosshair on or off.
func (a *app) aimSet(on bool) error {
	a.mu.Lock()
	v := uint32(0)
	if on {
		v = uint32(a.cfg.Aim.Style)
	}
	cur, ok := a.vals["aim"]
	a.mu.Unlock()
	if ok && cur.V == v {
		return nil
	}
	return a.set("aim", v)
}

// without returns a copy of l that doesn't contain exe. The loop may still be reading the old slice.
func without(l []string, exe string) []string {
	return slices.DeleteFunc(slices.Clone(l), func(e string) bool { return e == exe })
}

// mapFile is the name of the panel map of a monitor, an FNV-1a hash of its id.
func mapFile(id string) string {
	h := fnv.New32a()
	h.Write([]byte(id))
	return fmt.Sprintf("heat-%08x.json", h.Sum32())
}

func exePath() string {
	e, err := os.Executable()
	if err != nil {
		return ""
	}
	if s, err := filepath.EvalSymlinks(e); err == nil {
		e = s
	}
	return e
}
