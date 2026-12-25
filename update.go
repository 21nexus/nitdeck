package main

// New version check. Once a day it asks GitHub for the number of the latest release. Downloading is up to the user.

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

const repo = "21nexus/nitdeck" // if empty, the app never goes online

var newVer atomic.Value // string
var verCode = regexp.MustCompile(`^\d{1,3}(\.\d{1,3}){1,2}$`)

// newer: is version b newer than a?
func newer(a, b string) bool {
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < 3; i++ {
		m, n := 0, 0
		if i < len(x) {
			m, _ = strconv.Atoi(x[i])
		}
		if i < len(y) {
			n, _ = strconv.Atoi(y[i])
		}
		if m != n {
			return n > m
		}
	}
	return false
}
func checkUpdate(url string) error {
	r, err := (&http.Client{Timeout: 15 * time.Second}).Get(url)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	var v struct {
		Tag string `json:"tag_name"`
	}
	if r.StatusCode != 200 {
		return fmt.Errorf("status %d", r.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&v); err != nil {
		return err
	}
	t := strings.TrimPrefix(v.Tag, "v")
	if !verCode.MatchString(t) || !newer(version, t) {
		t = ""
	}
	newVer.Store(t)
	return nil
}
func updateLoop() {
	if repo == "" || packaged() {
		return
	}
	var last time.Time
	for {
		pause(60000)
		a.mu.Lock()
		on := a.cfg.Update
		a.mu.Unlock()
		if on && !guard.on.Load() && time.Since(last) > 24*time.Hour {
			last = time.Now()
			if err := checkUpdate("https://api.github.com/repos/" + repo + "/releases/latest"); err != nil {
				logf("update check failed: %v", err)
			}
		}
	}
}
