package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"os"
	"time"
)

var speed = 1 // shortens the waits in tests

func pause(ms int) { time.Sleep(time.Duration(ms) * time.Millisecond / time.Duration(speed)) }

func main() {
	defer func() {
		if r := recover(); r != nil {
			crash(r)
			os.Exit(1)
		}
	}()
	quiet := len(os.Args) > 1 && os.Args[1] == "--quiet"
	if !platformInit() || rustAtStart(quiet) {
		return
	}
	if err := boot(); err != nil {
		panic(err)
	}
	platformRun(quiet)
}

// boot loads the settings and opens the UI server for this computer only.
func boot() error {
	a.cfg = loadConfig()
	t := make([]byte, 16)
	if _, err := rand.Read(t); err != nil {
		return err
	}
	a.token = hex.EncodeToString(t)
	if b := readFile("crosshair.png"); b != nil {
		setCrossPNG(b, a.cfg.Cross.Alpha)
	}
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", listenPort))
	if err != nil {
		if ln, err = net.Listen("tcp", "127.0.0.1:0"); err != nil {
			return err
		}
	}
	a.url = "http://" + ln.Addr().String()
	logf("Nitdeck %s started", version)
	go http.Serve(ln, a.handler())
	return nil
}
