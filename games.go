package main

import (
	"maps"
	"strings"
)

// Games with anti-cheat. While one of these runs, the app keeps no window on the screen.
type game struct {
	Exe  string `json:"exe"` // lower case
	Name string `json:"name"`
	Kind string `json:"kind"`
	Lock bool   `json:"lock"` // protection can't be turned off
	Note string `json:"note,omitempty"`
	User bool   `json:"user"`
}

var knownGames = []game{
	{Exe: "valorant-win64-shipping.exe", Name: "VALORANT", Kind: "Riot", Lock: true},
	{Exe: "valorant.exe", Name: "VALORANT", Kind: "Riot", Lock: true},
	{Exe: "league of legends.exe", Name: "League of Legends and TFT", Kind: "Riot", Lock: true},
	{Exe: "fortniteclient-win64-shipping.exe", Name: "Fortnite", Kind: "Easy Anti-Cheat"},
	{Exe: "r5apex.exe", Name: "Apex Legends", Kind: "Easy Anti-Cheat"},
	{Exe: "r5apex_dx12.exe", Name: "Apex Legends", Kind: "Easy Anti-Cheat"},
	{Exe: "deadbydaylight-win64-shipping.exe", Name: "Dead by Daylight", Kind: "Easy Anti-Cheat"},
	{Exe: "deadbydaylight-egs-shipping.exe", Name: "Dead by Daylight", Kind: "Easy Anti-Cheat"},
	{Exe: "huntgame.exe", Name: "Hunt: Showdown", Kind: "Easy Anti-Cheat"},
	{Exe: "discovery.exe", Name: "THE FINALS", Kind: "Easy Anti-Cheat"},
	{Exe: "pioneergame.exe", Name: "ARC Raiders", Kind: "Easy Anti-Cheat"},
	{Exe: "sotgame.exe", Name: "Sea of Thieves", Kind: "Easy Anti-Cheat"},
	{Exe: "eldenring.exe", Name: "Elden Ring", Kind: "Easy Anti-Cheat"},
	{Exe: "nightreign.exe", Name: "Elden Ring Nightreign", Kind: "Easy Anti-Cheat"},
	{Exe: "squadgame.exe", Name: "Squad", Kind: "Easy Anti-Cheat"},
	{Exe: "escapefromtarkov.exe", Name: "Escape from Tarkov", Kind: "BattlEye"},
	{Exe: "rainbowsix.exe", Name: "Rainbow Six Siege", Kind: "BattlEye"},
	{Exe: "rainbowsix_vulkan.exe", Name: "Rainbow Six Siege", Kind: "BattlEye"},
	{Exe: "rainbowsix_dx11.exe", Name: "Rainbow Six Siege", Kind: "BattlEye"},
	{Exe: "tslgame.exe", Name: "PUBG", Kind: "BattlEye"},
	{Exe: "dayz_x64.exe", Name: "DayZ", Kind: "BattlEye"},
	{Exe: "arma3_x64.exe", Name: "Arma 3", Kind: "BattlEye"},
	{Exe: "destiny2.exe", Name: "Destiny 2", Kind: "BattlEye"},
	{Exe: "gta5.exe", Name: "GTA V", Kind: "BattlEye"},
	{Exe: "gta5_enhanced.exe", Name: "GTA V", Kind: "BattlEye"},
	{Exe: "scum.exe", Name: "SCUM", Kind: "BattlEye"},
	{Exe: "arkascended.exe", Name: "ARK: Survival Ascended", Kind: "BattlEye"},
	{Exe: "cs2.exe", Name: "Counter-Strike 2", Kind: "Other"},
	{Exe: "deadlock.exe", Name: "Deadlock", Kind: "Other"},
	{Exe: "cod.exe", Name: "Call of Duty", Kind: "Other"},
	{Exe: "bf6.exe", Name: "Battlefield 6", Kind: "Other"},
	{Exe: "bf2042.exe", Name: "Battlefield 2042", Kind: "Other"},
	{Exe: "fc26.exe", Name: "EA SPORTS FC 26", Kind: "Other"},
	{Exe: "fc25.exe", Name: "EA SPORTS FC 25", Kind: "Other"},
	{Exe: "overwatch.exe", Name: "Overwatch 2", Kind: "Other"},
	{Exe: "wow.exe", Name: "World of Warcraft", Kind: "Other"},
	{Exe: "marvel-win64-shipping.exe", Name: "Marvel Rivals", Kind: "Other"},
	{Exe: "deltaforceclient-win64-shipping.exe", Name: "Delta Force", Kind: "Other"},
	{Exe: "genshinimpact.exe", Name: "Genshin Impact", Kind: "Other"},
	{Exe: "robloxplayerbeta.exe", Name: "Roblox", Kind: "Other"},
	{Exe: "pointblank.exe", Name: "Point Blank", Kind: "Other"},
	{Exe: "knightonline.exe", Name: "Knight Online", Kind: "Other"},
}

var knownByExe = func() map[string]game {
	m := map[string]game{}
	for _, g := range knownGames {
		m[g.Exe] = g
	}
	return m
}()

// guarded tells whether a running program is a protected game.
func (c *config) guarded(exe string) (game, bool) {
	exe = strings.ToLower(exe)
	g, known := knownByExe[exe]
	if !known {
		switch { // names that carry a build number
		case strings.HasPrefix(exe, "fivem_") && strings.HasSuffix(exe, "gtaprocess.exe"):
			g, known = game{Exe: exe, Name: "FiveM", Kind: "Other"}, true
		case strings.HasPrefix(exe, "cod") && strings.HasSuffix(exe, "-cod.exe"):
			g, known = game{Exe: exe, Name: "Call of Duty", Kind: "Other"}, true
		}
	}
	for _, x := range c.Extra {
		if x.Exe == exe {
			g, known = x, true
		}
	}
	if !known {
		return game{}, false
	}
	return g, g.Lock || !c.Unguard[exe]
}

// setUnguard never edits the map in place, the loop may be reading the old one.
func (c *config) setUnguard(exe string, off bool) {
	c.Unguard = maps.Clone(c.Unguard)
	delete(c.Unguard, exe)
	if off {
		c.Unguard[exe] = true
	}
}
