package main

// Black click-through windows that dim parts of the screen.

import "unsafe"

// All of these let clicks through to the window below and never take focus.
const (
	lTask  = iota
	lFocus // and the next three, one for each side of the window
	_
	_
	_
	lStill
	lCurtain
	lCare
	lCross
	lHud
	lCount
)

type layer struct {
	h     uintptr
	rc    rect
	alpha int
	shown bool
	age   int
}

var layers [lCount]layer

func (l *layer) ensure() {
	if l.h == 0 {
		// LAYERED | TRANSPARENT | TOPMOST | TOOLWINDOW | NOACTIVATE, WS_POPUP
		l.h = call(user32, "CreateWindowExW", uint32(0x080800A8), wp(clsLayer), 0, uint32(0x80000000), 0, 0, 0, 0, 0, 0, hInst, 0)
		l.alpha, l.shown = -1, false
	}
}
func (l *layer) hide() {
	if l.h != 0 && l.shown {
		call(user32, "ShowWindow", l.h, 0)
		l.shown = false
	}
}
func (l *layer) drop() {
	if l.h != 0 {
		call(user32, "DestroyWindow", l.h)
	}
	*l = layer{}
}
func (l *layer) place(rc rect) {
	// HWND_TOPMOST, NOACTIVATE | SHOWWINDOW | NOOWNERZORDER | NOSENDCHANGING
	call(user32, "SetWindowPos", l.h, -1, rc.L, rc.T, rc.w(), rc.h(), 0x0650)
	l.rc, l.shown, l.age = rc, true, 0
}

// fill shows a plain black layer. It is put back on top now and then because the taskbar can climb over it.
func (l *layer) fill(rc rect, alpha int) {
	if rc.empty() || alpha <= 0 {
		l.hide()
		return
	}
	l.ensure()
	if alpha = min(alpha, 255); alpha != l.alpha {
		call(user32, "SetLayeredWindowAttributes", l.h, 0, alpha, 2)
		l.alpha = alpha
	}
	if l.age++; !l.shown || rc != l.rc || l.age >= 3 {
		l.place(rc)
	}
}

// picture puts a transparent image on the layer. px is premultiplied BGRA, top to bottom.
func (l *layer) picture(px []byte, x, y, w, h int32, alpha int) bool {
	if w <= 0 || h <= 0 || len(px) < int(w)*int(h)*4 {
		return false
	}
	l.ensure()
	sdc := call(user32, "GetDC", 0)
	mdc := call(gdi32, "CreateCompatibleDC", sdc)
	bi := bmpInfo{Size: 40, W: w, H: -h, Planes: 1, Bpp: 32}
	var bits unsafe.Pointer
	dib := call(gdi32, "CreateDIBSection", sdc, p(&bi), 0, p(&bits), 0, 0)
	ok := false
	if dib != 0 && bits != nil {
		copy(unsafe.Slice((*byte)(bits), len(px)), px)
		old := call(gdi32, "SelectObject", mdc, dib)
		pos, size, src := point{x, y}, point{w, h}, point{}
		bl := blendFn{0, 0, byte(clamp(alpha, 0, 255)), 1}
		ok = uint32(call(user32, "UpdateLayeredWindow", l.h, sdc, p(&pos), p(&size), mdc, p(&src), 0, p(&bl), 2)) != 0
		call(gdi32, "SelectObject", mdc, old)
	}
	if dib != 0 {
		call(gdi32, "DeleteObject", dib)
	}
	call(gdi32, "DeleteDC", mdc)
	call(user32, "ReleaseDC", 0, sdc)
	if ok {
		l.place(rect{x, y, x + w, y + h})
	}
	return ok
}
func dropLayers() {
	for i := range layers {
		layers[i].drop()
	}
	crossShown = crossKey{}
	stillShown = false
	care.on, care.px = false, nil
}
