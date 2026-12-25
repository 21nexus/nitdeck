package main

// The crosshair window.

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"slices"
	"sync"
	"sync/atomic"
	"time"
)

type crossKey struct {
	x, y int32
	rev  int
}

var (
	crossShown crossKey
	crossTest  atomic.Int64 // when the preview ends (unix ms)
	crossPic   struct {
		sync.Mutex
		px   []byte
		w, h int32
		rev  int
	}
)

// setCrossPNG prepares the crosshair image drawn by the UI or uploaded by the user.
func setCrossPNG(b []byte, alpha int) error {
	cfg, err := png.DecodeConfig(bytes.NewReader(b))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 512 || cfg.Height > 512 {
		return errors.New("The crosshair must be a PNG of at most 512x512")
	}
	im, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return errors.New("Couldn't read the crosshair image")
	}
	px := toBGRA(im, alpha)
	crossPic.Lock()
	crossPic.px, crossPic.w, crossPic.h = px, int32(cfg.Width), int32(cfg.Height)
	crossPic.rev++
	crossPic.Unlock()
	return nil
}
func crossReady() bool {
	crossPic.Lock()
	defer crossPic.Unlock()
	return crossPic.px != nil
}
func toBGRA(im image.Image, alpha int) []byte {
	b := im.Bounds()
	out := make([]byte, b.Dx()*b.Dy()*4)
	i := 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, al := im.At(x, y).RGBA() // premultiplied
			k := uint32(alpha)
			out[i], out[i+1], out[i+2], out[i+3] = byte(bl*k/100>>8), byte(g*k/100>>8), byte(r*k/100>>8), byte(al*k/100>>8)
			i += 4
		}
	}
	return out
}

// showCross shows the crosshair only in games the user allowed, or during a preview.
func showCross(c *config, mon rect, v view) {
	l := &layers[lCross]
	test := time.Now().UnixMilli() < crossTest.Load()
	play := c.Cross.On && v.exe != "" && !v.desktop && !v.shell && slices.Contains(c.Cross.Apps, v.exe)
	if !test && !play {
		l.hide()
		crossShown = crossKey{}
		return
	}
	at := mon
	if play && !v.rc.empty() {
		at = v.rc
		if !v.full { // in a windowed game, the center of the play area
			var r rect
			var o point
			if uint32(call(user32, "GetClientRect", v.fg, p(&r))) != 0 && uint32(call(user32, "ClientToScreen", v.fg, p(&o))) != 0 && !r.empty() {
				at = rect{o.X, o.Y, o.X + r.R, o.Y + r.B}
			}
		}
	}
	crossPic.Lock()
	px, w, h, rev := crossPic.px, crossPic.w, crossPic.h, crossPic.rev
	crossPic.Unlock()
	if px == nil {
		return
	}
	k := crossKey{(at.L+at.R)/2 - w/2 + int32(c.Cross.X), (at.T+at.B)/2 - h/2 + int32(c.Cross.Y), rev}
	if l.shown && k == crossShown {
		if l.age++; l.age >= 10 {
			l.place(l.rc)
		}
		return
	}
	if l.picture(px, k.x, k.y, w, h, 255) {
		crossShown = k
	}
}

var notGame = map[string]bool{"": true, "explorer.exe": true, "nitdeck.exe": true, "msedge.exe": true, "chrome.exe": true, "firefox.exe": true, "brave.exe": true,
	"opera.exe": true, "discord.exe": true, "steam.exe": true, "steamwebhelper.exe": true, "epicgameslauncher.exe": true, "riotclientservices.exe": true,
	"riot client.exe": true, "leagueclientux.exe": true, "spotify.exe": true, "code.exe": true, "obs64.exe": true}

// toggleCross: one key for both. The monitor's crosshair in protected games, ours in allowed ones.
func toggleCross() {
	a.mu.Lock()
	_, haveAim := a.vals["aim"]
	aimOn := a.vals["aim"].V != 0
	exe := ""
	if l := live.Load(); l != nil {
		exe = l.exe
	}
	a.mu.Unlock()
	if guard.on.Load() {
		if !haveAim || a.aimSet(!aimOn) != nil {
			call(user32, "MessageBeep", 0x30) // nothing drawn, just a sound
		}
		return
	}
	if notGame[exe] { // not in a game, only a short preview
		testCross(4 * time.Second)
		return
	}
	a.mu.Lock()
	l := without(a.cfg.Cross.Apps, exe)
	on := !a.cfg.Cross.On || len(l) == len(a.cfg.Cross.Apps)
	if on {
		l = append(l, exe)
		a.cfg.Cross.On = true
	}
	a.cfg.Cross.Apps = l
	a.saveLocked()
	a.mu.Unlock()
	if on {
		hud("Crosshair on", "", -1)
	} else {
		hud("Crosshair off", "", -1)
	}
}
func testCross(d time.Duration) { crossTest.Store(time.Now().Add(d).UnixMilli()) }
