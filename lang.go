package main

import (
	"encoding/json"
	"sync"
)

// Texts are written in English. ui/tr.json translates them to Turkish, the UI uses the same file.
var trDict = sync.OnceValue(func() map[string]string {
	m := map[string]string{}
	b, _ := uiFS.ReadFile("ui/tr.json")
	json.Unmarshal(b, &m)
	return m
})

// tr is for text shown outside the window: balloons, the tray menu and message boxes.
func tr(lang, s string) string {
	if t, ok := trDict()[s]; ok && lang == "tr" {
		return t
	}
	return s
}
