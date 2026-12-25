package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// mode is a set of settings applied with one click. In the percentages -1 means "leave it alone".
type mode struct {
	Name  string `json:"name"`
	Bri   int    `json:"bri"`
	Con   int    `json:"con"`
	Sharp int    `json:"sharp"`
	Curve curve  `json:"curve"`
	Pic   int    `json:"pic"` // Samsung picture mode
	BE    int    `json:"be"`  // Samsung black equalizer
}
type rule struct {
	Exe  string `json:"exe"`
	Name string `json:"name"`
	Mode int    `json:"mode"`
	Res  string `json:"res"` // screen while the game runs, "1920x1080@240"; empty leaves it alone
}

var resCode = regexp.MustCompile(`^\d{3,5}x\d{3,5}@\d{2,3}$`)

type night struct {
	On   bool `json:"on"`
	From int  `json:"from"`
	To   int  `json:"to"`
	Mode int  `json:"mode"`
}
type cross struct {
	On    bool     `json:"on"`
	Code  string   `json:"code"` // short code of the crosshair drawn by the UI
	Alpha int      `json:"alpha"`
	X     int      `json:"x"`
	Y     int      `json:"y"`
	Apps  []string `json:"apps"` // games that may show the crosshair
}
type aim struct {
	Style int  `json:"style"` // 1..6
	Auto  bool `json:"auto"`  // turn it on by itself in protected games
}
type hotkey struct {
	Mods  int    `json:"mods"`
	VK    int    `json:"vk"`
	Label string `json:"label"`
}
type config struct {
	Monitor      string            `json:"monitor"`
	Taskbar      bool              `json:"taskbar"`
	TaskbarLevel int               `json:"taskbarLevel"`
	Focus        bool              `json:"focus"`
	FocusLevel   int               `json:"focusLevel"`
	Idle         bool              `json:"idle"`
	IdleMinutes  int               `json:"idleMinutes"`
	IdleLevel    int               `json:"idleLevel"`
	Away         bool              `json:"away"`
	AwaySeconds  int               `json:"awaySeconds"`
	Still        bool              `json:"still"`
	StillMinutes int               `json:"stillMinutes"`
	StillLevel   int               `json:"stillLevel"`
	Care         bool              `json:"care"`
	CareHours    int               `json:"careHours"`
	Map          bool              `json:"map"`
	Samsung      string            `json:"samsung"` // "auto", "on", "off"
	Hud          bool              `json:"hud"`
	Fx           bool              `json:"fx"`
	Accent       string            `json:"accent"` // accent color of the UI and the on-screen notice
	Welcomed     bool              `json:"welcomed"`
	Lang         string            `json:"lang"`   // "en", "tr"
	Guided       bool              `json:"guided"` // the first-run guide is done
	Update       bool              `json:"update"` // tell me about new versions
	Active       int               `json:"active"`
	Curve        curve             `json:"curve"`
	Modes        []mode            `json:"modes"`
	Night        night             `json:"night"`
	Rules        []rule            `json:"rules"`
	Unguard      map[string]bool   `json:"unguard"`
	Extra        []game            `json:"extra"`
	Cross        cross             `json:"cross"`
	Aim          aim               `json:"aim"`
	Keys         map[string]hotkey `json:"keys"`

	Usage  map[string]int64             `json:"usage"`  // seconds since the last break, per monitor
	Snooze map[string]int64             `json:"snooze"` // usage second of the next reminder
	Proof  map[string]map[string]string `json:"proof"`  // monitor, setting: "ok" or "no"
	Caps   map[string]string            `json:"caps"`
	Lit    map[string]int64             `json:"lit"` // when the screen was last lit

	// Kept on disk so the old settings survive if the app closes while a rule is active.
	AutoKey  string `json:"autoKey"`
	AutoSave *mode  `json:"autoSave"`

	Mix     mixer   `json:"mix"`
	Tone    careCfg `json:"tone"`    // color care
	Battery bool    `json:"battery"` // battery levels

	NightOn  bool `json:"nightOn"`  // night vision key, always off at start
	NightPow int  `json:"nightPow"` // 10..100

	Looks []lookT `json:"looks"` // looks saved by the user
}

// lookT is a color look saved by the user.
type lookT struct {
	Name  string `json:"name"`
	Curve curve  `json:"curve"`
}

const modeCount = 5

func defModes() []mode {
	n := curve{Black: 0, Gamma: 100, Warm: 0, Lift: 0, Sat: 100}
	return []mode{
		{"Competitive", 100, -1, -1, curve{Black: 35, Gamma: 100, Warm: 0, Lift: 0, Sat: 100}, -1, -1},
		{"Adventure", 80, -1, -1, n, -1, -1},
		{"Cinema", 60, -1, -1, curve{Black: 0, Gamma: 98, Warm: 12, Lift: 0, Sat: 100}, -1, -1},
		{"Desktop", 40, -1, -1, n, -1, -1},
		{"Night", 15, -1, -1, curve{Black: 0, Gamma: 100, Warm: 60, Lift: 0, Sat: 100}, -1, -1},
	}
}

const (
	modAlt, modCtrl, modShift, modWin = 1, 2, 4, 8
	defCross                          = "N1;plus;7;4;2;1;0;0;00ff66"
)

var keyOrder = []string{"panel", "up", "down", "cross", "mode", "black", "night"}

func defKeys() map[string]hotkey {
	ca := modCtrl | modAlt
	return map[string]hotkey{
		"panel": {ca, 'N', "Ctrl + Alt + N"},
		"up":    {ca, 0x21, "Ctrl + Alt + PgUp"},
		"down":  {ca, 0x22, "Ctrl + Alt + PgDn"},
		"cross": {ca, 'X', "Ctrl + Alt + X"},
		"mode":  {ca, 'M', "Ctrl + Alt + M"},
		"black": {ca, 'B', "Ctrl + Alt + B"},
		"night": {0, 0x77, "F8"},
	}
}
func defaults() config {
	return config{
		TaskbarLevel: 60, FocusLevel: 55,
		Idle: true, IdleMinutes: 3, IdleLevel: 92,
		AwaySeconds: 60, StillMinutes: 15, StillLevel: 35,
		Care: true, CareHours: 6, Map: true, Tone: careCfg{slices.Clone(careColors), 5, 5},
		Samsung: "auto", Hud: true, Fx: true, Accent: "4db5ff", Lang: "en", Guided: true, Update: true, Battery: true,
		Active: -1, Curve: curve{}.fix(), Modes: defModes(), NightPow: 75,
		Night: night{From: 23 * 60, To: 7 * 60, Mode: 4},
		Cross: cross{Code: defCross, Alpha: 100}, Aim: aim{Style: 1},
		Keys: defKeys(), Mix: defMixer(),
	}
}

func defMixer() mixer {
	out, in := eqSide{On: true}, eqSide{On: true}
	out.load("music")
	in.load("mic_broadcast")
	return mixer{Out: out, In: in, Game: "footstep", Rest: "music"}
}

var hexColor = regexp.MustCompile(`^[0-9a-f]{6}$`)
var crossCode = regexp.MustCompile(`^N1;[a-z]{2,8}(;\d{1,3}){6};[0-9a-f]{6}$|^png$`)

func cleanName(s string, n int) string {
	s = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, strings.TrimSpace(s))
	if r := []rune(s); len(r) > n {
		s = string(r[:n])
	}
	return s
}
func (m mode) fix(def mode) mode {
	if m.Name = cleanName(m.Name, 14); m.Name == "" {
		m.Name = def.Name
	}
	m.Bri, m.Con, m.Sharp = clamp(m.Bri, -1, 100), clamp(m.Con, -1, 100), clamp(m.Sharp, -1, 100)
	m.Pic, m.BE, m.Curve = clamp(m.Pic, -1, 9), clamp(m.BE, -1, 10), m.Curve.fix()
	return m
}

// fix pulls every value coming from the file or the UI into its safe range.
func (c *config) fix() {
	d := defaults()
	c.TaskbarLevel, c.FocusLevel = clamp(c.TaskbarLevel, 10, 100), clamp(c.FocusLevel, 10, 95)
	if !hexColor.MatchString(c.Accent) {
		c.Accent = d.Accent
	}
	if c.Lang != "tr" {
		c.Lang = "en"
	}
	c.IdleMinutes, c.IdleLevel = clamp(c.IdleMinutes, 1, 60), clamp(c.IdleLevel, 30, 100)
	c.AwaySeconds = clamp(c.AwaySeconds, 5, 600)
	c.StillMinutes, c.StillLevel = clamp(c.StillMinutes, 1, 120), clamp(c.StillLevel, 10, 70)
	c.CareHours = clamp(c.CareHours, 1, 24)
	if c.Samsung != "on" && c.Samsung != "off" {
		c.Samsung = "auto"
	}
	if len(c.Modes) != modeCount {
		c.Modes = d.Modes
	}
	for i := range c.Modes {
		c.Modes[i] = c.Modes[i].fix(d.Modes[i])
	}
	c.Active = clamp(c.Active, -1, modeCount-1)
	c.Curve = c.Curve.fix()
	c.NightPow = clamp(c.NightPow, 10, 100)
	c.Night.From, c.Night.To = clamp(c.Night.From, 0, 1439), clamp(c.Night.To, 0, 1439)
	c.Night.Mode = clamp(c.Night.Mode, 0, modeCount-1)
	c.Cross.Alpha = clamp(c.Cross.Alpha, 20, 100)
	c.Cross.X, c.Cross.Y = clamp(c.Cross.X, -400, 400), clamp(c.Cross.Y, -400, 400)
	if !crossCode.MatchString(c.Cross.Code) {
		c.Cross.Code = d.Cross.Code
	}
	c.Aim.Style = clamp(c.Aim.Style, 1, 6)
	var rs []rule
	for _, r := range c.Rules {
		if r.Exe = cleanExe(r.Exe); r.Exe != "" && len(rs) < 100 {
			if !resCode.MatchString(r.Res) {
				r.Res = ""
			}
			rs = append(rs, rule{r.Exe, cleanName(r.Name, 60), clamp(r.Mode, 0, modeCount-1), r.Res})
		}
	}
	c.Rules = rs
	var ex []game
	for _, g := range c.Extra {
		if g.Exe = cleanExe(g.Exe); g.Exe != "" && len(ex) < 100 {
			ex = append(ex, game{Exe: g.Exe, Name: cleanName(g.Name, 60), Kind: "Added by you", User: true})
		}
	}
	c.Extra = ex
	var ap []string
	for _, e := range c.Cross.Apps {
		if e = cleanExe(e); e != "" && len(ap) < 200 {
			ap = append(ap, e)
		}
	}
	c.Cross.Apps = ap
	k := defKeys()
	for id, h := range c.Keys {
		if _, ok := k[id]; ok && h.VK > 0 && h.VK < 256 && h.Mods&^15 == 0 && (h.Mods != 0 || fKey(h.VK)) {
			k[id] = hotkey{h.Mods, h.VK, cleanName(h.Label, 40)}
		}
	}
	c.Keys = k
	if c.Unguard == nil {
		c.Unguard = map[string]bool{}
	}
	if c.Usage == nil {
		c.Usage = map[string]int64{}
	}
	if c.Snooze == nil {
		c.Snooze = map[string]int64{}
	}
	if c.Proof == nil {
		c.Proof = map[string]map[string]string{}
	}
	if c.Caps == nil {
		c.Caps = map[string]string{}
	}
	if c.Lit == nil {
		c.Lit = map[string]int64{}
	}
	if c.AutoSave == nil {
		c.AutoKey = ""
	}
	c.Mix = c.Mix.fix()
	c.Tone = c.Tone.fix()
	lk := []lookT{}
	for _, l := range c.Looks {
		if l.Name = cleanName(l.Name, 18); l.Name != "" && len(lk) < 40 {
			lk = append(lk, lookT{l.Name, l.Curve.fix()})
		}
	}
	c.Looks = lk
}

// fKey: F1..F24 can be hotkeys on their own, they don't get in the way of typing.
func fKey(vk int) bool { return vk >= 0x70 && vk <= 0x87 }
func cleanExe(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if i := strings.LastIndexAny(s, `\/`); i >= 0 {
		s = s[i+1:]
	}
	if s == "" || len(s) > 120 || !strings.HasSuffix(s, ".exe") || strings.ContainsAny(s, `<>:"|?*`) {
		return ""
	}
	return s
}

func dataDir() string {
	d, err := os.UserConfigDir()
	if err != nil {
		d = os.TempDir()
	}
	return filepath.Join(d, "Nitdeck")
}
func writeFile(name string, b []byte) error {
	f := filepath.Join(dataDir(), name)
	os.MkdirAll(dataDir(), 0o755)
	if err := os.WriteFile(f+".tmp", b, 0o600); err != nil {
		return err
	}
	return os.Rename(f+".tmp", f)
}
func fileExists(f string) bool { _, err := os.Stat(f); return err == nil }
func removeFile(name string)   { os.Remove(filepath.Join(dataDir(), name)) }
func readFile(name string) []byte {
	b, _ := os.ReadFile(filepath.Join(dataDir(), name))
	return b
}
func loadConfig() config {
	c := defaults()
	if b := readFile("settings.json"); b != nil {
		t := defaults()
		if json.Unmarshal(b, &t) == nil {
			c = t
		} else {
			logf("settings file is damaged, starting with defaults")
			writeFile("settings-broken.json", b)
		}
	} else {
		c.Guided = false // no settings file, so this is the first run on this computer
	}
	c.fix()
	c.NightOn = false
	return c
}
