package main

// App window, tray icon, hotkeys.

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"time"
	"unsafe"
)

var (
	foundUI uintptr
	opening atomic.Bool
	uiPage  atomic.Pointer[string]
)
var findCB = callback2(func(h, l uintptr) uintptr {
	if !strings.HasPrefix(className(h), "Chrome_WidgetWin") || uint32(call(user32, "IsWindowVisible", h)) == 0 {
		return 1
	}
	var b [256]uint16
	call(user32, "GetWindowTextW", h, p(&b), 256)
	if strings.HasPrefix(narrow(b[:]), uiTitle) {
		foundUI = h
		return 0
	}
	return 1
})

// openUI only runs on the window thread.
func openUI(toggle bool) {
	foundUI = 0
	call(user32, "EnumWindows", findCB, 0)
	if foundUI != 0 {
		if toggle && call(user32, "GetForegroundWindow") == foundUI {
			call(user32, "PostMessageW", foundUI, wmClose, 0, 0)
			return
		}
		if uint32(call(user32, "IsIconic", foundUI)) != 0 {
			call(user32, "ShowWindow", foundUI, 9)
		}
		call(user32, "SetForegroundWindow", foundUI)
		return
	}
	if !opening.CompareAndSwap(false, true) {
		return
	}
	go safe(func() {
		defer opening.Store(false)
		launchUI()
	})
}
func launchUI() {
	url := a.url + "/#" + a.token
	data := filepath.Join(os.Getenv("LOCALAPPDATA"), "Nitdeck", "ui")
	for _, e := range []string{"ProgramFiles(x86)", "ProgramFiles", "LOCALAPPDATA"} {
		for _, s := range []string{`Microsoft\Edge\Application\msedge.exe`, `Google\Chrome\Application\chrome.exe`, `BraveSoftware\Brave-Browser\Application\brave.exe`} {
			x := filepath.Join(os.Getenv(e), s)
			if _, err := os.Stat(x); err != nil {
				continue
			}
			err := exec.Command(x, "--app="+url, "--user-data-dir="+data, "--window-size=1300,860", "--no-first-run",
				"--no-default-browser-check", "--disable-sync", "--disable-extensions", "--disable-background-mode",
				"--hide-crash-restore-bubble", "--disable-features=Translate").Start()
			if err == nil {
				time.Sleep(3 * time.Second) // don't open a second window
				return
			}
			logf("UI didn't open: %v", err)
		}
	}
	exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}

func trayMenu() {
	h := call(user32, "CreatePopupMenu")
	add := func(id int, s string, on bool) {
		f := 0
		if on {
			f = 8
		}
		call(user32, "AppendMenuW", h, f, id, wp(s))
	}
	line := func() { call(user32, "AppendMenuW", h, 0x800, 0, 0) }
	a.mu.Lock()
	c := a.cfg
	ms := slices.Clone(a.cfg.Modes)
	a.mu.Unlock()
	add(1, tr(c.Lang, "Open the panel")+"\t"+c.Keys["panel"].Label, false)
	line()
	for i, x := range ms {
		add(10+i, tr(c.Lang, x.Name), i == c.Active)
	}
	line()
	add(2, tr(c.Lang, "Black screen")+"\t"+c.Keys["black"].Label, false)
	add(3, tr(c.Lang, "Turn off the screens"), false)
	line()
	add(9, tr(c.Lang, "Quit Nitdeck"), false)
	var pt point
	call(user32, "GetCursorPos", p(&pt))
	call(user32, "SetForegroundWindow", hMain)
	id := int(call(user32, "TrackPopupMenu", h, 0x0100|0x0002, pt.X, pt.Y, 0, hMain, 0))
	call(user32, "DestroyMenu", h)
	switch {
	case id == 1:
		openUI(false)
	case id == 2:
		if !guard.on.Load() {
			startBlack()
		}
	case id == 3:
		go safe(screensOff)
	case id == 9:
		call(user32, "DestroyWindow", hMain)
	case id >= 10 && id < 10+modeCount:
		go safe(func() { a.pickMode(id-10, true) })
	}
}

// bindKeys registers the hotkeys. The keyboard isn't watched, Windows only reports these keys.
func bindKeys() {
	a.mu.Lock()
	keys := a.cfg.Keys
	a.mu.Unlock()
	var bad []string
	for i, id := range keyOrder {
		k := keys[id]
		mods := k.Mods
		if id == "night" {
			mods |= 0x4000 // NOREPEAT: no flicker while the key is held
		}
		call(user32, "UnregisterHotKey", hMain, i+1)
		if uint32(call(user32, "RegisterHotKey", hMain, i+1, mods, k.VK)) == 0 {
			bad = append(bad, id)
			logf("hotkey taken: %s", k.Label)
		}
	}
	a.mu.Lock()
	a.badKeys = bad
	a.mu.Unlock()
}
func onKey(i int) {
	if i < 1 || i > len(keyOrder) {
		return
	}
	switch keyOrder[i-1] {
	case "panel":
		openUI(true)
	case "up":
		go safe(func() { a.nudge(1) })
	case "down":
		go safe(func() { a.nudge(-1) })
	case "cross":
		go safe(toggleCross)
	case "mode":
		go safe(a.nextMode)
	case "night":
		go safe(toggleNight)
	case "black":
		if !guard.on.Load() {
			startBlack()
		}
	}
}

var displayBusy atomic.Bool

func wndProc(h, msg, w, l uintptr) (ret uintptr) {
	if h != hMain || h == 0 {
		return call(user32, "DefWindowProcW", h, msg, w, l)
	}
	defer func() { // don't let a panic escape through the Windows callback
		if r := recover(); r != nil {
			crash(r)
			ret = 0
		}
	}()
	switch m := uint32(msg); m {
	case 0x0113: // WM_TIMER
		if w == 2 {
			hudStep()
		} else {
			tick()
		}
		return 0
	case wmRun:
		runJobs()
		return 0
	case 0x0312: // WM_HOTKEY
		onKey(int(w))
		return 0
	case wmTray:
		switch l & 0xFFFF {
		case 0x0202:
			openUI(false)
		case 0x0205:
			trayMenu()
		case 0x0405: // the balloon was clicked
			s := "care"
			uiPage.Store(&s)
			openUI(false)
		}
		return 0
	case wmOpen:
		openUI(false)
		return 0
	case 0x007E: // the display layout changed
		if displayBusy.CompareAndSwap(false, true) {
			dropLayers()
			go safe(func() {
				defer displayBusy.Store(false)
				pause(2500)
				a.scan(false)
				a.refreshCurve()
				a.refreshSat()
			})
		}
		return 0
	case 0x0011: // signing out
		shutdown()
		return 1
	case 0x0002: // WM_DESTROY
		dropLayers()
		foundUI = 0
		if call(user32, "EnumWindows", findCB, 0); foundUI != 0 {
			call(user32, "PostMessageW", foundUI, wmClose, 0, 0)
		}
		call(shell32, "Shell_NotifyIconW", 2, p(&nid))
		shutdown()
		call(user32, "PostQuitMessage", 0)
		return 0
	case wmTaskbar:
		if m != 0 {
			call(shell32, "Shell_NotifyIconW", 0, p(&nid))
			return 0
		}
	}
	return call(user32, "DefWindowProcW", h, msg, w, l)
}
func shutdown() {
	restoreCurves()
	restoreSat()
	magOff()
	a.mu.Lock()
	a.saveLocked()
	a.mu.Unlock()
	heatMu.Lock()
	if heatID != "" {
		heat.save(heatID)
	}
	heatMu.Unlock()
}

// platformInit returns false if the app is already open, that one is brought to the front.
func platformInit() bool {
	runtime.LockOSThread()
	if !has(user32, "SetProcessDpiAwarenessContext") || call(user32, "SetProcessDpiAwarenessContext", -4) == 0 {
		call(user32, "SetProcessDPIAware")
	}
	if h := call(user32, "FindWindowW", wp(clsMain), 0); h != 0 {
		var pid uint32
		call(user32, "GetWindowThreadProcessId", h, p(&pid))
		call(user32, "AllowSetForegroundWindow", pid)
		call(user32, "PostMessageW", h, wmOpen, 0, 0)
		return false
	}
	return true
}

// openWindows creates the hidden main window, the tray icon and the hotkeys.
func openWindows() bool {
	hInst = call(kernel32, "GetModuleHandleW", 0)
	name, lname := wide(clsMain), wide(clsLayer)
	wc := wndClass{Proc: callback4(wndProc), Inst: hInst, Background: call(gdi32, "GetStockObject", 4), Name: unsafe.Pointer(&name[0])}
	wc.Size = uint32(unsafe.Sizeof(wc))
	call(user32, "RegisterClassExW", p(&wc))
	lc := wc
	lc.Name = unsafe.Pointer(&lname[0])
	call(user32, "RegisterClassExW", p(&lc))

	wmTaskbar = uint32(call(user32, "RegisterWindowMessageW", wp("TaskbarCreated")))
	hMain = call(user32, "CreateWindowExW", 0, wp(clsMain), wp(uiTitle), 0, 0, 0, 0, 0, 0, 0, hInst, 0)
	if hMain == 0 {
		logf("main window didn't open")
		return false
	}
	nid = notifyIcon{Hwnd: hMain, ID: 1, Flags: 7, Callback: wmTray, Icon: trayIcon()}
	nid.Size = uint32(unsafe.Sizeof(nid))
	put(nid.Tip[:], uiTitle)
	call(shell32, "Shell_NotifyIconW", 0, p(&nid))
	bindKeys()
	lastUse, lastSave = time.Now(), time.Now()
	return true
}
func platformRun(quiet bool) {
	if !openWindows() {
		return
	}
	call(user32, "SetTimer", hMain, 1, 100, 0)
	go safe(func() {
		a.scan(false)
		a.refreshCurve()
		a.refreshSat()
	})
	go heatLoop()
	go batteryLoop()
	go cardLoop()
	go updateLoop()
	go func() { // a job stuck on exit must not leave the app open next to Rust
		for !leaving.Load() {
			time.Sleep(200 * time.Millisecond)
		}
		time.Sleep(4 * time.Second)
		os.Exit(0)
	}()
	if !quiet {
		openUI(false)
	}
	var m msgT
	for int32(call(user32, "GetMessageW", p(&m), 0, 0, 0)) > 0 {
		call(user32, "TranslateMessage", p(&m))
		call(user32, "DispatchMessageW", p(&m))
	}
}
func trayIcon() uintptr {
	n := call(user32, "GetSystemMetrics", 49)
	if n < 16 || n > 256 {
		n = 32
	}
	if h := call(user32, "LoadImageW", hInst, 1, 1, n, n, 0); h != 0 {
		return h
	}
	return call(user32, "CreateIconFromResourceEx", p(&iconPNG[0]), len(iconPNG), 1, 0x00030000, 32, 32, 0)
}
