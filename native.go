package main

import (
	"sync"
	"unsafe"
)

const (
	hklm = uint32(0x80000002)
	hkcu = uint32(0x80000001)

	clsMain  = "NitdeckMain"
	clsLayer = "NitdeckLayer"
	uiTitle  = "Nitdeck"

	wmClose = 0x0010
	wmTray  = 0x8001
	wmOpen  = 0x8002
	wmRun   = 0x8003 // run queued jobs on the window thread
)

type point struct{ X, Y int32 }
type wndClass struct {
	Size, Style                    uint32
	Proc                           uintptr
	ClsExtra, WndExtra             int32
	Inst, Icon, Cursor, Background uintptr
	Menu, Name                     unsafe.Pointer
	IconSm                         uintptr
}
type msgT struct {
	Hwnd   uintptr
	Msg    uint32
	WP, LP uintptr
	Time   uint32
	Pt     point
	_      uint32
}
type notifyIcon struct {
	Size                uint32
	Hwnd                uintptr
	ID, Flags, Callback uint32
	Icon                uintptr
	Tip                 [128]uint16
	State, StateMask    uint32
	Info                [256]uint16
	Version             uint32
	Title               [64]uint16
	InfoFlags           uint32
	Guid                [16]byte
	Balloon             uintptr
}
type bmpInfo struct {
	Size            uint32
	W, H            int32
	Planes, Bpp     uint16
	Comp, ImgSize   uint32
	XPels, YPels    int32
	Used, Important uint32
	Colors          [4]uint32
}
type blendFn struct{ Op, Flags, Alpha, Format byte }
type procEntry struct {
	Size, Usage, PID        uint32
	Heap                    uintptr
	Module, Threads, Parent uint32
	Pri                     int32
	Flags                   uint32
	Exe                     [260]uint16
}
type appBar struct {
	Size     uint32
	Hwnd     uintptr
	Msg, Edg uint32
	Rc       rect
	LP       uintptr
}

// The build stops if the struct sizes differ from the ones in 64-bit Windows.
var (
	_ [976 - unsafe.Sizeof(notifyIcon{})]byte
	_ [unsafe.Sizeof(notifyIcon{}) - 976]byte
	_ [80 - unsafe.Sizeof(wndClass{})]byte
	_ [unsafe.Sizeof(wndClass{}) - 80]byte
	_ [840 - unsafe.Sizeof(dispDev{})]byte
	_ [unsafe.Sizeof(dispDev{}) - 840]byte
	_ [264 - unsafe.Sizeof(physMon{})]byte
	_ [unsafe.Sizeof(physMon{}) - 264]byte
	_ [104 - unsafe.Sizeof(monInfo{})]byte
	_ [unsafe.Sizeof(monInfo{}) - 104]byte
	_ [220 - unsafe.Sizeof(devMode{})]byte
	_ [unsafe.Sizeof(devMode{}) - 220]byte
	_ [72 - unsafe.Sizeof(dcPath{})]byte
	_ [unsafe.Sizeof(dcPath{}) - 72]byte
	_ [64 - unsafe.Sizeof(dcMode{})]byte
	_ [unsafe.Sizeof(dcMode{}) - 64]byte
	_ [420 - unsafe.Sizeof(dcName{})]byte
	_ [unsafe.Sizeof(dcName{}) - 420]byte
	_ [32 - unsafe.Sizeof(dcColor{})]byte
	_ [unsafe.Sizeof(dcColor{}) - 32]byte
	_ [568 - unsafe.Sizeof(procEntry{})]byte
	_ [unsafe.Sizeof(procEntry{}) - 568]byte
	_ [48 - unsafe.Sizeof(appBar{})]byte
	_ [unsafe.Sizeof(appBar{}) - 48]byte
	_ [48 - unsafe.Sizeof(msgT{})]byte
	_ [unsafe.Sizeof(msgT{}) - 48]byte
)

var (
	hMain     uintptr
	hInst     uintptr
	nid       notifyIcon
	wmTaskbar uint32
	jobMu     sync.Mutex
	jobs      []func()
)

// runUI runs f on the thread that owns the windows.
func runUI(f func()) {
	jobMu.Lock()
	jobs = append(jobs, f)
	jobMu.Unlock()
	call(user32, "PostMessageW", hMain, wmRun, 0, 0)
}
func runJobs() {
	jobMu.Lock()
	l := jobs
	jobs = nil
	jobMu.Unlock()
	for _, f := range l {
		safe(f)
	}
}
func ticks() uint32 { return uint32(call(kernel32, "GetTickCount")) }
