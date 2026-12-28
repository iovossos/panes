//go:build windows

package main

import (
	"errors"
	"runtime"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32                = windows.NewLazySystemDLL("user32.dll")
	kernel32              = windows.NewLazySystemDLL("kernel32.dll")
	pOpen, pClose, pEmpty = user32.NewProc("OpenClipboard"), user32.NewProc("CloseClipboard"), user32.NewProc("EmptyClipboard")
	pGet, pSet            = user32.NewProc("GetClipboardData"), user32.NewProc("SetClipboardData")
	pAlloc, pFree, pLock  = kernel32.NewProc("GlobalAlloc"), kernel32.NewProc("GlobalFree"), kernel32.NewProc("GlobalLock")
	pUnlock, pSize, pMove = kernel32.NewProc("GlobalUnlock"), kernel32.NewProc("GlobalSize"), kernel32.NewProc("RtlMoveMemory")
	pSetLong, pCall, pBox = user32.NewProc("SetWindowLongPtrW"), user32.NewProc("CallWindowProcW"), user32.NewProc("MessageBoxW")
)

const unicodeText = 13

func openClip() error {
	for i := 0; i < 20; i++ {
		if r, _, _ := pOpen.Call(0); r != 0 {
			return nil
		}
		time.Sleep(5 * time.Millisecond)
	}
	return errors.New("The clipboard is busy")
}

func getClip() (string, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := openClip(); err != nil {
		return "", err
	}
	defer pClose.Call()
	h, _, _ := pGet.Call(unicodeText)
	if h == 0 {
		return "", nil
	}
	n, _, _ := pSize.Call(h)
	p, _, _ := pLock.Call(h)
	if p == 0 || n < 2 {
		return "", nil
	}
	defer pUnlock.Call(h)
	b := make([]uint16, n/2)
	pMove.Call(uintptr(unsafe.Pointer(&b[0])), p, uintptr(len(b)*2))
	return windows.UTF16ToString(b), nil
}

func setClip(s string) error {
	u, err := windows.UTF16FromString(s)
	if err != nil {
		return err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := openClip(); err != nil {
		return err
	}
	defer pClose.Call()
	pEmpty.Call()
	h, _, _ := pAlloc.Call(2, uintptr(len(u)*2)) // moveable
	if h == 0 {
		return errors.New("Out of memory")
	}
	p, _, _ := pLock.Call(h)
	pMove.Call(p, uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)*2))
	pUnlock.Call(h)
	if r, _, _ := pSet.Call(unicodeText, h); r == 0 {
		pFree.Call(h)
		return errors.New("Could not copy")
	}
	return nil
}

func box(hwnd uintptr, text string, flags uintptr) uintptr {
	t, _ := windows.UTF16PtrFromString(text)
	c, _ := windows.UTF16PtrFromString("Panes")
	r, _, _ := pBox.Call(hwnd, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(c)), flags)
	return r
}

// askBeforeClose stops the window from closing until ok says yes.
func askBeforeClose(hwnd uintptr, ok func() bool) {
	var old uintptr
	brush, _, _ := windows.NewLazySystemDLL("gdi32.dll").NewProc("CreateSolidBrush").Call(0x110e0d)
	fill, area := user32.NewProc("FillRect"), user32.NewProc("GetClientRect")
	cb := syscall.NewCallback(func(h, msg, w, l uintptr) uintptr {
		if msg == 0x0014 { // WM_ERASEBKGND: dark, so resizing does not flash white
			var r rect
			area.Call(h, uintptr(unsafe.Pointer(&r)))
			fill.Call(w, uintptr(unsafe.Pointer(&r)), brush)
			return 1
		}
		if msg == 0x0010 && !ok() { // WM_CLOSE
			return 0
		}
		r, _, _ := pCall.Call(old, h, msg, w, l)
		return r
	})
	index := -4 // GWLP_WNDPROC
	old, _, _ = pSetLong.Call(hwnd, uintptr(index), cb)
}

func winBuild() int { return int(windows.RtlGetVersion().BuildNumber) }

type rect struct{ L, T, R, B int32 }

// dressWindow makes the Windows frame match the page and picks a sensible size for this screen.
func dressWindow(hwnd uintptr) {
	dwm := windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")
	set := func(attr uintptr, v uint32) {
		if dwm.Find() == nil {
			dwm.Call(hwnd, attr, uintptr(unsafe.Pointer(&v)), 4)
		}
	}
	set(20, 1)        // dark frame
	set(35, 0x110e0d) // title bar in the page's colour (Windows 11)
	set(34, 0x2a2522) // border
	set(36, 0xb3a7a2) // title text
	inst, _, _ := kernel32.NewProc("GetModuleHandleW").Call(0)
	load, send, metric := user32.NewProc("LoadImageW"), user32.NewProc("SendMessageW"), user32.NewProc("GetSystemMetrics")
	for i, m := range []uintptr{49, 11} { // small, big
		n, _, _ := metric.Call(m)
		if ic, _, _ := load.Call(inst, 32512, 1, n, n, 0); ic != 0 {
			send.Call(hwnd, 0x80, uintptr(i), ic)
		}
	}
	scale := 1.0
	if p := user32.NewProc("GetDpiForWindow"); p.Find() == nil {
		if d, _, _ := p.Call(hwnd); d > 0 {
			scale = float64(d) / 96
		}
	}
	var wa rect
	user32.NewProc("SystemParametersInfoW").Call(0x30, 0, uintptr(unsafe.Pointer(&wa)), 0)
	sw, sh := float64(wa.R-wa.L), float64(wa.B-wa.T)
	if sw > 200 && sh > 200 {
		ww, hh := min(1320*scale, sw*.94), min(840*scale, sh*.94)
		user32.NewProc("SetWindowPos").Call(hwnd, 0, uintptr(int(float64(wa.L)+(sw-ww)/2)), uintptr(int(float64(wa.T)+(sh-hh)/2)), uintptr(int(ww)), uintptr(int(hh)), 0x4)
	}
}
