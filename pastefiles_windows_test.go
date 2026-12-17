package main

import (
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"unicode/utf16"
	"unsafe"
)

// putClipboardFiles puts paths on the clipboard the way Explorer does:
// CF_HDROP (a DROPFILES header and a double-NUL-terminated list of
// UTF-16 names) and "Preferred DropEffect".
func putClipboardFiles(t *testing.T, paths []string, effect uint32) {
	t.Helper()
	var names []uint16
	for _, p := range paths {
		names = append(names, utf16.Encode([]rune(p))...)
		names = append(names, 0)
	}
	names = append(names, 0)
	data := make([]byte, 20, 20+2*len(names))
	binary.LittleEndian.PutUint32(data[0:], 20) // pFiles: the names follow the header
	binary.LittleEndian.PutUint32(data[16:], 1) // fWide
	for _, c := range names {
		data = binary.LittleEndian.AppendUint16(data, c)
	}
	eff := binary.LittleEndian.AppendUint32(nil, effect)

	if !openClipboardWaiting() {
		t.Fatal("cannot open the clipboard")
	}
	defer closeClipboard.Call()
	emptyClipboard.Call()
	for _, f := range []struct {
		id   uintptr
		data []byte
	}{{cfHDrop, data}, {preferredDropEffect(), eff}} {
		h, _, _ := globalAlloc.Call(gmemMoveable, uintptr(len(f.data)))
		p, _, _ := globalLock.Call(h)
		copy(unsafe.Slice((*byte)(*(*unsafe.Pointer)(unsafe.Pointer(&p))), len(f.data)), f.data)
		globalUnlock.Call(h)
		if r, _, _ := setClipboardData.Call(f.id, h); r == 0 {
			globalFree.Call(h)
			t.Fatalf("SetClipboardData(%d) failed", f.id)
		}
	}
}

// Files on the clipboard are read with their names intact and Explorer's
// Copy/Cut told apart; emptying after a Cut leaves the clipboard alone when
// something else was copied meanwhile.
func TestClipboardFilesRoundTrip(t *testing.T) {
	before, had := readClipboard() // leave the user's clipboard as it was (text only)
	defer func() {
		if had {
			writeClipboard(before)
		}
	}()
	paths := []string{`C:\Temp\grüße.txt`, `D:\a dir\b`}

	putClipboardFiles(t, paths, 5) // DROPEFFECT_COPY | DROPEFFECT_LINK: Explorer's Copy
	cf, ok := readClipboardFiles()
	if !ok || len(cf.paths) != 2 || cf.paths[0] != paths[0] || cf.paths[1] != paths[1] || cf.move {
		t.Fatalf("Copy read back as %+v, %v", cf, ok)
	}

	putClipboardFiles(t, paths, dropEffectMove) // Explorer's Cut
	cf, ok = readClipboardFiles()
	if !ok || !cf.move {
		t.Fatalf("Cut read back as %+v, %v", cf, ok)
	}
	writeClipboard("copied meanwhile")
	emptyClipboardIfUnchanged(cf.seq)
	if s, ok := readClipboard(); !ok || s != "copied meanwhile" {
		t.Fatalf("a newer clipboard was emptied: %q, %v", s, ok)
	}

	putClipboardFiles(t, paths, dropEffectMove)
	cf, _ = readClipboardFiles()
	emptyClipboardIfUnchanged(cf.seq)
	if _, ok := readClipboardFiles(); ok {
		t.Fatal("the clipboard still holds the files of a pasted Cut")
	}

	if _, ok := readClipboardFiles(); ok {
		t.Fatal("files read from an empty clipboard")
	}
	writeClipboard("just text")
	if _, ok := readClipboardFiles(); ok {
		t.Fatal("files read from a clipboard holding text")
	}
}

// What NEAR's Ctrl+C / Ctrl+X write is what Explorer writes: CF_HDROP with
// the names intact, and the effect telling Copy from Cut.
func TestWriteClipboardFiles(t *testing.T) {
	before, had := readClipboard()
	defer func() {
		if had {
			writeClipboard(before)
		}
	}()
	paths := []string{`C:\Temp\grüße.txt`, `\\server\share\a dir`}
	for _, move := range []bool{false, true} {
		if !writeClipboardFiles(paths, move) {
			t.Fatalf("writeClipboardFiles(move %v) failed", move)
		}
		cf, ok := readClipboardFiles()
		if !ok || len(cf.paths) != 2 || cf.paths[0] != paths[0] || cf.paths[1] != paths[1] || cf.move != move {
			t.Fatalf("move %v read back as %+v, %v", move, cf, ok)
		}
		if !openClipboardWaiting() {
			t.Fatal("cannot open the clipboard")
		}
		eff, ok := clipboardDWORD(preferredDropEffect())
		closeClipboard.Call()
		if want := map[bool]uint32{false: 5, true: 2}[move]; !ok || eff != want {
			t.Fatalf("Preferred DropEffect = %d, %v; want %d", eff, ok, want)
		}
	}
}

// A Cut published the way Explorer publishes it — an OLE data object on
// the clipboard of another process, rendered only when asked for — is
// moved by Ctrl+V, and the clipboard is emptied. Explorer's own Cut verb
// does nothing outside an Explorer window, so a .NET DataObject in
// PowerShell stands in for it. Starts PowerShell, so it runs only with
// NEAR_GUI_TESTS=1.
func TestPasteAfterACutInAnotherProcess(t *testing.T) {
	if os.Getenv("NEAR_GUI_TESTS") != "1" {
		t.Skip("starts PowerShell to own the clipboard; set NEAR_GUI_TESTS=1")
	}
	before, had := readClipboard()
	defer func() {
		if had {
			writeClipboard(before)
		}
	}()
	src := filepath.Join(t.TempDir(), "cutme.txt")
	if err := os.WriteFile(src, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	script := `Add-Type -AssemblyName System.Windows.Forms
$d = New-Object Windows.Forms.DataObject
$l = New-Object System.Collections.Specialized.StringCollection
[void]$l.Add($env:NEAR_CUT)
$d.SetFileDropList($l)
$d.SetData('Preferred DropEffect', (New-Object IO.MemoryStream(,[byte[]](2,0,0,0))))
[Windows.Forms.Clipboard]::SetDataObject($d, $false)
Start-Sleep -Seconds 30`
	ps := exec.Command("powershell.exe", "-NoProfile", "-STA", "-Command", script)
	ps.Env = append(os.Environ(), "NEAR_CUT="+src)
	if err := ps.Start(); err != nil {
		t.Skip("no PowerShell:", err)
	}
	defer func() { ps.Process.Kill(); ps.Wait() }()
	waitFor(t, "PowerShell to put the cut on the clipboard", func() bool {
		cf, ok := readClipboardFiles()
		return ok && cf.move && len(cf.paths) == 1 && cf.paths[0] == src
	})

	a, data := testApp(t)
	a.readClipFiles, a.emptyClip = readClipboardFiles, emptyClipboardIfUnchanged
	key(a, "Ctrl+V")
	waitTransfers(t, a)
	if _, err := os.Stat(filepath.Join(data, "cutme.txt")); err != nil {
		t.Fatalf("the cut file did not arrive: %v (status %q)", err, a.status)
	}
	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Errorf("the cut file is still where it was: %v", err)
	}
	if _, ok := readClipboardFiles(); ok {
		t.Error("the clipboard still holds the moved file")
	}
}
