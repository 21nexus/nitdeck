package main

// The night vision key. It only changes the gamma ramp of the graphics card, nothing is drawn on screen.

// seen is the curve written to the screen. Night vision sits on top of the user's settings and leaves them as they are.
func (c *config) seen() curve {
	x := c.Curve.fix()
	if n := c.NightPow; c.NightOn {
		x.Lift, x.Black, x.Gamma = max(x.Lift, n), max(x.Black, n/2), max(x.Gamma, 100+n/5)
	}
	return x
}
func (a *app) setNight(on bool) error {
	a.mu.Lock()
	a.cfg.NightOn = on
	c := a.cfg.seen()
	m, ok := a.selLocked()
	a.mu.Unlock()
	if !ok {
		return nil
	}
	return writeCurve(m.Dev, c)
}
func toggleNight() {
	a.mu.Lock()
	on := !a.cfg.NightOn
	a.mu.Unlock()
	if a.setNight(on) == nil {
		if on {
			hud("Night vision on", "", -1)
		} else {
			hud("Night vision off", "", -1)
		}
	}
}
