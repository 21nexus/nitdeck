package main

// Windows display settings: theme, taskbar, resolution, refresh rate.

import (
	"errors"
	"fmt"
	"slices"
	"time"
	"unsafe"
)

const (
	runKey   = `Software\Microsoft\Windows\CurrentVersion\Run`
	themeKey = `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`
)

// packaged: installed from the Microsoft Store. Windows keeps the registry writes of such an app to itself, so
// autostart and the theme can only be changed in Windows Settings, and new versions come from the Store.
func packaged() bool {
	n := uint32(0)
	return call(kernel32, "GetCurrentPackageFullName", p(&n), 0) == 122 // "buffer too small" means there is a name
}
func autostart() bool {
	return call(advapi32, "RegGetValueW", hkcu, wp(runKey), wp("Nitdeck"), 2, 0, 0, 0) == 0
}
func setAutostart(on bool) {
	if !on {
		call(advapi32, "RegDeleteKeyValueW", hkcu, wp(runKey), wp("Nitdeck"))
		return
	}
	if e := exePath(); e != "" {
		v := wide(`"` + e + `" --quiet`)
		call(advapi32, "RegSetKeyValueW", hkcu, wp(runKey), wp("Nitdeck"), 1, p(&v[0]), len(v)*2)
	}
}
func darkTheme() bool {
	v, n := uint32(1), uint32(4)
	return call(advapi32, "RegGetValueW", hkcu, wp(themeKey), wp("SystemUsesLightTheme"), 0x10, 0, p(&v), p(&n)) == 0 && v == 0
}
func setDarkTheme(on bool) {
	v := uint32(1)
	if on {
		v = 0
	}
	for _, k := range []string{"AppsUseLightTheme", "SystemUsesLightTheme"} {
		call(advapi32, "RegSetKeyValueW", hkcu, wp(themeKey), wp(k), 4, p(&v), 4)
	}
	call(user32, "SendMessageTimeoutW", 0xFFFF, 0x1A, 0, wp("ImmersiveColorSet"), 2, 300, 0)
}
func barHidden() bool {
	b := appBar{}
	b.Size = uint32(unsafe.Sizeof(b))
	return call(shell32, "SHAppBarMessage", 4, p(&b))&1 != 0
}
func setBarHidden(on bool) {
	b := appBar{Hwnd: call(user32, "FindWindowW", wp("Shell_TrayWnd"), 0)}
	b.Size = uint32(unsafe.Sizeof(b))
	b.LP = 2
	if on {
		b.LP = 1
	}
	call(shell32, "SHAppBarMessage", 10, p(&b))
}

var resNow, resDev string // game resolution in use and its screen, window thread only

// gameRes applies the resolution of the active game rule and goes back when the game ends. The mode is temporary
// (CDS_FULLSCREEN): it isn't stored, so Windows goes back by itself even if the app is closed.
func gameRes() {
	a.mu.Lock()
	want := ""
	for _, r := range a.cfg.Rules {
		if a.cfg.AutoKey == "r:"+r.Exe {
			want = r.Res
		}
	}
	m, ok := a.selLocked()
	a.mu.Unlock()
	if want == resNow || !ok && want != "" {
		return
	}
	if resNow = want; want == "" {
		call(user32, "ChangeDisplaySettingsExW", wp(resDev), 0, 0, 0, 0)
		return
	}
	resDev = m.Dev
	d := newDevMode()
	fmt.Sscanf(want, "%dx%d@%d", &d.W, &d.H, &d.Hz)
	d.Fields = 0x80000 | 0x100000 | 0x400000
	for _, flags := range []int{2, 4} { // CDS_TEST first
		if r := int32(call(user32, "ChangeDisplaySettingsExW", wp(m.Dev), p(d), 0, flags, 0)); r != 0 {
			logf("game resolution %s not applied (%d)", want, r)
			return
		}
	}
}

// setHz first applies the refresh rate for 12 seconds. Without a confirmation the old one comes back.
func (a *app) setHz(hz int) error {
	a.mu.Lock()
	m, ok := a.selLocked()
	a.mu.Unlock()
	if !ok || !slices.Contains(m.Rates, hz) {
		return errors.New("The monitor doesn't support this refresh rate")
	}
	d := newDevMode()
	d.W, d.H, d.Hz, d.Fields = uint32(m.W), uint32(m.H), uint32(hz), 0x80000|0x100000|0x400000
	for _, flags := range []int{2, 0} { // CDS_TEST first
		if r := int32(call(user32, "ChangeDisplaySettingsExW", wp(m.Dev), p(d), 0, flags, 0)); r != 0 {
			return errors.New("Windows couldn't switch to this rate")
		}
	}
	a.mu.Lock()
	a.hzWait = hz
	a.mu.Unlock()
	time.AfterFunc(12*time.Second/time.Duration(speed), func() {
		safe(func() {
			a.mu.Lock()
			wait := a.hzWait == hz
			if wait {
				a.hzWait = 0
			}
			a.mu.Unlock()
			if wait {
				call(user32, "ChangeDisplaySettingsExW", wp(m.Dev), 0, 0, 0, 0)
				logf("refresh rate not confirmed, went back")
			}
		})
	})
	return nil
}
func (a *app) keepHz() error {
	a.mu.Lock()
	hz := a.hzWait
	a.hzWait = 0
	m, ok := a.selLocked()
	a.mu.Unlock()
	if !ok || hz == 0 {
		return errors.New("Time ran out, back to the old rate")
	}
	d := newDevMode()
	d.W, d.H, d.Hz, d.Fields = uint32(m.W), uint32(m.H), uint32(hz), 0x80000|0x100000|0x400000
	if int32(call(user32, "ChangeDisplaySettingsExW", wp(m.Dev), p(d), 0, 1, 0)) != 0 {
		return errors.New("Couldn't keep this rate")
	}
	return nil
}

// screensOff puts all screens to standby. Mouse or keyboard wakes them.
func screensOff() {
	pause(700) // don't let the release of the click wake the screen
	call(user32, "PostMessageW", hMain, 0x0112, 0xF170, 2)
}
