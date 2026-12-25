// Nitdeck, a control panel for OLED monitors.
package main

import (
	"encoding/hex"
	"strings"
	"unicode/utf16"
	"unsafe"
)

// Every Windows function goes through call(). The real one is in sys_windows.go, the fake one
// used by the tests is in sys_sim.go. The code above them is the same in both cases.
type dll string

const (
	user32   dll = "user32.dll"
	gdi32    dll = "gdi32.dll"
	kernel32 dll = "kernel32.dll"
	shell32  dll = "shell32.dll"
	dxva2    dll = "dxva2.dll"
	advapi32 dll = "advapi32.dll"
	dwmapi   dll = "dwmapi.dll"
	powrprof dll = "powrprof.dll"
	ole32    dll = "ole32.dll"
	magnif   dll = "Magnification.dll"
	hidDll   dll = "hid.dll"
	cfgmgr   dll = "cfgmgr32.dll"
	nvapi    dll = "nvapi64.dll"
)

func call(d dll, name string, args ...any) uintptr {
	r, _ := callErr(d, name, args...)
	return r
}

// guid turns "{1CB9AD4C-DBFA-4C32-B178-C2F568A703B2}" into the byte order Windows keeps in memory.
type guid [16]byte

func newGuid(s string) *guid {
	b, err := hex.DecodeString(strings.ReplaceAll(strings.Trim(s, "{}"), "-", ""))
	if err != nil || len(b) != 16 {
		panic("guid: " + s)
	}
	g := guid{b[3], b[2], b[1], b[0], b[5], b[4], b[7], b[6]}
	copy(g[8:], b[8:])
	return &g
}

// pwstr reads a zero-terminated string handed out by Windows.
func pwstr(q unsafe.Pointer) string {
	if q == nil {
		return ""
	}
	var u []uint16
	for i := 0; i < 4096; i++ {
		c := *(*uint16)(unsafe.Add(q, i*2))
		if c == 0 {
			break
		}
		u = append(u, c)
	}
	return string(utf16.Decode(u))
}

func wide(s string) []uint16     { return append(utf16.Encode([]rune(s)), 0) }
func wp(s string) unsafe.Pointer { return unsafe.Pointer(&wide(s)[0]) }
func narrow(b []uint16) string {
	for i, c := range b {
		if c == 0 {
			b = b[:i]
			break
		}
	}
	return string(utf16.Decode(b))
}
func put(dst []uint16, s string) {
	u := wide(s)
	if len(u) > len(dst) {
		u = append(u[:len(dst)-1:len(dst)-1], 0)
	}
	copy(dst, u)
}

var (
	never bool
	sink  any
)

// p forces the variable onto the heap. A stack can move while it grows and leave Windows with a stale address.
func p[T any](v *T) unsafe.Pointer {
	if never {
		sink = v
	}
	return unsafe.Pointer(v)
}
