package main

import (
	"embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"
)

//go:embed ui
var uiFS embed.FS

var quick = map[string]bool{"mix": true, "vol": true, "mute": true, "tone": true}

type req struct {
	K     string          `json:"k"`
	V     int             `json:"v"`
	I     int             `json:"i"`
	On    bool            `json:"on"`
	ID    string          `json:"id"`
	Exe   string          `json:"exe"`
	Name  string          `json:"name"`
	Op    string          `json:"op"`
	Mods  int             `json:"mods"`
	VK    int             `json:"vk"`
	Label string          `json:"label"`
	PNG   string          `json:"png"`
	Cfg   json.RawMessage `json:"cfg"`
	Modes []mode          `json:"modes"`
	Mix   json.RawMessage `json:"mix"`
	Side  string          `json:"side"`
}

func (a *app) state(w http.ResponseWriter, msg string) {
	auto, dark, bar := autostart(), darkTheme(), barHidden()
	devs, apo, way, card := audioDevices(), apoInstalled(), satWay(), cardDriver()
	games := []map[string]any{}
	a.mu.Lock()
	m, _ := a.selLocked()
	mons := a.mons
	if mons == nil {
		mons = []monitor{}
	}
	for _, g := range slices.Concat(knownGames, a.cfg.Extra) {
		_, on := a.cfg.guarded(g.Exe)
		games = append(games, map[string]any{"exe": g.Exe, "name": g.Name, "kind": g.Kind, "lock": g.Lock, "note": g.Note, "user": g.User, "on": on})
	}
	codes := []string{}
	for c := range parseCaps(a.cfg.Caps[m.ID]) {
		codes = append(codes, fmt.Sprintf("%02X", c))
	}
	page := ""
	if s := uiPage.Swap(nil); s != nil {
		page = *s
	}
	mix := &a.cfg.Mix
	b, err := json.Marshal(map[string]any{
		"version": version, "newVersion": newVer.Load(), "repo": repo != "", "cfg": a.cfg, "page": page, "first": !a.greeted, "error": msg,
		"monitors": mons, "selected": m.ID, "vals": a.vals, "scanning": a.scanning, "scanned": a.scanned,
		"codes": codes, "hzWait": a.hzWait, "satWay": way,
		"use": a.cfg.Usage[m.ID], "next": a.cfg.Snooze[m.ID], "auto": a.cfg.AutoKey, "badKeys": a.badKeys,
		"autostart": auto, "dark": dark, "barHidden": bar,
		"games": games, "guard": guardName(), "crossReady": crossReady(),
		"audio": devs, "driver": card, "apo": apo, "apotext": mix.apoText(devs),
		"attached": map[string]bool{"out": mix.Out.attached(devs, true), "in": mix.In.attached(devs, false)},
	})
	a.greeted = true
	a.mu.Unlock()
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(b)
}

func (a *app) liveJSON(w http.ResponseWriter) {
	lv := live.Load()
	if lv == nil {
		lv = &liveView{}
	}
	bat := batteries()
	a.mu.Lock()
	if !a.cfg.Battery {
		bat = []battery{}
	}
	m, _ := a.selLocked()
	bri := -1
	if v, ok := a.vals["bri"]; ok {
		bri = int(v.V)
	}
	out := map[string]any{
		"live": lv, "guard": guardName(), "use": a.cfg.Usage[m.ID], "next": a.cfg.Snooze[m.ID],
		"scanning": a.scanning, "bri": bri, "auto": a.cfg.AutoKey, "active": a.cfg.Active, "hzWait": a.hzWait,
		"aim": a.vals["aim"].V, "batteries": bat, "preset": a.cfg.Mix.Out.Preset, "cardGen": cardGen.Load(), "night": a.cfg.NightOn,
	}
	a.mu.Unlock()
	sendJSON(w, out)
}

func sendJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func (a *app) do(op string, q *req) error {
	switch op {
	case "mix": // headphone and microphone profiles
		var m mixer
		if json.Unmarshal(q.Mix, &m) != nil {
			return errors.New("Invalid mixer setting")
		}
		a.mu.Lock()
		m = m.fix()
		m.Out.remember()
		m.In.remember()
		a.cfg.Mix = m
		a.mu.Unlock()
		return a.mixDone()
	case "mixon":
		a.mu.Lock()
		if q.Side == "swap" {
			a.cfg.Mix.Swap = q.On
			runUI(func() { mixWas.now = 0 }) // if a game is open right now, switch at once
		} else {
			a.side(q.Side).On = q.On
			a.cfg.Mix.On = a.cfg.Mix.On || q.On
		}
		a.mu.Unlock()
		return a.mixDone()
	case "mixpreset":
		a.mu.Lock()
		s := a.side(q.Side)
		if q.Op == "reset" {
			delete(s.Own, s.ownKey(s.Preset))
			s.load(s.Preset)
		} else {
			s.load(q.Name)
			if slices.Contains(stepPresets, q.Name) && q.Side != "in" { // the step profile picked last is the one used in games
				a.cfg.Mix.Game = q.Name
			}
		}
		a.mu.Unlock()
		return a.mixDone()
	case "phone": // choosing a headphone, an empty name removes the correction
		if q.Name != "" && len(phoneBands(q.Name)) == 0 {
			return errors.New("These headphones aren't in the list")
		}
		a.mu.Lock()
		s := &a.cfg.Mix.Out
		s.Phone = q.Name
		s.load(s.Preset)
		a.mu.Unlock()
		return a.mixDone()
	case "mixdev":
		a.mu.Lock()
		s := a.side(q.Side)
		s.Dev, s.Name = "", ""
		for _, d := range audioDevices() {
			if d.ID == q.ID {
				s.Dev, s.Name = d.ID, d.Full
			}
		}
		a.mu.Unlock()
		audioDo(func() { audio.at = time.Time{} })
		return a.mixDone()
	case "vol":
		return writeStrip(q.ID, clamp(q.V, 0, 100), false)
	case "mute":
		return writeStrip(q.ID, -1, q.On)
	case "tone": // color care
		if guard.on.Load() {
			return errors.New("Color refresh doesn't start while a protected game is running")
		}
		a.mu.Lock()
		c := a.cfg.Tone
		c.Colors = slices.Clone(c.Colors)
		if q.Cfg != nil && json.Unmarshal(q.Cfg, &c) != nil {
			a.mu.Unlock()
			return errors.New("Invalid setting")
		}
		a.cfg.Tone = c.fix()
		c = a.cfg.Tone
		a.saveLocked()
		a.mu.Unlock()
		if q.On {
			startCare(c)
		}
	case "battery":
		readBatteries()
	case "crackle":
		return setUsbSuspend(q.On)
	case "open":
		return openKnown(q.Op)
	case "set":
		err := a.set(q.K, uint32(clamp(q.V, 0, 0xFFFF)))
		a.mu.Lock()
		a.cfg.Active = -1
		a.mu.Unlock()
		return err
	case "cfg":
		return a.patch(q.Cfg)
	case "curve":
		var c curve
		if err := json.Unmarshal(q.Cfg, &c); err != nil {
			return errors.New("Invalid value")
		}
		a.mu.Lock()
		a.cfg.Active = -1
		a.mu.Unlock()
		return a.setCurve(c)
	case "look": // save or delete a look
		a.mu.Lock()
		defer a.mu.Unlock()
		name := cleanName(q.Name, 18)
		if name == "" {
			return errors.New("Type a name first")
		}
		l := slices.DeleteFunc(slices.Clone(a.cfg.Looks), func(x lookT) bool { return x.Name == name })
		if q.Op != "del" {
			l = append(l, lookT{name, a.cfg.Curve})
		}
		a.cfg.Looks = l
		a.cfg.fix()
		a.saveLocked()
	case "mode":
		return a.pickMode(q.I, true)
	case "savemode":
		return a.saveMode(q.I)
	case "modes": // modes from a friend's code
		if len(q.Modes) != modeCount {
			return errors.New("The code is incomplete or damaged")
		}
		a.mu.Lock()
		for i := range q.Modes {
			a.cfg.Modes[i] = q.Modes[i].fix(a.cfg.Modes[i])
		}
		a.cfg.Active = -1
		a.saveLocked()
		a.mu.Unlock()
	case "rename":
		a.mu.Lock()
		defer a.mu.Unlock()
		if q.I < 0 || q.I >= len(a.cfg.Modes) || cleanName(q.Name, 14) == "" {
			return errors.New("Type a name first")
		}
		a.cfg.Modes[q.I].Name = cleanName(q.Name, 14)
		a.saveLocked()
	case "monitor":
		restoreCurves()
		restoreSat()
		runUI(magOff)
		a.mu.Lock()
		a.cfg.Monitor, a.cfg.Active = q.ID, -1
		a.saveLocked()
		a.mu.Unlock()
		a.scan(false)
		a.refreshCurve()
		a.refreshSat()
	case "scan":
		a.scan(true)
	case "wide":
		return a.wideSet(q.On)
	case "factory":
		return a.factory(byte(q.V))
	case "aim":
		if q.Op == "move" {
			return a.aimMove(q.V)
		}
		return a.aimSet(q.On)
	case "cross":
		b, err := base64.StdEncoding.DecodeString(q.PNG)
		if err != nil || len(b) > 1<<20 {
			return errors.New("Couldn't read the crosshair image")
		}
		a.mu.Lock()
		al := a.cfg.Cross.Alpha
		if q.Name != "" && crossCode.MatchString(q.Name) {
			a.cfg.Cross.Code = q.Name
		}
		a.saveLocked()
		a.mu.Unlock()
		if err := setCrossPNG(b, al); err != nil {
			return err
		}
		return writeFile("crosshair.png", b)
	case "crosstest":
		if guard.on.Load() {
			return errors.New("No crosshair is drawn while a protected game is running")
		}
		testCross(6 * time.Second)
	case "night":
		return a.setNight(q.On)
	case "app": // allow the crosshair in a game
		exe := cleanExe(q.Exe)
		a.mu.Lock()
		defer a.mu.Unlock()
		if exe == "" {
			return errors.New("The name has to end with .exe")
		}
		if g, on := a.cfg.guarded(exe); on && q.On {
			return fmt.Errorf("%s is on the protected list. Turn its protection off first.", g.Name)
		}
		l := without(a.cfg.Cross.Apps, exe)
		if q.On {
			l = append(l, exe)
		}
		a.cfg.Cross.Apps = l
		a.saveLocked()
	case "guard": // turn the protection of a listed game on or off, add or remove a game
		exe := cleanExe(q.Exe)
		a.mu.Lock()
		defer a.mu.Unlock()
		if exe == "" {
			return errors.New("The name has to end with .exe")
		}
		switch q.Op {
		case "add":
			if _, known := knownByExe[exe]; !known {
				a.cfg.Extra = append(a.cfg.Extra, game{Exe: exe, Name: q.Name})
			}
			a.cfg.setUnguard(exe, false)
			a.cfg.Cross.Apps = without(a.cfg.Cross.Apps, exe)
		case "remove":
			a.cfg.Extra = slices.DeleteFunc(slices.Clone(a.cfg.Extra), func(g game) bool { return g.Exe == exe })
			a.cfg.setUnguard(exe, false)
		default:
			if g := knownByExe[exe]; g.Lock && !q.On {
				return errors.New("Protection can't be turned off for Riot games")
			}
			a.cfg.setUnguard(exe, !q.On)
			if q.On {
				a.cfg.Cross.Apps = without(a.cfg.Cross.Apps, exe)
			}
		}
		a.cfg.fix()
		a.saveLocked()
	case "care":
		a.mu.Lock()
		m, _ := a.selLocked()
		step := int64(a.cfg.CareHours) * 3600
		switch q.Op {
		case "done":
			a.cfg.Usage[m.ID], a.cfg.Snooze[m.ID] = 0, step
		case "snooze":
			a.cfg.Snooze[m.ID] = a.cfg.Usage[m.ID] + 3600
		}
		a.saveLocked()
		a.mu.Unlock()
		switch q.Op {
		case "black":
			if guard.on.Load() {
				return errors.New("The black screen isn't available while a protected game is running")
			}
			blackout()
		case "off":
			go safe(screensOff)
		}
	case "heatreset":
		heatMu.Lock()
		heat = newHeat()
		heat.save(heatID)
		pushStill()
		heatMu.Unlock()
	case "autostart":
		setAutostart(q.On)
	case "dark":
		setDarkTheme(q.On)
	case "bar":
		setBarHidden(q.On)
	case "key":
		if q.VK < 1 || q.VK > 254 || q.Mods&^15 != 0 || q.Mods&(modCtrl|modAlt|modWin) == 0 && !fKey(q.VK) {
			return errors.New("Press a key with Ctrl, Alt or Win, or an F key on its own")
		}
		a.mu.Lock()
		if _, ok := a.cfg.Keys[q.K]; !ok {
			a.mu.Unlock()
			return errors.New("No such shortcut")
		}
		for id, k := range a.cfg.Keys {
			if id != q.K && k.Mods == q.Mods && k.VK == q.VK {
				a.mu.Unlock()
				return errors.New("Nitdeck already uses this shortcut for something else")
			}
		}
		keys := maps.Clone(a.cfg.Keys)
		keys[q.K] = hotkey{q.Mods, q.VK, cleanName(q.Label, 40)}
		a.cfg.Keys = keys
		a.saveLocked()
		a.mu.Unlock()
		done := make(chan struct{})
		runUI(func() { defer close(done); bindKeys() })
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		if slices.Contains(a.badKeys, q.K) {
			return errors.New("Another program uses this shortcut")
		}
	case "hz":
		if q.On {
			return a.keepHz()
		}
		return a.setHz(q.V)
	case "quit":
		runUI(func() { call(user32, "DestroyWindow", hMain) })
	default:
		return errors.New("Unknown request")
	}
	return nil
}

// patch applies a partial change coming from the UI. Only the fields listed here can change.
func (a *app) patch(raw json.RawMessage) error {
	allowed := []string{"taskbar", "taskbarLevel", "focus", "focusLevel", "idle", "idleMinutes", "idleLevel", "away", "awaySeconds",
		"still", "stillMinutes", "stillLevel", "care", "careHours", "map", "samsung", "hud", "fx", "accent", "welcomed", "lang",
		"guided", "update", "night", "nightPow", "rules", "battery"}
	in := map[string]json.RawMessage{}
	if json.Unmarshal(raw, &in) != nil {
		return errors.New("Invalid setting")
	}
	a.mu.Lock()
	x, am := a.cfg.Cross, a.cfg.Aim
	if v, ok := in["cross"]; ok {
		code, apps := x.Code, x.Apps
		if json.Unmarshal(v, &x) != nil {
			a.mu.Unlock()
			return errors.New("Invalid setting")
		}
		x.Code, x.Apps = code, apps // these have their own requests
	}
	if v, ok := in["aim"]; ok && json.Unmarshal(v, &am) != nil {
		a.mu.Unlock()
		return errors.New("Invalid setting")
	}
	maps.DeleteFunc(in, func(k string, _ json.RawMessage) bool { return !slices.Contains(allowed, k) })
	b, _ := json.Marshal(in)
	c := a.cfg
	c.Rules = slices.Clone(a.cfg.Rules)
	if json.Unmarshal(b, &c) != nil {
		a.mu.Unlock()
		return errors.New("Invalid setting")
	}
	c.Cross, c.Aim = x, am
	c.fix()
	old := a.cfg
	m, _ := a.selLocked()
	if c.CareHours != old.CareHours {
		step := int64(c.CareHours) * 3600
		c.Snooze[m.ID] = (c.Usage[m.ID]/step + 1) * step
	}
	a.cfg = c
	a.saveLocked()
	rescan := old.vendorOn(m) != c.vendorOn(m)
	aimNow := c.Aim.Style != old.Aim.Style && a.vals["aim"].V != 0
	a.mu.Unlock()
	if c.Cross.Alpha != old.Cross.Alpha {
		if b := readFile("crosshair.png"); b != nil {
			setCrossPNG(b, c.Cross.Alpha)
		}
	}
	if c.NightOn && c.NightPow != old.NightPow {
		a.setNight(true)
	}
	if rescan {
		a.scan(false)
	}
	if aimNow {
		return a.aimSet(true)
	}
	return nil
}

func (a *app) handler() http.Handler {
	mux := http.NewServeMux()
	root, _ := fs.Sub(uiFS, "ui")
	files := http.FileServer(http.FS(root))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; frame-ancestors 'none'")
		files.ServeHTTP(w, r)
	})
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-N") != a.token {
			http.Error(w, "forbidden", 403)
			return
		}
		defer func() {
			if e := recover(); e != nil {
				crash(e)
				http.Error(w, "internal error", 500)
			}
		}()
		op := strings.TrimPrefix(r.URL.Path, "/api/")
		if r.Method == "GET" {
			switch op {
			case "state":
				a.state(w, "")
			case "live":
				a.liveJSON(w)
			case "heat":
				heatMu.Lock()
				v := heat.view()
				heatMu.Unlock()
				sendJSON(w, v)
			case "strips": // mixer strips and meters
				sendJSON(w, a.readMixer())
			case "phones":
				sendJSON(w, findPhones(r.URL.Query().Get("q")))
			case "apps":
				sendJSON(w, openApps())
			case "crosspng":
				sendJSON(w, map[string][]byte{"png": readFile("crosshair.png")})
			case "log":
				w.Header().Set("Content-Type", "text/plain; charset=utf-8")
				fmt.Fprint(w, logText())
			default:
				http.NotFound(w, r)
			}
			return
		}
		if r.Method != "POST" {
			http.Error(w, "POST", 405)
			return
		}
		var q req
		msg := ""
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&q); err != nil {
			msg = "Invalid request"
		} else if err := a.do(op, &q); err != nil {
			msg = err.Error()
			logf("%s: %s", op, msg)
		}
		if quick[op] { // sliders being dragged: don't send the whole page back
			sendJSON(w, map[string]string{"error": msg})
			return
		}
		a.state(w, msg)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if "http://"+r.Host != a.url { // don't let another site point its domain here
			http.Error(w, "host", 403)
			return
		}
		mux.ServeHTTP(w, r)
	})
}
