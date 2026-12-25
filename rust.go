package main

// The app doesn't run next to Rust. The game doesn't allow tools that help you see in the dark and the
// color settings here do exactly that, so the app closes completely when Rust starts. This can't be turned off.

import (
	"sync/atomic"
	"time"
)

var leaving atomic.Bool

// rustOpen: rust.exe is the launcher that loads the anti-cheat, it runs before the game.
func rustOpen(names map[uint32]string) bool {
	for _, n := range names {
		if n == "rust.exe" || n == "rustclient.exe" {
			return true
		}
	}
	return false
}

// leaveForRust is called on the window thread. Colors, tray icon and the UI window are
// undone in WM_DESTROY, then the process ends.
func leaveForRust() {
	if !leaving.CompareAndSwap(false, true) {
		return
	}
	logf("Rust is starting, closing")
	a.mu.Lock()
	swap := a.cfg.Mix.On && a.cfg.Mix.Swap && a.cfg.Mix.Out.Preset != a.cfg.Mix.Game
	if swap { // the equalizer is a separate program and keeps working while the app is closed
		a.cfg.Mix.Out.load(a.cfg.Mix.Game)
	}
	a.mu.Unlock()
	if swap {
		a.mixDone()
	}
	call(user32, "DestroyWindow", hMain)
}

// rustAtStart: don't open at all while Rust is running.
func rustAtStart(quiet bool) bool {
	if !rustOpen(readProcs()) {
		return false
	}
	if !quiet && has(user32, "MessageBoxTimeoutW") {
		call(user32, "MessageBoxTimeoutW", 0, wp(tr(loadConfig().Lang, "Nitdeck doesn't run while Rust is open. Open it again after the game.")), wp("Nitdeck"), 0x40, 0, int(8*time.Second/time.Millisecond))
	}
	return true
}
