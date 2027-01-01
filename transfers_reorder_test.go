package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// queuedNames returns the single entry names of the waiting transfers, in
// the order they will run.
func queuedNames(a *App) []string {
	var out []string
	for _, tr := range a.transfers.pending() {
		if s := tr.snapshot(); s.start.IsZero() {
			out = append(out, s.jobs[0].name)
		}
	}
	return out
}

func TestTransferQueueMove(t *testing.T) {
	q := newTransferQueue(nil)
	mk := func(n string) *transfer { return &transfer{jobs: []transferJob{{name: n}}} }
	a, b, c, d := mk("a"), mk("b"), mk("c"), mk("d")
	q.queue = []*transfer{a, b, c, d} // no worker: nothing runs
	order := func() string {
		var s []string
		for _, x := range q.queue {
			s = append(s, x.jobs[0].name)
		}
		return strings.Join(s, "")
	}
	steps := []struct {
		t     *transfer
		delta int
		moved bool
		want  string
	}{
		{c, -1, true, "acbd"},
		{a, -1, false, "acbd"}, // already first
		{d, 1, false, "acbd"},  // already last
		{a, 2, true, "cbad"},
		{d, -100, true, "dcba"}, // clamped to the front
		{d, 100, true, "cbad"},  // and to the end
		{mk("x"), 1, false, "cbad"},
	}
	for i, s := range steps {
		if got := q.move(s.t, s.delta); got != s.moved || order() != s.want {
			t.Fatalf("step %d: moved=%v order=%s, want %v %s", i, got, order(), s.moved, s.want)
		}
	}
}

// Ctrl+Up / Ctrl+Down in the Ctrl+B list change the order in which waiting
// transfers run; the running one cannot be moved or overtaken.
func TestTransfersReorderedInList(t *testing.T) {
	a, data := testApp(t)
	paceCopies(t)
	copyPace = func() { time.Sleep(200 * time.Millisecond) } // a.bin takes 2 s unless cancelled
	other := filepath.Join(filepath.Dir(data), "dest")
	os.MkdirAll(other, 0o755)
	os.WriteFile(filepath.Join(data, "a.bin"), bytes.Repeat([]byte{1}, 10*copyChunk), 0o644)
	for _, n := range []string{"b.bin", "c.bin", "d.bin"} {
		os.WriteFile(filepath.Join(data, n), []byte(n), 0o644)
	}
	a.reloadAll()
	a.navigate(a.other(), other, "")
	for _, n := range []string{"a.bin", "b.bin", "c.bin", "d.bin"} {
		a.tab().SetCursorOn(n)
		key(a, "F5")
		key(a, "Alt+B")
	}
	// a.bin is long enough to be running for the whole test.
	running := a.transfers.pending()[0]
	waitFor(t, "the first transfer to start", func() bool { return !running.snapshot().start.IsZero() })
	if got := strings.Join(queuedNames(a), " "); got != "b.bin c.bin d.bin" {
		t.Fatalf("queued = %s", got)
	}

	key(a, "Ctrl+B")
	l, ok := a.top().(*ListDialog)
	if !ok || l.Title != "Transfers" {
		t.Fatalf("expected the transfers list, got %T", a.top())
	}
	check := func(step, want string, cursor int) {
		t.Helper()
		if got := strings.Join(queuedNames(a), " "); got != want {
			t.Fatalf("%s: queued = %s, want %s", step, got, want)
		}
		if l.Cursor != cursor {
			t.Fatalf("%s: cursor = %d, want %d", step, l.Cursor, cursor)
		}
		// The list shows the new order, below the running transfer.
		var shown []string
		for _, it := range l.Items[1:] {
			shown = append(shown, it.Data.(*transfer).jobs[0].name)
		}
		if got := strings.Join(shown, " "); got != want {
			t.Fatalf("%s: list shows %s, want %s", step, got, want)
		}
	}
	// The cursor starts on the last one, d.bin.
	key(a, "Ctrl+Up")
	check("Ctrl+Up", "b.bin d.bin c.bin", 2)
	key(a, "Ctrl+Up")
	check("Ctrl+Up again", "d.bin b.bin c.bin", 1)
	// It is first of the waiting ones now and does not pass the running one.
	key(a, "Ctrl+Up")
	check("Ctrl+Up at the front", "d.bin b.bin c.bin", 1)
	key(a, "Ctrl+End")
	check("Ctrl+End", "b.bin c.bin d.bin", 3)
	key(a, "Ctrl+Home")
	check("Ctrl+Home", "d.bin b.bin c.bin", 1)
	key(a, "Ctrl+Down")
	check("Ctrl+Down", "b.bin d.bin c.bin", 2)
	// The running transfer stays put, and says so.
	key(a, "Home")
	key(a, "Ctrl+Down")
	check("Ctrl+Down on the running one", "b.bin d.bin c.bin", 0)
	if !strings.Contains(a.status, "running transfer stays") {
		t.Fatalf("status = %q", a.status)
	}
	if !strings.Contains(screenText(a), "Ctrl+Up/Down: move") {
		t.Fatal("the list should mention the keys")
	}

	// They then run in that order: cancel the long one and watch.
	key(a, "Delete")
	key(a, "Esc")
	waitTransfers(t, a)
	var ran []string
	for _, tr := range a.transfers.all() {
		s := tr.snapshot()
		if s.err == nil {
			ran = append(ran, s.jobs[0].name)
		}
	}
	if got := strings.Join(ran, " "); got != "b.bin d.bin c.bin" {
		t.Fatalf("ran in the order %s", got)
	}
}
