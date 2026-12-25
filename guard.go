package main

// What runs and what is in front, and staying out of the way of protected games.

import (
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"
)

// Names come from the process list of Windows. No program gets opened.
var procs struct {
	sync.Mutex
	names map[uint32]string
	at    time.Time
	miss  uint32
}

func readProcs() map[uint32]string {
	out := map[uint32]string{}
	s := call(kernel32, "CreateToolhelp32Snapshot", 2, 0)
	if s == 0 || s == ^uintptr(0) {
		return out
	}
	e := procEntry{}
	e.Size = uint32(unsafe.Sizeof(e))
	for r := call(kernel32, "Process32FirstW", s, p(&e)); uint32(r) != 0; r = call(kernel32, "Process32NextW", s, p(&e)) {
		out[e.PID] = strings.ToLower(narrow(e.Exe[:]))
		e.Size = uint32(unsafe.Sizeof(e))
	}
	call(kernel32, "CloseHandle", s)
	return out
}
func refreshProcs(maxAge time.Duration) map[uint32]string {
	procs.Lock()
	defer procs.Unlock()
	if procs.names == nil || time.Since(procs.at) >= maxAge {
		procs.names, procs.at = readProcs(), time.Now()
	}
	return procs.names
}
func exeOf(pid uint32) string {
	if n, ok := refreshProcs(time.Hour)[pid]; ok {
		return n
	}
	procs.Lock()
	wait := time.Duration(0) // a program just started, look right away
	if procs.miss == pid {
		wait = 400 * time.Millisecond
	}
	procs.miss = pid
	procs.Unlock()
	n := refreshProcs(wait)[pid]
	if n != "" {
		procs.Lock()
		procs.miss = 0
		procs.Unlock()
	}
	return n
}

var guard struct {
	on   atomic.Bool
	mu   sync.Mutex
	game game
	miss int
	aim  bool // did we turn the crosshair on
}

func guardName() string {
	if !guard.on.Load() {
		return ""
	}
	guard.mu.Lock()
	defer guard.mu.Unlock()
	return guard.game.Name
}

// checkGuard looks for a protected game in the list. Runs on the window thread.
// As long as the game runs, even in the background, the app has no window on the screen.
func checkGuard(names map[uint32]string, c *config) {
	var hit game
	for _, n := range names {
		if g, ok := c.guarded(n); ok {
			hit = g
			break
		}
	}
	on := guard.on.Load()
	switch {
	case hit.Exe != "":
		guard.miss = 0
		guard.mu.Lock()
		guard.game = hit
		guard.mu.Unlock()
		if !on {
			guard.on.Store(true)
			dropLayers()
			logf("protection on: %s (%s)", hit.Name, hit.Exe)
			go safe(func() { autoAim(true); a.refreshSat() })
		}
	case on:
		if guard.miss++; guard.miss >= 2 {
			guard.on.Store(false)
			logf("protection off")
			go safe(func() { autoAim(false); a.refreshCurve(); a.refreshSat() })
		}
	}
}
func autoAim(on bool) {
	a.mu.Lock()
	auto := a.cfg.Aim.Auto
	_, have := a.vals["aim"]
	a.mu.Unlock()
	guard.mu.Lock()
	mine := guard.aim
	guard.mu.Unlock()
	if !have || on && !auto || !on && !mine {
		return
	}
	err := a.aimSet(on)
	guard.mu.Lock()
	guard.aim = on && err == nil
	guard.mu.Unlock()
}

type view struct {
	now, input, idle        uint32
	cur                     point
	fg                      uintptr
	exe                     string
	rc                      rect
	desktop, shell, full    bool
	guarded, onMon, onOther bool
}

var shellClasses = map[string]bool{"Shell_TrayWnd": true, "Shell_SecondaryTrayWnd": true, "Windows.UI.Core.CoreWindow": true,
	"XamlExplorerHostIslandWindow": true, "MultitaskingViewFrame": true, "NotifyIconOverflowWindow": true,
	"TopLevelWindowForOverflowXamlIsland": true, "ForegroundStaging": true, clsLayer: true, clsMain: true}

func className(h uintptr) string {
	var b [128]uint16
	call(user32, "GetClassNameW", h, p(&b), 128)
	return narrow(b[:])
}
func windowRect(h uintptr) rect {
	var r rect
	if has(dwmapi, "DwmGetWindowAttribute") && uint32(call(dwmapi, "DwmGetWindowAttribute", h, 9, p(&r), 16)) == 0 && !r.empty() {
		return r
	}
	r = rect{}
	call(user32, "GetWindowRect", h, p(&r))
	return r
}
func look(mon rect, c *config) view {
	v := view{now: ticks()}
	li := [2]uint32{8, 0}
	call(user32, "GetLastInputInfo", p(&li))
	v.input = li[1]
	if d := int32(v.now - v.input); d > 0 {
		v.idle = uint32(d)
	}
	v.fg = call(user32, "GetForegroundWindow")
	if v.fg != 0 {
		var pid uint32
		call(user32, "GetWindowThreadProcessId", v.fg, p(&pid))
		v.exe = exeOf(pid)
		if _, v.guarded = c.guarded(v.exe); v.guarded {
			return v // nothing else is asked of a protected game's window
		}
	}
	call(user32, "GetCursorPos", p(&v.cur))
	if v.fg == 0 {
		v.desktop = true
		return v
	}
	cls := className(v.fg)
	v.desktop, v.shell = cls == "Progman" || cls == "WorkerW", shellClasses[cls]
	if v.desktop || v.shell {
		return v
	}
	v.rc = windowRect(v.fg)
	v.onMon = !v.rc.inter(mon).empty()
	if v.rc.covers(mon) {
		// With the taskbar hidden, a maximized window covers the whole screen too. That is not full screen.
		style := uint32(call(user32, "GetWindowLongW", v.fg, int32(-16)))
		v.full = !(uint32(call(user32, "IsZoomed", v.fg)) != 0 && style&0x00C00000 == 0x00C00000)
	}
	return v
}
func taskbarRect(mon rect) rect {
	try := func(h uintptr) rect {
		var r rect
		if h == 0 || uint32(call(user32, "IsWindowVisible", h)) == 0 {
			return rect{}
		}
		call(user32, "GetWindowRect", h, p(&r))
		return r.inter(mon)
	}
	if r := try(call(user32, "FindWindowExW", 0, 0, wp("Shell_TrayWnd"), 0)); !r.empty() {
		return r
	}
	var prev uintptr
	for i := 0; i < 8; i++ {
		h := call(user32, "FindWindowExW", 0, prev, wp("Shell_SecondaryTrayWnd"), 0)
		if h == 0 {
			break
		}
		if r := try(h); !r.empty() {
			return r
		}
		prev = h
	}
	return rect{}
}

// screenHeld: does an app (usually a video) want the screen to stay on?
func screenHeld() bool {
	var es uint32
	return has(powrprof, "CallNtPowerInformation") && uint32(call(powrprof, "CallNtPowerInformation", 16, 0, 0, p(&es), 4)) == 0 && es&2 != 0
}

type appItem struct {
	Exe   string `json:"exe"`
	Title string `json:"title"`
}

var (
	appsMu  sync.Mutex
	appsPid map[uint32]string
)
var appsCB = callback2(func(h, l uintptr) uintptr {
	if uint32(call(user32, "IsWindowVisible", h)) == 0 || uint32(call(user32, "GetWindowLongW", h, int32(-20)))&0x80 != 0 {
		return 1
	}
	var cloak uint32
	if has(dwmapi, "DwmGetWindowAttribute") && uint32(call(dwmapi, "DwmGetWindowAttribute", h, 14, p(&cloak), 4)) == 0 && cloak != 0 {
		return 1
	}
	var b [200]uint16
	call(user32, "GetWindowTextW", h, p(&b), 200)
	t := narrow(b[:])
	var pid uint32
	call(user32, "GetWindowThreadProcessId", h, p(&pid))
	if t != "" && appsPid[pid] == "" {
		appsPid[pid] = t
	}
	return 1
})

func openApps() []appItem {
	appsMu.Lock()
	defer appsMu.Unlock()
	appsPid = map[uint32]string{}
	call(user32, "EnumWindows", appsCB, 0)
	names := refreshProcs(0)
	skip := map[string]bool{"": true, "explorer.exe": true, "textinputhost.exe": true, "applicationframehost.exe": true, "systemsettings.exe": true, "shellexperiencehost.exe": true, "searchhost.exe": true, "startmenuexperiencehost.exe": true, strings.ToLower(filepath.Base(exePath())): true}
	out := []appItem{}
	for pid, t := range appsPid {
		if e := names[pid]; !skip[e] && !strings.HasPrefix(t, uiTitle) {
			skip[e] = true
			out = append(out, appItem{e, t})
		}
	}
	return out
}
