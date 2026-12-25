package main

// Mixer: EQ profiles for headphones and microphone. The EQ runs inside Equalizer APO,
// this file writes its configuration.

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

type eqBand struct {
	On   bool    `json:"on"`
	Kind string  `json:"kind"` // PK, LSC, HSC, HP, LP
	Fc   float64 `json:"fc"`
	Gain float64 `json:"gain"`
	Q    float64 `json:"q"`
}
type eqSide struct {
	On     bool                `json:"on"`
	Dev    string              `json:"dev"`     // id of the chosen device, empty means look for a Focusrite
	Name   string              `json:"devName"` // used to find the device again when its id changes (another USB port)
	Phone  string              `json:"phone"`   // name of the headphone in the list, empty means no correction
	Preset string              `json:"preset"`  // active profile
	Preamp float64             `json:"preamp"`
	Power  int                 `json:"power"` // 10..150, strength of the profile in percent
	Auto   bool                `json:"auto"`  // work out the preamp so nothing clips
	Bands  []eqBand            `json:"bands"`
	Own    map[string][]eqBand `json:"own"` // profiles changed by the user
}
type mixer struct {
	On   bool   `json:"on"`
	Out  eqSide `json:"out"`  // headphones
	In   eqSide `json:"in"`   // microphone
	Swap bool   `json:"swap"` // footstep profile in games, music profile outside
	Game string `json:"game"`
	Rest string `json:"rest"`
}

var stepPresets = []string{"footstep", "step_open", "step_max"}
var outPresets = append([]string{"music"}, stepPresets...)
var inPresets = []string{"mic_broadcast", "mic_natural", "mic_bright"}

// Footsteps: pulls back explosions and engine rumble, brings up 1-4 kHz where steps and rustling sit.
// The 8 kHz peak of the DT 990 is cut, otherwise the raised treble gets tiring.
func footstepBands() []eqBand {
	return []eqBand{
		{true, "LSC", 130, -8, 0.70},
		{true, "PK", 280, -3, 1.0},
		{true, "PK", 1300, 2.5, 1.0},
		{true, "PK", 3200, 5.5, 1.1},
		{true, "PK", 5900, -3, 4.0},
		{true, "PK", 8000, -4, 1.3},
	}
}

// Rust: keeps the body of a step in the open (150-220 Hz) and its rustle, cuts what is between them and the wind.
func stepOpenBands() []eqBand {
	return []eqBand{
		{true, "HP", 35, 0, 0},
		{true, "LSC", 85, -8, 0.70},
		{true, "PK", 180, 2.5, 1.3},
		{true, "PK", 450, -3, 1.0},
		{true, "PK", 1800, 3, 1.1},
		{true, "PK", 3300, 6, 1.1},
		{true, "PK", 5900, -4, 4.0},
		{true, "PK", 8200, -5, 1.4},
		{true, "HSC", 11000, -4, 0.70},
	}
}

// The hardest setting. Music and explosions are almost gone. Not meant for long listening.
func stepMaxBands() []eqBand {
	return []eqBand{
		{true, "HP", 80, 0, 0},
		{true, "LSC", 170, -12, 0.70},
		{true, "PK", 380, -5, 0.90},
		{true, "PK", 1500, 3, 1.0},
		{true, "PK", 3000, 8.5, 0.90},
		{true, "PK", 5900, -4, 4.0},
		{true, "PK", 8200, -5, 1.4},
		{true, "HSC", 10500, -7, 0.70},
	}
}
func micBands(name string) []eqBand {
	switch name {
	case "mic_broadcast":
		return []eqBand{{true, "HP", 80, 0, 0}, {true, "PK", 200, -3, 0.9}, {true, "PK", 450, -2, 1.2}, {true, "PK", 3000, 2, 1.5}, {true, "HSC", 8000, 1.5, 0.7}}
	case "mic_bright":
		return []eqBand{{true, "HP", 110, 0, 0}, {true, "PK", 250, -4, 1.0}, {true, "PK", 4000, 4, 1.3}, {true, "HSC", 9000, 3, 0.7}}
	default: // mic_natural
		return []eqBand{{true, "HP", 80, 0, 0}}
	}
}

// factory is the first version of a profile for this headphone. Music gets a little bass and clarity on top of the correction.
func factory(name, phone string) []eqBand {
	var step []eqBand
	switch name {
	case "music":
		return append(phoneBands(phone), eqBand{true, "LSC", 70, 2, 0.70}, eqBand{true, "PK", 2600, 1, 0.90})
	case "footstep":
		step = footstepBands()
	case "step_open":
		step = stepOpenBands()
	case "step_max":
		step = stepMaxBands()
	default:
		if strings.HasPrefix(name, "mic_") {
			return micBands(name)
		}
		return []eqBand{}
	}
	if phone == dt990 {
		return step
	}
	out := phoneBands(phone)
	for _, b := range step {
		if b.Kind != "PK" || b.Fc < 5000 || b.Fc > 9000 { // the 5-9 kHz cuts are for the treble peak of the DT 990
			out = append(out, b)
		}
	}
	return out
}

// ownKey: every headphone keeps its own manual changes to a profile.
func (s *eqSide) ownKey(name string) string {
	if strings.HasPrefix(name, "mic_") {
		return name
	}
	return name + "@" + s.Phone
}

// load opens a profile. If the user changed it, that version comes back.
func (s *eqSide) load(name string) {
	s.Preset, s.Auto = name, true
	s.Bands = factory(name, s.Phone)
	if own, ok := s.Own[s.ownKey(name)]; ok {
		s.Bands = slices.Clone(own)
	}
}

// remember stores the changes made in the active profile.
func (s *eqSide) remember() {
	own := maps.Clone(s.Own)
	if own == nil {
		own = map[string][]eqBand{}
	}
	k := s.ownKey(s.Preset)
	delete(own, k)
	if !slices.Equal(s.Bands, fixBands(factory(s.Preset, s.Phone))) {
		own[k] = slices.Clone(s.Bands)
	}
	s.Own = own
}

func fmtNum(x float64, dec int) string {
	s := strconv.FormatFloat(x, 'f', dec, 64)
	return strings.TrimSuffix(s, ".0") // 120.0 -> 120, but -6.7 stays
}

// pre is the preamp to use. In auto it is lowered by the real peak of the combined curve,
// so no frequency clips and the sound is not turned down more than needed.
func (s eqSide) pre() float64 {
	if !s.Auto {
		return s.Preamp
	}
	if top := eqPeak(s.eff()); top > .05 {
		return -math.Ceil(top*10+1) / 10
	}
	return 0
}

// eff returns the bands with the strength applied. High and low cuts have no strength.
func (s eqSide) eff() []eqBand {
	out := append([]eqBand{}, s.Bands...)
	if s.Power > 0 {
		for i := range out {
			out[i].Gain *= float64(s.Power) / 100
		}
	}
	return out
}
func writeSide(b *strings.Builder, s eqSide) {
	fmt.Fprintf(b, "Preamp: %s dB\n", fmtNum(s.pre(), 1))
	i := 1
	for _, bd := range s.eff() {
		if !bd.On {
			continue
		}
		switch bd.Kind {
		case "HP", "LP":
			fmt.Fprintf(b, "Filter %d: ON %s Fc %s Hz\n", i, bd.Kind, fmtNum(bd.Fc, 0))
		default:
			fmt.Fprintf(b, "Filter %d: ON %s Fc %s Hz Gain %s dB Q %s\n", i, bd.Kind, fmtNum(bd.Fc, 0), fmtNum(bd.Gain, 1), fmtNum(bd.Q, 2))
		}
		i++
	}
}

// match is the device pattern of Equalizer APO. It searches "device name, connection name, id";
// a semicolon means "or". The id is an exact match, the name is the fallback for another USB port.
func (d audioDev) match() string {
	id := strings.Trim(d.ID, "{}")
	if n := strings.TrimSpace(d.Conn + " " + d.Card); n != "" && !strings.ContainsAny(n, ";\r\n") {
		return id + "; " + n
	}
	return id
}

// apoText builds nitdeck.txt. The engine of Equalizer APO only reads config.txt,
// so this file is pulled in from there with Include.
func (m mixer) apoText(devs []audioDev) string {
	var b strings.Builder
	b.WriteString("# Written by Nitdeck. Don't edit, it gets overwritten.\n")
	if !m.On {
		b.WriteString("# Equalizer is off\n")
		return b.String()
	}
	for _, x := range []struct {
		s      eqSide
		label  string
		render bool
	}{{m.Out, "Headphones", true}, {m.In, "Microphone", false}} {
		if !x.s.On {
			continue
		}
		fmt.Fprintf(&b, "\n# %s\n", x.label)
		d, ok := x.s.device(devs, x.render)
		if !ok {
			b.WriteString("# Device not found\n")
			continue
		}
		fmt.Fprintf(&b, "Device: %s\n", d.match())
		writeSide(&b, x.s)
	}
	b.WriteString("\nDevice: all\n")
	return b.String()
}

func apoPath() string {
	return strings.TrimRight(regStr(hklm, `SOFTWARE\EqualizerAPO`, "InstallPath"), `\/`)
}
func apoConfigDir() string {
	p := apoPath()
	if p == "" {
		return ""
	}
	if c := strings.TrimRight(regStr(hklm, `SOFTWARE\EqualizerAPO`, "ConfigPath"), `\/`); c != "" {
		return c
	}
	return filepath.Join(p, "config")
}
func apoInstalled() bool { return apoPath() != "" }

var errNoAPO = errors.New("Equalizer APO isn't installed. The steps are on the Sound page.")

func containsLine(b []byte, want string) bool {
	for _, l := range strings.Split(string(b), "\n") {
		if strings.TrimSpace(l) == want {
			return true
		}
	}
	return false
}

// writeAPO writes the configuration to the Equalizer APO folder and makes sure config.txt
// includes it. Settings the user already has there are left alone.
func (a *app) writeAPO() error {
	a.mu.Lock()
	m := a.cfg.Mix
	a.mu.Unlock()
	dir := apoConfigDir()
	if dir == "" {
		return errNoAPO
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("Couldn't write to the Equalizer APO folder: %v", err)
	}
	text := m.apoText(audioDevices())
	if err := os.WriteFile(filepath.Join(dir, "nitdeck.txt"), []byte(text), 0o644); err != nil {
		logf("APO folder: %v", err)
		return errors.New("Windows won't allow writing to the Equalizer APO folder. Press \"Allow writing\" on the Sound page.")
	}
	cfg := filepath.Join(dir, "config.txt")
	cur, err := os.ReadFile(cfg)
	if err != nil && !os.IsNotExist(err) { // writing now would wipe what the user has in there
		return fmt.Errorf("Couldn't update config.txt: %v", err)
	}
	if !containsLine(cur, "Include: nitdeck.txt") {
		nc := cur
		if len(nc) > 0 && nc[len(nc)-1] != '\n' {
			nc = append(nc, '\n')
		}
		nc = append(nc, []byte("Include: nitdeck.txt\n")...)
		if err := os.WriteFile(cfg, nc, 0o644); err != nil {
			return fmt.Errorf("Couldn't update config.txt: %v", err)
		}
	}
	logf("Equalizer APO written: %s", dir)
	return nil
}

func (b eqBand) fix() eqBand {
	switch b.Kind {
	case "PK", "LSC", "HSC", "HP", "LP":
	default:
		b.Kind = "PK"
	}
	b.Fc = clamp(b.Fc, 20, 20000)
	b.Gain = clamp(b.Gain, -24, 24)
	b.Q = clamp(b.Q, 0.1, 12)
	return b
}
func fixBands(in []eqBand) []eqBand {
	out := []eqBand{}
	for _, b := range in {
		if len(out) < 20 {
			out = append(out, b.fix())
		}
	}
	return out
}
func (s eqSide) fix(allowed []string) eqSide {
	s.Dev, s.Name = cleanName(s.Dev, 200), cleanName(s.Name, 200)
	s.Preamp = clamp(s.Preamp, -30, 12)
	if s.Phone != "" && len(phoneBands(s.Phone)) == 0 {
		s.Phone = ""
	}
	if s.Power == 0 {
		s.Power = 100
	}
	s.Power = clamp(s.Power, 10, 150)
	if !slices.Contains(allowed, s.Preset) {
		s.load(allowed[0])
	}
	s.Bands = fixBands(s.Bands)
	own := map[string][]eqBand{}
	for k, v := range s.Own {
		if p, _, _ := strings.Cut(k, "@"); slices.Contains(allowed, p) {
			own[k] = fixBands(v)
		}
	}
	s.Own = own
	return s
}
func (m mixer) fix() mixer {
	m.Out, m.In = m.Out.fix(outPresets), m.In.fix(inPresets)
	if !slices.Contains(outPresets, m.Game) {
		m.Game = "footstep"
	}
	if !slices.Contains(outPresets, m.Rest) {
		m.Rest = "music"
	}
	return m
}

// The value names are the same as in the Equalizer APO source (DeviceAPOInfo.cpp).
const (
	mmRender  = `SOFTWARE\Microsoft\Windows\CurrentVersion\MMDevices\Audio\Render`
	mmCapture = `SOFTWARE\Microsoft\Windows\CurrentVersion\MMDevices\Audio\Capture`
	propConn  = `{a45c254e-df1c-4efd-8020-67d146a850e0},2` // "Headphones", "Microphone", "CABLE Input"
	propCard  = `{b3f8fa53-0004-438e-9003-51a46e139bfc},6` // "Scarlett Solo 4th Gen"
)

type audioDev struct {
	ID     string `json:"id"` // {guid}
	Conn   string `json:"conn"`
	Card   string `json:"card"`
	Full   string `json:"full"` // name shown by Windows
	Render bool   `json:"render"`
	Active bool   `json:"active"`
	Focus  bool   `json:"focus"` // Focusrite, Scarlett
	Cable  bool   `json:"cable"` // virtual cable
}

func (d audioDev) endpoint() string {
	if d.Render {
		return "{0.0.0.00000000}." + d.ID
	}
	return "{0.0.1.00000000}." + d.ID
}

func audioDevices() []audioDev {
	out := []audioDev{}
	for _, x := range []struct {
		path   string
		render bool
	}{{mmRender, true}, {mmCapture, false}} {
		for _, g := range regSubkeys(hklm, x.path) {
			base := x.path + `\` + g
			conn := strings.TrimSpace(regStr(hklm, base+`\Properties`, propConn))
			card := strings.TrimSpace(regStr(hklm, base+`\Properties`, propCard))
			if conn == "" && card == "" {
				continue
			}
			st, _ := regDword(hklm, base, "DeviceState")
			full := conn
			if card != "" {
				full = strings.TrimSpace(conn + " (" + card + ")")
			}
			low := strings.ToLower(full)
			out = append(out, audioDev{ID: g, Conn: conn, Card: card, Full: full, Render: x.render, Active: st&15 == 1,
				Focus: isFocus(full),
				Cable: strings.Contains(low, "vb-audio") || strings.HasPrefix(low, "cable ") || strings.Contains(low, "voicemeeter"),
			})
		}
	}
	return out
}

func isFocus(name string) bool {
	n := strings.ToLower(name)
	return strings.Contains(n, "focusrite") || strings.Contains(n, "scarlett")
}

// device finds the device this side applies to: the chosen one, one with the same name, or a Focusrite.
// Changing the driver changes both name and id of the card ("Focusrite USB Audio" and "Scarlett Solo 4th Gen"
// are the same card), so a lost Focusrite falls back to the one that is plugged in.
func (s eqSide) device(devs []audioDev, render bool) (audioDev, bool) {
	for _, want := range []func(d audioDev) bool{
		func(d audioDev) bool { return s.Dev != "" && d.ID == s.Dev && d.Active },
		func(d audioDev) bool { return s.Name != "" && d.Full == s.Name && d.Active },
		func(d audioDev) bool { return (s.Dev == "" || isFocus(s.Name)) && d.Focus && d.Active },
		func(d audioDev) bool { return s.Dev != "" && d.ID == s.Dev },
	} {
		for _, d := range devs {
			if d.Render == render && want(d) {
				return d, true
			}
		}
	}
	return audioDev{}, false
}

const propFx = "{d04e05a6-594b-4fb6-a80d-01af5eed7d1d}," // slots Windows has for audio effects (PKEY_FX_*)

// attached tells whether Equalizer APO is really hooked to the device of this side.
// Windows drops the hook when the driver is updated. The file is still right then, but nothing changes in the sound.
func (s eqSide) attached(devs []audioDev, render bool) bool {
	d, ok := s.device(devs, render)
	if !ok {
		return false
	}
	base := mmCapture
	if render {
		base = mmRender
	}
	for _, slot := range []string{"1", "2", "5", "6", "7", "13", "14", "15"} {
		for _, id := range regList(hklm, base+`\`+d.ID+`\FxProperties`, propFx+slot) {
			if strings.Contains(strings.ToLower(regStr(hklm, `SOFTWARE\Classes\CLSID\`+id+`\InprocServer32`, "")), "equalizerapo") {
				return true
			}
		}
	}
	return false
}

var cardGen atomic.Int32 // goes up whenever the card or driver changes, the UI reloads the page

// cardCheck notices a new card or driver and writes the equalizer for the new device.
func cardCheck(last string) string {
	now := fmt.Sprint(audioDevices(), cardDriver(), apoPath())
	if now == last {
		return now
	}
	a.mu.Lock()
	on := a.cfg.Mix.On
	a.mu.Unlock()
	if last != "" {
		logf("sound card changed, driver: %s", cardDriver())
		cardGen.Add(1)
		audioDo(func() { audio.at = time.Time{} })
	}
	if on {
		if err := a.mixDone(); err != nil {
			logf("sound card: %v", err)
		}
	}
	return now
}

// cardLoop only reads the registry, it touches neither the device nor the game.
func cardLoop() {
	last := ""
	for {
		safe(func() { last = cardCheck(last) })
		pause(4000)
	}
}

// cardDriver tells which driver the Scarlett runs on: "windows", "focusrite" or empty.
func cardDriver() string {
	const usb = `SYSTEM\CurrentControlSet\Enum\USB`
	found := ""
	for _, k := range regSubkeys(hklm, usb) {
		if !strings.HasPrefix(strings.ToUpper(k), "VID_1235") {
			continue
		}
		for _, n := range regSubkeys(hklm, usb+`\`+k) {
			sv := strings.ToLower(regStr(hklm, usb+`\`+k+`\`+n, "Service"))
			switch {
			case strings.Contains(sv, "focusrite"):
				return "focusrite"
			case strings.HasPrefix(sv, "usbaudio"):
				found = "windows"
			}
		}
	}
	return found
}

// setUsbSuspend turns USB selective suspend off (true) or back on (false).
// One of the known cures for the periodic crackle of the Focusrite with the Windows driver.
func setUsbSuspend(off bool) error {
	v := "1" // on
	if off {
		v = "0" // off
	}
	const grp, sub = "2a737441-1930-4402-8d77-b2bebba308a3", "48e6b7a6-50f5-4782-a5d4-53bb8f07e226" // USB settings, selective suspend
	for _, cmd := range [][]string{
		{"/SETACVALUEINDEX", "SCHEME_CURRENT", grp, sub, v},
		{"/SETDCVALUEINDEX", "SCHEME_CURRENT", grp, sub, v},
		{"/SETACTIVE", "SCHEME_CURRENT"},
	} {
		if err := runCmd("powercfg", cmd...); err != nil {
			return errors.New("Couldn't change the USB power setting (it may need an administrator)")
		}
	}
	logf("USB selective suspend off=%v", off)
	return nil
}

var openTargets = map[string]string{
	"apo":     "https://sourceforge.net/projects/equalizerapo/files/latest/download",
	"sound":   "mmsys.cpl",
	"startup": "ms-settings:startupapps",
	"colors":  "ms-settings:colors",
	"release": "https://github.com/" + repo + "/releases/latest",
}

func openKnown(key string) error {
	if key == "allow" { // write access to the APO folder, Windows asks for permission
		d := apoConfigDir()
		if d == "" {
			return errNoAPO
		}
		elevate("icacls.exe", `"`+d+`" /grant *S-1-5-32-545:(OI)(CI)M`)
		return nil
	}
	if key == "selector" { // which devices it runs on is chosen in Equalizer APO's own window
		if apoPath() == "" {
			return errNoAPO
		}
		for _, n := range []string{"DeviceSelector.exe", "Configurator.exe"} { // renamed in 1.4
			if f := filepath.Join(apoPath(), n); fileExists(f) {
				elevate(f, "")
				return nil
			}
		}
		return errors.New("Couldn't find the Equalizer APO device selector. Try installing it again.")
	}
	if key == "config" { // the config folder of Equalizer APO
		d := apoConfigDir()
		if d == "" {
			return errors.New("Equalizer APO isn't installed")
		}
		openTarget(d)
		return nil
	}
	t, ok := openTargets[key]
	if !ok || key == "release" && repo == "" {
		return errors.New("Unknown target")
	}
	openTarget(t)
	return nil
}

// mixDone saves the new settings and hands them to Equalizer APO.
func (a *app) mixDone() error {
	a.mu.Lock()
	a.cfg.Mix = a.cfg.Mix.fix()
	a.saveLocked()
	a.mu.Unlock()
	if !apoInstalled() {
		return nil // the page already shows the setup steps
	}
	return a.writeAPO()
}
func (a *app) side(name string) *eqSide {
	if name == "in" {
		return &a.cfg.Mix.In
	}
	return &a.cfg.Mix.Out
}

var mixWas struct{ now, seen int } // 1: in a game, 2: not

// mixAuto switches to footsteps when a game opens and to music when it closes. It only acts at the switch,
// a profile picked by hand in between stays.
func mixAuto(c *config, v view) {
	if tickNo%10 != 5 {
		return
	}
	in := 2
	if guard.on.Load() || v.full && !notGame[v.exe] {
		in = 1
	}
	if in != mixWas.seen {
		mixWas.seen = in // believed when it holds for two seconds
		return
	}
	if in == mixWas.now {
		return
	}
	first := mixWas.now == 0
	mixWas.now = in
	if !c.Mix.On || !c.Mix.Swap || first && in == 2 && c.Mix.Out.Preset != c.Mix.Game { // the app closed for Rust and left the footstep profile on
		return
	}
	want := c.Mix.Game
	if in == 2 {
		want = c.Mix.Rest
	}
	go safe(func() {
		a.mu.Lock()
		same := a.cfg.Mix.Out.Preset == want
		if !same {
			a.cfg.Mix.Out.load(want)
		}
		a.mu.Unlock()
		if !same {
			logf("sound profile: %s", want)
			a.mixDone()
		}
	})
}
