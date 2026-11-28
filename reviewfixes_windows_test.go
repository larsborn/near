//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Stopping the watcher during a burst must not hang. Whoever stops it has
// stopped reading its events first, the channel fills up, and the reader
// goroutine used to block on its send for ever, with Close waiting for it.
// A burst is also what triggers a rebuild, so the index was left neither
// rebuilt nor watched.
func TestWatcherClosesWithAFullQueue(t *testing.T) {
	dir := t.TempDir()
	w := newWinWatcher()
	if err := w.Add(dir); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < cap(w.events)+2000; i++ {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("f%05d", i)), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	waitFor(t, "the event queue to fill", func() bool { return len(w.events) == cap(w.events) })
	done := make(chan struct{})
	go func() { w.Close(); close(done) }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("Close did not return with the event queue full")
	}
}

// Saving the cache may only move the journal positions forward while a
// watcher has been applying every change since they were taken. After a
// build nothing was watched during the walk, so the positions from before
// it must stand: the next catch-up replays that stretch.
func TestJournalPositionsStandWithoutAWatcher(t *testing.T) {
	dir := t.TempDir()
	ix := newIndex()
	ix.roots = []string{dir}
	ix.cacheFile = filepath.Join(t.TempDir(), "index.gob")
	ix.Build()
	vol := journalVolume(dir)
	before, ok := ix.journals[vol]
	if !ok {
		t.Skip("no change journal on " + vol)
	}
	for i := 0; i < 50; i++ { // changes nobody is watching
		os.WriteFile(filepath.Join(dir, fmt.Sprintf("late%02d", i)), nil, 0o644)
	}
	if err := ix.saveCache(); err != nil {
		t.Fatal(err)
	}
	if after := ix.journals[vol]; after.Next != before.Next {
		t.Fatalf("the journal position moved %d -> %d past changes the index never saw", before.Next, after.Next)
	}
	// The catch-up finds them, and from then on a running watcher keeps
	// the positions current.
	ix.StartWatch()
	defer ix.StopWatch()
	if _, err := ix.CatchUp(); err != nil {
		t.Fatal(err)
	}
	if ix.Count() != 50 {
		t.Errorf("after the catch-up the index holds %d names, want 50", ix.Count())
	}
	if !ix.journalsLive {
		t.Error("with a watcher running through the catch-up the positions are live")
	}
}

// A command is over when the command is, not when the last process that
// inherited its output pipe ends: "start" leaves one running.
func TestCommandEndsWithTheShellNotItsChildren(t *testing.T) {
	a, _ := testApp(t)
	a.draw()
	start := time.Now()
	// Not in the test's own directory: the child outlives the test and
	// would keep that directory from being removed.
	a.runInConsole("start /b ping -n 6 127.0.0.1", os.TempDir())
	waitCommand(t, a)
	if el := time.Since(start); el > 3*time.Second {
		t.Errorf("the command only counted as finished after %s", el.Round(100*time.Millisecond))
	}
}

// cmd's own commands write in the console's code page, not UTF-8.
func TestConsoleOutputInACodePage(t *testing.T) {
	// "grüße-ä" as code page 437 writes it.
	oem := []byte{0x67, 0x72, 0x81, 0xe1, 0x65, 0x2d, 0x84}
	if got := string(decodeCodePage(oem, 437)); got != "grüße-ä" {
		t.Errorf("decoded as %q", got)
	}
	if utf8Text(oem) {
		t.Error("code page 437 text was taken for UTF-8")
	}
	// UTF-8 passes, also when a read ends inside a character.
	u := []byte("grüße")
	if !utf8Text(u) || !utf8Text(u[:3]) {
		t.Error("UTF-8 text was not recognised")
	}
	if got := decodeConsoleOutput(u); string(got) != "grüße" {
		t.Errorf("UTF-8 output was changed to %q", got)
	}

	// End to end: dir lists a name with umlauts readably.
	a, data := testApp(t)
	a.draw()
	if err := os.WriteFile(filepath.Join(data, "grüße-ä.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	a.runInConsole("dir /b", data)
	waitCommand(t, a)
	if text := a.console.Text(); !strings.Contains(text, "grüße-ä.txt") {
		t.Errorf("dir's output reads:\n%s", text)
	}
}
