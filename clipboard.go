package main

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// setClipboard stores text in NEAR's own clipboard and pushes it to the
// system clipboard through the terminal (OSC 52) and, where one exists, a
// native helper program.
func (a *App) setClipboard(text string) {
	a.clipboard = text
	a.screen.SetClipboard([]byte(text))
	if writeClipboard(text) { // native and exact, including non-ASCII
		return
	}
	if cmd := clipboardWriter(); cmd != nil {
		cmd.Stdin = strings.NewReader(text)
		go func() { _ = cmd.Run() }()
	}
}

// clipboardWriter returns a command that copies stdin to the system
// clipboard, or nil if none is available.
func clipboardWriter() *exec.Cmd {
	var candidates [][]string
	switch runtime.GOOS {
	case "windows":
		// No helper: writeClipboard uses the API. clip.exe would decode
		// stdin in the console's OEM code page and mangle anything but ASCII.
		return nil
	case "darwin":
		candidates = [][]string{{"pbcopy"}}
	default:
		candidates = [][]string{{"wl-copy"}, {"xclip", "-selection", "clipboard"}, {"xsel", "--clipboard", "--input"}}
	}
	for _, c := range candidates {
		if p, err := exec.LookPath(c[0]); err == nil {
			return exec.Command(p, c[1:]...)
		}
	}
	return nil
}

// pasteText returns what Ctrl+V should insert: the system clipboard when it
// can be read and holds text, otherwise NEAR's own clipboard.
func (a *App) pasteText() string {
	if a.readClip != nil {
		if s, ok := a.readClip(); ok && s != "" {
			return s
		}
	}
	return a.clipboard
}

// clipFiles is what a file manager's Copy or Cut (Explorer's) put on the
// system clipboard.
type clipFiles struct {
	paths []string
	move  bool    // Cut: the files are to be moved, and the clipboard emptied after
	seq   uintptr // the clipboard's sequence number when it was read
}

// pasteFiles is Ctrl+V on the panels: files copied in Explorer are copied
// into the active panel's directory, files cut there are moved, through
// the transfer queue like F5 and F6 (progress box, "Destination exists").
// After a move the clipboard is emptied, as Explorer does. It reports
// whether the clipboard held files; when it did not, Ctrl+V pastes text.
func (a *App) pasteFiles() bool {
	if a.readClipFiles == nil {
		return false
	}
	cf, ok := a.readClipFiles()
	if !ok {
		return false
	}
	if a.inArchive("pasting files") {
		return true
	}
	dst := a.tab().Path
	var srcs []transferSrc
	var here []string
	for _, p := range cf.paths {
		if sameFile(filepath.Dir(p), dst) {
			here = append(here, filepath.Base(p))
			continue
		}
		srcs = append(srcs, transferSrc{path: p, name: p})
	}
	switch {
	case len(here) > 0 && !cf.move:
		// Explorer would make "name - Copy"; NEAR makes no names up.
		a.setErr(fmt.Errorf("%s is already in this directory; nothing was pasted (Shift+F5 copies to a new name)", here[0]))
		return true
	case len(srcs) == 0:
		a.setStatus("The cut files are already in this directory")
		return true
	}
	a.transferPaths(srcs, dst, cf.move, copyOptions{Policy: "Ask", KeepTimes: true}, func(t *transfer) {
		if cf.move {
			t.after = func(err error) {
				if err == nil && a.emptyClip != nil {
					a.emptyClip(cf.seq)
				}
			}
		}
	})
	return true
}

// filesToClipboard is Ctrl+C / Ctrl+X on the panels: the selected entries
// (or the one under the cursor) are put on the system clipboard as files,
// as Explorer's Copy or Cut does, to be pasted in Explorer — which moves
// them after a Cut — or back in NEAR with Ctrl+V.
func (a *App) filesToClipboard(cut bool) {
	what := "copying"
	if cut {
		what = "cutting"
	}
	if a.inArchive(what + " to the clipboard") {
		return
	}
	t := a.tab()
	targets := t.Targets()
	if len(targets) == 0 {
		return
	}
	paths := make([]string, len(targets))
	for i, e := range targets {
		paths[i] = filepath.Join(t.Path, e.Name)
	}
	if a.writeClipFiles == nil || !a.writeClipFiles(paths, cut) {
		if runtime.GOOS != "windows" {
			a.setErr(fmt.Errorf("files can be put on the clipboard only on Windows so far"))
		} else {
			a.setErr(fmt.Errorf("the clipboard could not be written"))
		}
		return
	}
	n, it := plural(len(paths), "entry"), "them"
	if len(paths) == 1 {
		n, it = filepath.Base(paths[0]), "it"
	}
	if cut {
		a.setStatus(n + " cut to the clipboard: pasting moves " + it)
	} else {
		a.setStatus(n + " copied to the clipboard")
	}
}

// firstLine returns text up to the first line break, without a carriage
// return, for pasting into single-line inputs.
func firstLine(s string) string {
	s = strings.SplitN(s, "\n", 2)[0]
	return strings.TrimRight(s, "\r")
}
