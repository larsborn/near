//go:build windows

package main

import (
	"syscall"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/sys/windows"
)

var (
	procGetConsoleWindow = kernel32.NewProc("GetConsoleWindow")
	procAllocConsole     = kernel32.NewProc("AllocConsole")
	procSetConsoleMode   = kernel32.NewProc("SetConsoleMode")
	procGetOEMCP         = kernel32.NewProc("GetOEMCP")
)

// Console input mode flags as tcell's Windows backend sets them.
const (
	conModeWindowInput  = 0x0008
	conModeExtendedFlag = 0x0080
	conModeVTInput      = 0x0200
)

// restoreConsoleInput puts the console's input mode back to what tcell
// expects. A program that shared the console (anything run from the
// command line) may have switched it to line or processed input, after
// which keys only arrive on Enter and Ctrl+C becomes a control event.
// tcell runs the console in virtual-terminal input mode (0x288, measured
// on a live instance); the mouse comes through VT sequences, so the mouse
// flag is not part of it.
func restoreConsoleInput() {
	h, err := syscall.Open("CONIN$", syscall.O_RDWR, 0)
	if err != nil {
		return
	}
	defer syscall.Close(h)
	_, _, _ = procSetConsoleMode.Call(uintptr(h), uintptr(conModeVTInput|conModeWindowInput|conModeExtendedFlag))
}

// ensureConsole gives NEAR a console when it was started without one.
// GUI launchers (Keykoff, Explorer shortcuts with "detached" flags, task
// schedulers) create console programs without a console; tcell then cannot
// open CONIN$/CONOUT$ and NEAR would exit before showing anything.
func ensureConsole() {
	if r, _, _ := procGetConsoleWindow.Call(); r != 0 {
		return
	}
	_, _, _ = procAllocConsole.Call()
}

// decodeConsoleOutput turns what a console program wrote into UTF-8.
// Programs that write UTF-8 themselves (git, most modern tools) pass
// through. The rest — cmd's own commands first of all: dir, type, echo —
// write in the console's output code page, 437 or 850 on Western systems,
// where an umlaut is one byte that is no valid UTF-8 at all.
func decodeConsoleOutput(b []byte) []byte {
	if utf8Text(b) {
		return b
	}
	cp, err := windows.GetConsoleOutputCP()
	if err != nil || cp == 0 {
		// No console to ask: the system's OEM code page is what a console
		// would start with.
		r, _, _ := procGetOEMCP.Call()
		cp = uint32(r)
	}
	if cp == 0 || cp == cpUTF8 {
		return b
	}
	return decodeCodePage(b, cp)
}

const cpUTF8 = 65001

// newConsoleDecoder returns decodeConsoleOutput for a stream of reads, and
// a function that gives up what is still held back when the stream ends.
// A read can end in the middle of a UTF-8 character. Its first bytes are
// kept and judged together with the rest: looked at one read at a time,
// the read that began with the rest of the character was no valid UTF-8
// and went through the code page whole, umlauts and all.
func newConsoleDecoder() (decode func([]byte) []byte, rest func() []byte) {
	var held []byte
	decode = func(b []byte) []byte {
		if len(held) > 0 {
			b = append(held, b...)
			held = nil
		}
		cut := 0
		for n := 1; n < utf8.UTFMax && n <= len(b); n++ {
			tail := b[len(b)-n:]
			if utf8.RuneStart(tail[0]) {
				if tail[0] >= 0xC2 && !utf8.FullRune(tail) {
					cut = n
				}
				break
			}
		}
		if body := b[:len(b)-cut]; utf8.Valid(body) {
			held = append([]byte(nil), b[len(b)-cut:]...)
			return body
		}
		return decodeConsoleOutput(b)
	}
	rest = func() []byte {
		b := held
		held = nil
		return decodeConsoleOutput(b)
	}
	return decode, rest
}

// utf8Text reports whether b is UTF-8, allowing for a last character whose
// remaining bytes arrive with the next read.
func utf8Text(b []byte) bool {
	if utf8.Valid(b) {
		return true
	}
	for cut := 1; cut < utf8.UTFMax && cut <= len(b); cut++ {
		tail := b[len(b)-cut:]
		if utf8.RuneStart(tail[0]) {
			return !utf8.FullRune(tail) && utf8.Valid(b[:len(b)-cut])
		}
	}
	return false
}

// decodeCodePage converts bytes in a Windows code page to UTF-8.
func decodeCodePage(b []byte, cp uint32) []byte {
	if len(b) == 0 {
		return b
	}
	n, err := windows.MultiByteToWideChar(cp, 0, &b[0], int32(len(b)), nil, 0)
	if err != nil || n <= 0 {
		return b
	}
	w := make([]uint16, n)
	if _, err := windows.MultiByteToWideChar(cp, 0, &b[0], int32(len(b)), &w[0], n); err != nil {
		return b
	}
	return []byte(string(utf16.Decode(w)))
}
