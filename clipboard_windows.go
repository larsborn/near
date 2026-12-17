//go:build windows

package main

import (
	"encoding/binary"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	openClipboard    = user32.NewProc("OpenClipboard")
	closeClipboard   = user32.NewProc("CloseClipboard")
	emptyClipboard   = user32.NewProc("EmptyClipboard")
	getClipboardData = user32.NewProc("GetClipboardData")
	setClipboardData = user32.NewProc("SetClipboardData")
	kernel32         = windows.NewLazySystemDLL("kernel32.dll")
	globalAlloc      = kernel32.NewProc("GlobalAlloc")
	globalFree       = kernel32.NewProc("GlobalFree")
	globalLock       = kernel32.NewProc("GlobalLock")
	globalUnlock     = kernel32.NewProc("GlobalUnlock")
)

const (
	cfUnicodeText = 13
	gmemMoveable  = 0x0002
)

// writeClipboard puts text on the system clipboard as UTF-16, and reports
// whether it got there. The helper programs are no use here: clip.exe
// decodes its input in the console's OEM code page, which turns "ö" into
// two characters of rubbish.
func writeClipboard(text string) bool {
	u, err := windows.UTF16FromString(text) // includes the terminating NUL
	if err != nil {
		return false
	}
	if !openClipboardWaiting() {
		return false
	}
	defer closeClipboard.Call()
	emptyClipboard.Call()
	h, _, _ := globalAlloc.Call(gmemMoveable, uintptr(len(u)*2))
	if h == 0 {
		return false
	}
	p, _, _ := globalLock.Call(h)
	if p == 0 {
		globalFree.Call(h)
		return false
	}
	// The lock returns a plain address; go through &p so vet does not
	// mistake it for a Go pointer stored in a uintptr.
	copy(unsafe.Slice((*uint16)(*(*unsafe.Pointer)(unsafe.Pointer(&p))), len(u)), u)
	globalUnlock.Call(h)
	if r, _, _ := setClipboardData.Call(cfUnicodeText, h); r == 0 {
		globalFree.Call(h) // still ours when SetClipboardData failed
		return false
	}
	return true // the system owns the memory now
}

// openClipboardWaiting opens the clipboard, retrying briefly: only one
// process may hold it at a time and clipboard managers take it often.
func openClipboardWaiting() bool {
	for i := 0; i < 10; i++ {
		if r, _, _ := openClipboard.Call(0); r != 0 {
			return true
		}
		time.Sleep(10 * time.Millisecond)
	}
	return false
}

var (
	dragQueryFile              = shell32.NewProc("DragQueryFileW")
	registerClipboardFormat    = user32.NewProc("RegisterClipboardFormatW")
	getClipboardSequenceNumber = user32.NewProc("GetClipboardSequenceNumber")
	globalSize                 = kernel32.NewProc("GlobalSize")
)

const (
	cfHDrop        = 15
	dropEffectMove = 2
)

// readClipboardFiles returns the files on the clipboard (CF_HDROP), if
// there are any. Explorer marks a Cut with the registered format
// "Preferred DropEffect" holding DROPEFFECT_MOVE; a Copy holds
// DROPEFFECT_COPY|DROPEFFECT_LINK, and a program that sets no effect at
// all means a copy too.
func readClipboardFiles() (clipFiles, bool) {
	if !openClipboardWaiting() {
		return clipFiles{}, false
	}
	defer closeClipboard.Call()
	h, _, _ := getClipboardData.Call(cfHDrop)
	if h == 0 {
		return clipFiles{}, false
	}
	var cf clipFiles
	n, _, _ := dragQueryFile.Call(h, 0xFFFFFFFF, 0, 0)
	for i := uintptr(0); i < n; i++ {
		size, _, _ := dragQueryFile.Call(h, i, 0, 0) // characters, without the NUL
		if size == 0 {
			continue
		}
		buf := make([]uint16, size+1)
		got, _, _ := dragQueryFile.Call(h, i, uintptr(unsafe.Pointer(&buf[0])), size+1)
		if got == 0 {
			continue
		}
		cf.paths = append(cf.paths, windows.UTF16ToString(buf[:got]))
	}
	if len(cf.paths) == 0 {
		return clipFiles{}, false
	}
	if f := preferredDropEffect(); f != 0 {
		if eff, ok := clipboardDWORD(f); ok {
			cf.move = eff&dropEffectMove != 0 && eff&1 == 0 // MOVE without COPY
		}
	}
	cf.seq, _, _ = getClipboardSequenceNumber.Call()
	return cf, true
}

// preferredDropEffect returns the id of the clipboard format
// "Preferred DropEffect", 0 if it cannot be had.
func preferredDropEffect() uintptr {
	name, _ := windows.UTF16PtrFromString("Preferred DropEffect")
	f, _, _ := registerClipboardFormat.Call(uintptr(unsafe.Pointer(name)))
	return f
}

// clipboardDWORD reads a 4-byte value in format f from the open clipboard.
func clipboardDWORD(f uintptr) (uint32, bool) {
	h, _, _ := getClipboardData.Call(f)
	if h == 0 {
		return 0, false
	}
	if size, _, _ := globalSize.Call(h); size < 4 {
		return 0, false
	}
	p, _, _ := globalLock.Call(h)
	if p == 0 {
		return 0, false
	}
	defer globalUnlock.Call(h)
	return *(*uint32)(*(*unsafe.Pointer)(unsafe.Pointer(&p))), true
}

// writeClipboardFiles puts files on the clipboard the way Explorer's Copy
// (move false) or Cut (move true) does, for pasting in Explorer or any
// program that takes files: CF_HDROP, a DROPFILES header followed by the
// NUL-separated UTF-16 paths and one more NUL, and "Preferred DropEffect".
// It reports whether both got there.
func writeClipboardFiles(paths []string, move bool) bool {
	if len(paths) == 0 {
		return false
	}
	const header = 20 // DROPFILES: pFiles, pt.x, pt.y, fNC, fWide
	var names []uint16
	for _, p := range paths {
		u, err := windows.UTF16FromString(p) // with its NUL
		if err != nil {
			return false
		}
		names = append(names, u...)
	}
	names = append(names, 0)
	drop := make([]byte, header+2*len(names))
	binary.LittleEndian.PutUint32(drop[0:], header)
	binary.LittleEndian.PutUint32(drop[16:], 1) // wide names
	for i, c := range names {
		binary.LittleEndian.PutUint16(drop[header+2*i:], c)
	}
	effect := uint32(5) // DROPEFFECT_COPY | DROPEFFECT_LINK, as Explorer's Copy
	if move {
		effect = dropEffectMove
	}
	eff := binary.LittleEndian.AppendUint32(nil, effect)
	f := preferredDropEffect()
	if f == 0 {
		return false
	}
	if !openClipboardWaiting() {
		return false
	}
	defer closeClipboard.Call()
	emptyClipboard.Call()
	return setClipboardBytes(cfHDrop, drop) && setClipboardBytes(f, eff)
}

// setClipboardBytes hands data in format f to the open clipboard.
func setClipboardBytes(f uintptr, data []byte) bool {
	h, _, _ := globalAlloc.Call(gmemMoveable, uintptr(len(data)))
	if h == 0 {
		return false
	}
	p, _, _ := globalLock.Call(h)
	if p == 0 {
		globalFree.Call(h)
		return false
	}
	copy(unsafe.Slice((*byte)(*(*unsafe.Pointer)(unsafe.Pointer(&p))), len(data)), data)
	globalUnlock.Call(h)
	if r, _, _ := setClipboardData.Call(f, h); r == 0 {
		globalFree.Call(h) // still ours when SetClipboardData failed
		return false
	}
	return true // the system owns the memory now
}

// emptyClipboardIfUnchanged empties the clipboard after the files of a Cut
// were moved, as Explorer does: they are no longer where it says. Nothing
// happens when something else was put on the clipboard since it was read.
func emptyClipboardIfUnchanged(seq uintptr) {
	if now, _, _ := getClipboardSequenceNumber.Call(); now != seq {
		return
	}
	if !openClipboardWaiting() {
		return
	}
	defer closeClipboard.Call()
	emptyClipboard.Call()
}

// readClipboard returns the system clipboard's text, if it holds any.
func readClipboard() (string, bool) {
	if !openClipboardWaiting() {
		return "", false
	}
	defer closeClipboard.Call()
	h, _, _ := getClipboardData.Call(cfUnicodeText)
	if h == 0 {
		return "", false
	}
	p, _, _ := globalLock.Call(h)
	if p == 0 {
		return "", false
	}
	defer globalUnlock.Call(h)
	// The lock returns a plain address; go through &p so vet does not
	// mistake it for a Go pointer stored in a uintptr.
	base := *(*unsafe.Pointer)(unsafe.Pointer(&p))
	var u []uint16
	for i := 0; ; i++ {
		c := *(*uint16)(unsafe.Add(base, i*2))
		if c == 0 {
			break
		}
		u = append(u, c)
	}
	return string(utf16.Decode(u)), true
}
