//go:build windows

package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Shell calls run on one thread of their own, whichever goroutine asks,
// a call made from that thread does not wait for itself, and a panic
// comes back to the caller.
func TestShellThread(t *testing.T) {
	var first, second uint32
	onShellThread(func() { first = windows.GetCurrentThreadId() })
	onShellThread(func() {
		second = windows.GetCurrentThreadId()
		onShellThread(func() {}) // would deadlock if it queued
	})
	if first == 0 || first != second {
		t.Fatalf("calls ran on threads %d and %d, want one shell thread", first, second)
	}
	if first == windows.GetCurrentThreadId() {
		t.Fatal("the call ran on the caller's thread, not on the shell thread")
	}
	defer func() {
		if recover() != "boom" {
			t.Fatal("a panic on the shell thread should reach the caller")
		}
	}()
	onShellThread(func() { panic("boom") })
}

// "Properties" from the context menu shows its sheet. It did not while the
// menu's objects lived on a thread that never dispatched messages. This
// opens a real window, so it runs only on request: NEAR_GUI_TESTS=1.
func TestShellPropertiesShowsTheSheet(t *testing.T) {
	if os.Getenv("NEAR_GUI_TESTS") != "1" {
		t.Skip("opens a window; set NEAR_GUI_TESTS=1")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "props.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	m, err := openShellMenu(dir, []string{"props.txt"})
	if err != nil {
		t.Fatal(err)
	}
	var props *menuEntry
	for _, e := range m.Entries() {
		if !e.sep && m.verb(e) == "properties" {
			e := e
			props = &e
		}
	}
	if props == nil {
		m.Close()
		t.Fatal("the menu has no properties verb")
	}
	err = m.Invoke(*props)
	m.Close() // as the menu does: released straight after the call
	if err != nil {
		t.Fatal(err)
	}
	enum := user32.NewProc("EnumWindows")
	visible := user32.NewProc("IsWindowVisible")
	text := user32.NewProc("GetWindowTextW")
	post := user32.NewProc("PostMessageW")
	pid := windows.GetCurrentProcessId()
	found := ""
	cb := windows.NewCallback(func(h, _ uintptr) uintptr {
		var p uint32
		getWindowThreadProcessId.Call(h, uintptr(unsafe.Pointer(&p)))
		if v, _, _ := visible.Call(h); p == pid && v != 0 {
			buf := make([]uint16, 256)
			text.Call(h, uintptr(unsafe.Pointer(&buf[0])), 256)
			found = windows.UTF16ToString(buf)
			post.Call(h, 0x0010, 0, 0) // WM_CLOSE
		}
		return 1
	})
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		enum.Call(cb, 0)
		if found != "" {
			t.Logf("sheet: %q", found)
			return
		}
	}
	t.Fatal("no Properties window within 10 s")
}
