package main

// Regression tests for the search index findings of the review of
// 2026-12-02.

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

func builtIndex(t *testing.T, a *App) *Index {
	t.Helper()
	a.index.Configure(a.cfg, nil)
	a.index.Build()
	a.index.rebuildFlat()
	return a.index
}

// A file reported as created again and again (saved through a temporary
// file) is one file in the results.
func TestRecreatedFileIsListedOnce(t *testing.T) {
	a, data := testApp(t)
	ix := builtIndex(t, a)
	p := filepath.Join(data, "gamma", "inner", "zzlast.md")
	mustWrite(t, p, "x")
	for i := 0; i < 4; i++ {
		ix.apply([]fsEvent{{fsCreate, p}})
	}
	out, total, _ := ix.Search("zzlast", 100)
	if len(out) != 1 || total != 1 {
		t.Fatalf("%d results, total %d: %v", len(out), total, out)
	}
	// A directory removed and made again in one go: its files once each.
	dir := filepath.Join(data, "gamma", "inner")
	ix.apply([]fsEvent{{fsRemove, dir}, {fsCreate, dir}})
	if out, total, _ := ix.Search("deep.md", 100); len(out) != 1 || total != 1 {
		t.Fatalf("after re-creating the directory: %d results, total %d: %v", len(out), total, out)
	}
}

// What stands in a character class is not text the name has to contain.
func TestGlobClassIsNotALiteral(t *testing.T) {
	a, data := testApp(t)
	for _, n := range []string{"a.go", "b.go", "abc.go", "d.go"} {
		mustWrite(t, filepath.Join(data, n), "x")
	}
	ix := builtIndex(t, a)
	out, _, _ := ix.Search("[abc]*.go", 100)
	var names []string
	for _, o := range out {
		names = append(names, filepath.Base(o))
	}
	if got := strings.Join(names, " "); got != "a.go abc.go b.go" {
		t.Fatalf("[abc]*.go found %q", got)
	}
	for q, want := range map[string]string{"[abc]*.go": ".go", "x[0-9]yz*": "yz", "*report[!a]": "report", "plain*": "plain"} {
		if got := scanLiteral(parseTerms(q)[0]); got != want {
			t.Errorf("scanLiteral(%q) = %q, want %q", q, got, want)
		}
	}
}

// slowWatcher takes its time over Add, like a watcher that needs one call
// per directory.
type slowWatcher struct {
	events chan fsEvent
	once   sync.Once
	adding chan struct{}
}

func (w *slowWatcher) Add(string) error {
	w.once.Do(func() { close(w.adding) })
	time.Sleep(150 * time.Millisecond)
	return nil
}
func (w *slowWatcher) Recursive() bool        { return true }
func (w *slowWatcher) Events() <-chan fsEvent { return w.events }
func (w *slowWatcher) Close() error           { return nil }

// Stopping the watcher while it is still being started must neither panic
// nor hang.
func TestStopWatchDuringStartWatch(t *testing.T) {
	a, _ := testApp(t)
	ix := builtIndex(t, a)
	w := &slowWatcher{events: make(chan fsEvent), adding: make(chan struct{})}
	ix.newWatcher = func() (fsWatcher, error) { return w, nil }
	started := make(chan struct{})
	go func() {
		defer close(started)
		ix.StartWatch()
	}()
	<-w.adding // StartWatch is in the middle of adding its watches
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		ix.StopWatch()
	}()
	for _, c := range []chan struct{}{stopped, started} {
		select {
		case <-c:
		case <-time.After(5 * time.Second):
			t.Fatal("StartWatch or StopWatch did not return")
		}
	}
}

// A cache built for other roots or exclusions is not loaded.
func TestCacheOfAnotherConfigurationIsRefused(t *testing.T) {
	a, data := testApp(t)
	ix := builtIndex(t, a)
	ix.mu.Lock()
	ix.dirty = true
	ix.mu.Unlock()
	if err := ix.saveCache(); err != nil {
		t.Fatal(err)
	}
	same := newIndex()
	same.Configure(a.cfg, nil)
	if err := same.LoadCache(); err != nil {
		t.Fatalf("the same configuration: %v", err)
	}
	a.cfg.SearchExclude = append(a.cfg.SearchExclude, "inner")
	excl := newIndex()
	excl.Configure(a.cfg, nil)
	if err := excl.LoadCache(); !errors.Is(err, errOtherCache) {
		t.Fatalf("another search_exclude: %v", err)
	}
	a.cfg.SearchExclude = a.cfg.SearchExclude[:len(a.cfg.SearchExclude)-1]
	a.cfg.SearchRoots = []string{filepath.Join(data, "gamma")}
	roots := newIndex()
	roots.Configure(a.cfg, nil)
	if err := roots.LoadCache(); !errors.Is(err, errOtherCache) {
		t.Fatalf("other search_roots: %v", err)
	}
}

// A root that lies under an excluded name is still kept up to date, and a
// directory spelled in another case than the root was typed in is found.
func TestRootUnderAnExcludedNameIsUpdated(t *testing.T) {
	a, data := testApp(t)
	root := filepath.Join(data, "backup", "disk")
	mustWrite(t, filepath.Join(root, "one.txt"), "1")
	a.cfg.SearchRoots = []string{root}
	a.cfg.SearchExclude = []string{"backup", "skipme"}
	ix := builtIndex(t, a)
	if n := ix.Count(); n != 1 {
		t.Fatalf("built %d names, want 1", n)
	}
	mustWrite(t, filepath.Join(root, "two.txt"), "2")
	mustWrite(t, filepath.Join(root, "skipme", "three.txt"), "3")
	ix.apply([]fsEvent{{fsCreate, filepath.Join(root, "two.txt")}, {fsCreate, filepath.Join(root, "skipme", "three.txt")}})
	if out, _, _ := ix.Search("two.txt", 10); len(out) != 1 {
		t.Fatalf("a new file under the root was not indexed: %v", out)
	}
	if out, _, _ := ix.Search("three.txt", 10); len(out) != 0 {
		t.Fatalf("an excluded directory inside the root was indexed: %v", out)
	}
	if !pathsEqualFold() {
		return
	}
	mustWrite(t, filepath.Join(root, "four.txt"), "4")
	if changed := ix.syncDirs([]string{strings.ToUpper(root)}); changed != 1 {
		t.Fatalf("syncDirs under another spelling changed %d directories", changed)
	}
	if out, _, _ := ix.Search("four.txt", 10); len(out) != 1 {
		t.Fatalf("not found after the sync: %v", out)
	}
}

// refusingWatcher cannot watch one directory, for a reason that is not a
// limit.
type refusingWatcher struct {
	slowWatcher
	refuse string
	added  []string
}

func (w *refusingWatcher) Add(dir string) error {
	if dir == w.refuse {
		return &os.PathError{Op: "watch", Path: dir, Err: syscall.EACCES}
	}
	w.added = append(w.added, dir)
	return nil
}
func (w *refusingWatcher) Recursive() bool { return false }

// One directory that cannot be watched does not end the watching of all
// that come after it.
func TestOneUnwatchableDirectoryIsSkipped(t *testing.T) {
	a, data := testApp(t)
	ix := builtIndex(t, a)
	w := &refusingWatcher{slowWatcher: slowWatcher{events: make(chan fsEvent), adding: make(chan struct{})}, refuse: filepath.Join(data, "alpha")}
	ix.newWatcher = func() (fsWatcher, error) { return w, nil }
	ix.StartWatch()
	defer ix.StopWatch()
	got := strings.Join(w.added, "|")
	for _, want := range []string{"beta", "gamma", filepath.Join("gamma", "inner")} {
		if !strings.Contains(got, filepath.Join(data, want)) {
			t.Fatalf("%s is not watched: %s", want, got)
		}
	}
}
