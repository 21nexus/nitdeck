package main

// The loop that decides, a few times a second, what to dim and when to remind.

import (
	"fmt"
	"strings"
	"sync/atomic"
	"time"
)

var (
	tickNo     int
	idleAlpha  int
	blackOn    bool
	blackSince uint32
	awayTicks  int
	heldNow    bool
	lastUse    time.Time
	useAcc     time.Duration
	lastSave   time.Time
	wasFull    bool
	live       atomic.Pointer[liveView]

	autoCand string
	autoIdx  int
	autoWait int
)

// liveView is what the small screen in the UI shows.
type liveView struct {
	Mon  rect `json:"mon"`
	Win  rect `json:"win"`
	Bar  rect `json:"bar"`
	Dark int  `json:"dark"`
	Full bool `json:"full"`
	exe  string
}

func startBlack() { blackSince, blackOn = ticks(), true }
func blackout() {
	runUI(func() {
		if !guard.on.Load() {
			startBlack()
		}
	})
}

func tick() {
	tickNo++
	if tickNo%10 == 1 && rustOpen(refreshProcs(900*time.Millisecond)) {
		leaveForRust()
	}
	if leaving.Load() {
		return
	}
	a.mu.Lock()
	c := a.cfg
	m, ok := a.selLocked()
	many := len(a.mons) > 1
	a.mu.Unlock()
	if !ok {
		dropLayers()
		return
	}
	if guard.on.Load() && tickNo%5 != 0 { // in a protected game the app only looks twice a second
		return
	}
	mon := m.rc
	v := look(mon, &c)
	if v.guarded && !guard.on.Load() {
		checkGuard(refreshProcs(0), &c) // the moment the game comes to the front, without waiting for the next scan
	} else if tickNo%25 == 0 || tickNo == 1 {
		checkGuard(refreshProcs(2*time.Second), &c)
	}
	if tickNo%10 == 1 {
		heldNow = screenHeld()
	}
	lv := liveView{Mon: mon, Full: v.full, exe: v.exe}

	if guard.on.Load() {
		blackOn, idleAlpha, awayTicks = false, 0, 0
		live.Store(&lv)
		usage(&c, m, v, true)
		autoRules(&c, v)
		mixAuto(&c, v)
		return
	}
	careStep(mon, v.input)

	// Taskbar: lights up while the mouse is over it
	bar := taskbarRect(mon)
	thin := bar.w() < 8 || bar.h() < 8
	lv.Bar = bar
	if c.Taskbar && !v.full && !thin && !bar.has(v.cur.X, v.cur.Y) {
		layers[lTask].fill(bar, c.TaskbarLevel*255/100)
	} else {
		layers[lTask].hide()
	}

	// Focus mode: everything but the active window gets darker
	var fs [4]rect
	if v.onMon {
		lv.Win = v.rc.inter(mon)
	}
	if c.Focus && !v.full && !v.desktop && !v.shell && (v.onMon || !heldNow) {
		fs = focusRects(mon, v.rc)
	}
	for i := range fs {
		layers[lFocus+i].fill(fs[i], c.FocusLevel*255/100)
	}

	// Black screen, idle, dimming while the other screen is in use
	if blackOn && int32(v.input-(blackSince+1200)) > 0 {
		blackOn = false
	}
	if c.Away && many && !mon.has(v.cur.X, v.cur.Y) && !v.onMon && !v.desktop {
		awayTicks++
	} else {
		awayTicks = 0
	}
	target := 0
	if !v.full && !heldNow && (c.Idle && v.idle > uint32(c.IdleMinutes)*60000 || awayTicks >= c.AwaySeconds*10) {
		target = c.IdleLevel * 255 / 100
	}
	switch {
	case blackOn:
		idleAlpha = 255
	case target == 0:
		idleAlpha = 0
	default:
		idleAlpha = min(target, idleAlpha+12)
	}
	lv.Dark = idleAlpha * 100 / 255
	layers[lCurtain].fill(mon, idleAlpha)

	showStill(&c, mon, v)
	showCross(&c, mon, v)
	live.Store(&lv)

	if wasFull && !v.full {
		go safe(a.refreshCurve) // games can reset the gamma ramp
	}
	wasFull = v.full
	usage(&c, m, v, v.full || care.on)
	autoRules(&c, v)
	mixAuto(&c, v)
}

// autoRules checks the game and night rules once a second. Short switches don't touch the settings.
func autoRules(c *config, v view) {
	if tickNo%10 != 5 {
		return
	}
	gameRes()
	a.mu.Lock()
	cur := a.cfg.AutoKey
	key, idx := a.wantedLocked(v.exe, time.Now())
	a.mu.Unlock()
	if key == cur {
		autoWait = 0
		return
	}
	if key != autoCand {
		autoCand, autoIdx, autoWait = key, idx, 0
	}
	need := 1
	if strings.HasPrefix(cur, "r:") {
		need = 5 // left the game for a moment, wait
	}
	if autoWait++; autoWait >= need {
		autoWait = 0
		k, i := autoCand, autoIdx
		go safe(func() { a.switchAuto(k, i) })
	}
}

// usage adds up the time the screen is lit and reminds at the chosen interval (6 hours by default).
func usage(c *config, m monitor, v view, busy bool) {
	t := time.Now()
	d := t.Sub(lastUse)
	lastUse = t
	if d > 0 && d < 5*time.Second && idleAlpha < 200 && (v.idle < 5*60000 || busy || heldNow) {
		useAcc += d
	}
	if useAcc < time.Second {
		return
	}
	s := int64(useAcc / time.Second)
	useAcc -= time.Duration(s) * time.Second
	step := int64(c.CareHours) * 3600
	a.mu.Lock()
	if last := a.cfg.Lit[m.ID]; last > 0 && t.Unix()-last >= 30*60 { // the screen rested for more than half an hour
		a.cfg.Usage[m.ID], a.cfg.Snooze[m.ID] = 0, step
	}
	a.cfg.Lit[m.ID] = t.Unix()
	a.cfg.Usage[m.ID] += s
	use, next := a.cfg.Usage[m.ID], a.cfg.Snooze[m.ID]
	if next == 0 {
		next = step
		a.cfg.Snooze[m.ID] = next
	}
	due := c.Care && use >= next && !busy
	if due {
		a.cfg.Snooze[m.ID] = use + step
	}
	if due || t.Sub(lastSave) > time.Minute {
		a.saveLocked()
		lastSave = t
	}
	a.mu.Unlock()
	if due {
		logf("break reminder: %d s", use)
		balloon(fmt.Sprintf(tr(c.Lang, "Screen on for %d h"), use/3600), tr(c.Lang, "Give the panel a rest. Click here to turn the screen off or snooze."))
	}
	if tickNo%600 < 10 {
		left := max(0, next-use)
		put(nid.Tip[:], fmt.Sprintf(tr(c.Lang, "Nitdeck, break in %d h %d min"), left/3600, left%3600/60))
		n := nid
		n.Flags = 4
		call(shell32, "Shell_NotifyIconW", 1, p(&n))
	}
}
func balloon(title, text string) {
	n := nid
	n.Flags = 0x10
	put(n.Title[:], title)
	put(n.Info[:], text)
	n.InfoFlags = 1
	call(shell32, "Shell_NotifyIconW", 1, p(&n))
}
