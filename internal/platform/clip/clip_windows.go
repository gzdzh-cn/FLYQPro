package clip

import (
	"errors"
	"golang.org/x/sys/windows"
	"runtime"
	"time"
	"unsafe"
)

var (
	user      = windows.NewLazySystemDLL("user32.dll")
	kernel    = windows.NewLazySystemDLL("kernel32.dll")
	dragQuery = windows.NewLazySystemDLL("shell32.dll").NewProc("DragQueryFileW")
	lock      = kernel.NewProc("GlobalLock")
	unlock    = kernel.NewProc("GlobalUnlock")
	busy      = errors.New("系统剪贴板正忙，请重试")
)

func open() (func(), error) {
	runtime.LockOSThread()
	// Use a real owner window: EmptyClipboard with a NULL owner breaks SetClipboardData.
	class, _ := windows.UTF16PtrFromString("STATIC")
	hwnd, _, _ := user.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(class)), 0, 0, 0, 0, 0, 0, ^uintptr(2), 0, 0, 0)
	done := func() {
		if hwnd != 0 {
			user.NewProc("DestroyWindow").Call(hwnd)
		}
		runtime.UnlockOSThread()
	}
	if hwnd != 0 {
		for i := 0; i < 6; i++ {
			ok, _, _ := user.NewProc("OpenClipboard").Call(hwnd)
			if ok != 0 {
				return func() { user.NewProc("CloseClipboard").Call(); done() }, nil
			}
			time.Sleep(12 * time.Millisecond)
		}
	}
	done()
	return nil, busy
}
func pngID() uintptr {
	name, _ := windows.UTF16PtrFromString("PNG")
	id, _, _ := user.NewProc("RegisterClipboardFormatW").Call(uintptr(unsafe.Pointer(name)))
	return id
}
func put(id uintptr, b []byte) bool {
	if id == 0 {
		return false
	}
	h, _, _ := kernel.NewProc("GlobalAlloc").Call(0x42, uintptr(len(b)))
	if h == 0 {
		return false
	}
	p, _, _ := lock.Call(h)
	if p != 0 {
		copy(unsafe.Slice((*byte)(unsafe.Pointer(p)), len(b)), b)
		unlock.Call(h)
		if ok, _, _ := user.NewProc("SetClipboardData").Call(id, h); ok != 0 {
			return true
		}
	}
	kernel.NewProc("GlobalFree").Call(h)
	return false
}
func Write(b []byte) error {
	im, _, err := Decode(b)
	if err != nil {
		return err
	}
	bitmap := dib(im)
	close, err := open()
	if err != nil {
		return err
	}
	defer close()
	if ok, _, _ := user.NewProc("EmptyClipboard").Call(); ok == 0 {
		return busy
	}
	ok := put(pngID(), b)
	if !put(17, bitmap) && !ok {
		return busy
	}
	return nil
}
func Read() ([]string, []byte, error) {
	close, err := open()
	if err != nil {
		return nil, nil, err
	}
	paths, data, format, err := snapshot()
	close()
	if err == nil && (format == 17 || format == 8) {
		data, err = readDIB(data)
	}
	return paths, data, err
}
func snapshot() ([]string, []byte, uintptr, error) {
	get := user.NewProc("GetClipboardData")
	if h, _, _ := get.Call(15); h != 0 {
		count, _, _ := dragQuery.Call(h, 0xffffffff, 0, 0)
		var paths []string
		for i := uintptr(0); i < count && i < 1024; i++ {
			n, _, _ := dragQuery.Call(h, i, 0, 0)
			if n == 0 || n > 32767 {
				continue
			}
			buf := make([]uint16, n+1)
			dragQuery.Call(h, i, uintptr(unsafe.Pointer(&buf[0])), n+1)
			paths = append(paths, windows.UTF16ToString(buf))
		}
		return paths, nil, 15, nil
	}
	for _, format := range []uintptr{pngID(), 17, 8} {
		if format == 0 {
			continue
		}
		h, _, _ := get.Call(format)
		if h == 0 {
			continue
		}
		n, _, _ := kernel.NewProc("GlobalSize").Call(h)
		if n == 0 || n > MaxBytes {
			return nil, nil, 0, invalid
		}
		p, _, _ := lock.Call(h)
		if p == 0 {
			continue
		}
		b := append([]byte(nil), unsafe.Slice((*byte)(unsafe.Pointer(p)), int(n))...)
		unlock.Call(h)
		return nil, b, format, nil
	}
	return nil, nil, 0, nil
}

func WriteText(text string) error {
	chars, err := windows.UTF16FromString(text)
	if err != nil {
		return err
	}
	close, err := open()
	if err != nil {
		return err
	}
	defer close()
	if ok, _, _ := user.NewProc("EmptyClipboard").Call(); ok == 0 {
		return busy
	}
	if !put(13, unsafe.Slice((*byte)(unsafe.Pointer(&chars[0])), 2*len(chars))) {
		return busy
	}
	return nil
}
