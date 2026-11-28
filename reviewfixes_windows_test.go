//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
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
