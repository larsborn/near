package main

// Regression tests for the command line, console and key routing findings
// of the review of 2026-12-02.

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
)

// A file name is text, not template: a name that contains a placeholder is
// not expanded once it stands, quoted, on the command line.
func TestPlaceholdersAreNotExpandedInsideNames(t *testing.T) {
	a, data := testApp(t)
	name := "{file}&calc.exe"
	if err := os.WriteFile(filepath.Join(data, name), []byte("x"), 0o644); err != nil {
		t.Skip(err)
	}
	a.reloadAll()
	a.tab().SetCursorOn(name)
	a.insertIntoCmd(name)
	line := "type " + strings.TrimSpace(a.cmd.String())
	if got := a.expandPlaceholders(line); got != line {
		t.Fatalf("the name was expanded:\n shown: %s\n   run: %s", line, got)
	}
	// Outside quotes the placeholders work as before, also next to a name.
	got := a.expandPlaceholders("echo {name} " + shQuote(name) + " {ext}")
	want := "echo " + shQuote("{file}&calc") + " " + shQuote(name) + " " + shQuote("exe")
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

// Apply command and menu templates are expanded in one pass: what a FAR
// symbol puts in is not read again for NEAR's placeholders.
func TestTemplateSymbolsAreNotExpandedTwice(t *testing.T) {
	a, data := testApp(t)
	name := "{dir}.txt"
	if err := os.WriteFile(filepath.Join(data, name), []byte("x"), 0o644); err != nil {
		t.Skip(err)
	}
	a.reloadAll()
	a.tab().SetCursorOn(name)
	e := *a.tab().Current()
	got := a.expandTemplate(`echo "!.!" !& {ext} !!`, e, &e, "", shQuote(name))
	want := `echo "` + name + `" ` + shQuote(name) + ` ` + shQuote("txt") + ` !`
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

func TestNamesAreQuotedUnlessKnownHarmless(t *testing.T) {
	for _, s := range []string{"a`b", "a\nb", "a%b", "a^b", "a,b", "a;b", "a=b", "a#b", "a!b", "-rf", "~x", "a b", "", "a$b", "a(b)"} {
		if !needsQuoting(s) {
			t.Errorf("%q is not quoted", s)
		}
	}
	for _, s := range []string{"file.txt", "Größe-2_final.tar.gz", "a/b", "x@y+z", "日本語.md", "RUNNER~1"} {
		if needsQuoting(s) {
			t.Errorf("%q is quoted", s)
		}
	}
	if runtime.GOOS == "windows" {
		if got := shQuote(`C:\`); got != `"C:\\"` {
			t.Errorf("drive root quoted as %s", got)
		}
		if got := shQuote(`C:\a b`); got != `"C:\a b"` {
			t.Errorf("plain path quoted as %s", got)
		}
	}
}

// Ctrl+U with one panel hidden leaves the visible panel the active one.
func TestSwapPanelsWithOneHidden(t *testing.T) {
	a, _ := testApp(t)
	left := a.panels[0]
	a.togglePanel(1)
	a.doAction("swap_panels")
	if a.hidden[a.active] {
		t.Fatalf("the active panel %d is the hidden one (hidden=%v)", a.active, a.hidden)
	}
	if a.panels[1] != left {
		t.Fatal("the panels were not swapped")
	}
}

// In the console view nothing reaches the panels that are not on screen.
func TestConsoleViewKeysDoNotReachThePanels(t *testing.T) {
	a, data := testApp(t)
	if err := a.navigate(a.tab(), filepath.Join(data, "alpha"), ""); err != nil {
		t.Fatal(err)
	}
	a.hideAll = true
	tab := a.tab()
	for _, k := range []string{"Esc", "F3", "F4", "F5", "F6", "F7", "F8", "Insert", "Ctrl+A", "Down", "Alt+F6"} {
		key(a, k)
		if len(a.dialogs) != 0 {
			t.Fatalf("%s opened %T for a panel that is not shown", k, a.top())
		}
	}
	if tab.Path != filepath.Join(data, "alpha") || len(tab.Selected) != 0 || tab.Cursor != 0 {
		t.Fatalf("the hidden panel moved: path=%s selected=%d cursor=%d", tab.Path, len(tab.Selected), tab.Cursor)
	}
	// A character bound to a panel action is simply typed.
	typeText(a, "+x")
	if a.cmd.String() != "+x" || len(a.dialogs) != 0 {
		t.Fatalf("cmd=%q dialogs=%d", a.cmd.String(), len(a.dialogs))
	}
	a.cmd.Set("")
	// Alt+letter does not start a quick search there.
	a.handleEvent(tcell.NewEventKey(tcell.KeyRune, 'f', tcell.ModAlt))
	if a.qsActive {
		t.Fatal("a quick search started in a hidden panel")
	}
	// What is not about a panel still works.
	key(a, "F1")
	if len(a.dialogs) == 0 {
		t.Fatal("F1 does nothing in the console view")
	}
}

// A queued command that cannot be started does not hold up the ones
// behind it.
func TestQueueGoesOnAfterACommandThatCannotStart(t *testing.T) {
	a, data := testApp(t)
	out := filepath.Join(data, "ran.txt")
	gone := filepath.Join(data, "no-such-dir")
	a.cmdQueue = append(a.cmdQueue,
		queuedCommand{line: "echo one", cwd: gone},
		queuedCommand{line: "echo two > ran.txt", cwd: data})
	a.startQueued()
	if a.running == nil {
		t.Fatalf("the second command was not started; queue=%d", len(a.cmdQueue))
	}
	waitFor(t, "the queued command", func() bool {
		pump(a)
		return a.running == nil
	})
	if _, err := os.Stat(out); err != nil {
		t.Fatalf("the command behind the failed one did not run: %v", err)
	}
}

// postSurely delivers also when the queue was full at the time.
func TestDoneEventsWaitForRoom(t *testing.T) {
	a, _ := testApp(t)
	for a.screen.PostEvent(tcell.NewEventInterrupt(nil)) == nil {
	}
	ev := &EventCommandDone{err: errors.New("marker")}
	postSurely(a.screen, ev)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if got := a.screen.PollEvent(); got == tcell.Event(ev) {
			return
		}
	}
	t.Fatal("the event was dropped")
}

// "cd" with more than a directory behind it is a command for the shell.
func TestCdWithACompoundCommand(t *testing.T) {
	a, data := testApp(t)
	if a.handleCd("cd alpha && echo x") {
		t.Fatal(`"cd alpha && echo x" was taken as a directory`)
	}
	if a.tab().Path != data {
		t.Fatal("the panel moved")
	}
	if err := os.Mkdir(filepath.Join(data, "R&D"), 0o755); err != nil {
		t.Fatal(err)
	}
	if !a.handleCd("cd R&D") || a.tab().Path != filepath.Join(data, "R&D") {
		t.Fatalf("a directory with & in its name: path=%s", a.tab().Path)
	}
	if runtime.GOOS == "windows" {
		if !a.handleCd("cd /d "+filepath.Join(data, "alpha")) || a.tab().Path != filepath.Join(data, "alpha") {
			t.Fatalf("cd /d: path=%s status=%q", a.tab().Path, a.status)
		}
	}
}

// Two actions on one key: the one the user's file set wins, every time.
func TestUserKeyBindingWinsOverTheDefault(t *testing.T) {
	a, _ := testApp(t)
	a.cfg.Keys["copy_path"] = []string{"F3"} // F3 is "view" by default
	a.cfg.userKeys = map[string]bool{"copy_path": true}
	for i := 0; i < 50; i++ {
		if got := buildKeymap(a.cfg)["F3"]; got != "copy_path" {
			t.Fatalf("F3 is bound to %q", got)
		}
	}
	a.cfg.Keys["zz_other"] = []string{"F3"}
	a.cfg.userKeys = nil
	first := buildKeymap(a.cfg)["F3"]
	for i := 0; i < 50; i++ {
		if got := buildKeymap(a.cfg)["F3"]; got != first {
			t.Fatalf("F3 is %q, then %q", first, got)
		}
	}
}
