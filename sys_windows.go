//go:build !sim

package main

import (
	"fmt"
	"math"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"unsafe"
)

const listenPort = 47616

var (
	libMu sync.Mutex
	libs  = map[dll]*syscall.LazyDLL{}
	found sync.Map
	sysd  = systemDir()
)

// Libraries are loaded by full path, so a fake dll placed next to the exe is never picked up.
func systemDir() string {
	b := make([]uint16, 260)
	r, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GetSystemDirectoryW").Call(uintptr(unsafe.Pointer(&b[0])), 260)
	if r == 0 || r >= 260 {
		return `C:\Windows\System32`
	}
	return syscall.UTF16ToString(b)
}
func proc(d dll, name string) *syscall.LazyProc {
	k := string(d) + name
	if v, ok := found.Load(k); ok {
		return v.(*syscall.LazyProc)
	}
	libMu.Lock()
	l := libs[d]
	if l == nil {
		l = syscall.NewLazyDLL(filepath.Join(sysd, string(d)))
		libs[d] = l
	}
	libMu.Unlock()
	pr := l.NewProc(name)
	if pr.Find() != nil {
		pr = nil
	}
	found.Store(k, pr)
	return pr
}
func has(d dll, name string) bool { return proc(d, name) != nil }

// callErr keeps the pointers alive until the call returns. Returns 0 if the function doesn't exist.
func callErr(d dll, name string, args ...any) (uintptr, uint32) {
	pr := proc(d, name)
	if pr == nil {
		return 0, 127
	}
	raw := make([]uintptr, len(args))
	for i, x := range args {
		raw[i] = rawArg(name, x)
	}
	r, _, e := pr.Call(raw...)
	runtime.KeepAlive(args)
	no, _ := e.(syscall.Errno)
	return r, uint32(no)
}
func rawArg(name string, x any) uintptr {
	switch v := x.(type) {
	case int:
		return uintptr(v)
	case int32:
		return uintptr(v)
	case uint32:
		return uintptr(v)
	case float32: // Go also puts the first four values into the float registers
		return uintptr(math.Float32bits(v))
	case uintptr:
		return v
	case unsafe.Pointer:
		return uintptr(v)
	}
	panic(fmt.Sprintf("%s: can't pass %T to a call", name, x))
}

// comCall calls function i of a COM object.
func comCall(o unsafe.Pointer, i int, args ...any) uint32 {
	vt := *(*unsafe.Pointer)(o)
	fn := *(*uintptr)(unsafe.Add(vt, i*8))
	raw := make([]uintptr, 1, 8)
	raw[0] = uintptr(o)
	for _, x := range args {
		raw = append(raw, rawArg("com", x))
	}
	r, _, _ := syscall.SyscallN(fn, raw...)
	runtime.KeepAlive(args)
	return uint32(r)
}

// ptrCall calls a function by address (the graphics driver hands them out like that).
func ptrCall(fn uintptr, args ...any) uint32 {
	raw := make([]uintptr, len(args))
	for i, x := range args {
		raw[i] = rawArg("ptr", x)
	}
	r, _, _ := syscall.SyscallN(fn, raw...)
	runtime.KeepAlive(args)
	return uint32(r)
}
func callback2(f func(a, b uintptr) uintptr) uintptr       { return syscall.NewCallback(f) }
func callback4(f func(a, b, c, d uintptr) uintptr) uintptr { return syscall.NewCallback(f) }

// runCmd runs a command without opening a window (powercfg for example).
func runCmd(name string, args ...string) error {
	c := exec.Command(name, args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	return c.Run()
}

// openTarget lets Windows open an address or a settings page.
func openTarget(target string) {
	call(shell32, "ShellExecuteW", 0, wp("open"), wp(target), 0, 0, 1)
}

// elevate runs one command through the administrator prompt of Windows.
func elevate(exe, args string) {
	if !filepath.IsAbs(exe) {
		exe = filepath.Join(sysd, exe)
	}
	call(shell32, "ShellExecuteW", 0, wp("runas"), wp(exe), wp(args), 0, 0)
}
