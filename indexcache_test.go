package main

import (
	"bytes"
	"encoding/gob"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// manyDirs is a map large enough to need several chunks, with an empty
// directory and one whose names alone exceed a chunk.
func manyDirs() map[string]nameBlob {
	dirs := map[string]nameBlob{"/empty": nil}
	for i := 0; i < 9000; i++ {
		dirs[fmt.Sprintf("/d/%d", i)] = blobOf(fmt.Sprintf("a%d.txt", i), "b")
	}
	var big []string
	for i := 0; i < 60000; i++ {
		big = append(big, fmt.Sprintf("a-rather-long-file-name-%d.bin", i))
	}
	dirs["/big"] = blobOf(big...)
	return dirs
}

func sameDirs(t *testing.T, got, want map[string]nameBlob) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%d directories, want %d", len(got), len(want))
	}
	for d, b := range want {
		g, ok := got[d]
		if !ok || !bytes.Equal(g, b) {
			t.Fatalf("directory %s differs (present: %v)", d, ok)
		}
	}
}

// The cache is written as a header and chunks, and comes back the same.
func TestCacheIsStreamedInChunks(t *testing.T) {
	dirs := manyDirs()
	var buf bytes.Buffer
	hdr := indexCache{BuiltAt: time.Now(), Count: 78001, Roots: []string{"/"}, Exclude: []string{".git"}}
	if err := writeCache(&buf, hdr, dirs); err != nil {
		t.Fatal(err)
	}
	full := buf.Bytes()
	got, back, whole, err := readCache(bytes.NewReader(full))
	if err != nil || whole {
		t.Fatalf("err %v, whole %v", err, whole)
	}
	if got.Count != hdr.Count || got.NDirs != len(dirs) || got.Format != cacheStreamed ||
		strings.Join(got.Roots, ",") != "/" || strings.Join(got.Exclude, ",") != ".git" {
		t.Fatalf("header came back as %+v", got)
	}
	sameDirs(t, back, dirs)
	for d, b := range back {
		if cap(b) != len(b) {
			t.Fatalf("%s was read with %d spare bytes", d, cap(b)-len(b))
		}
	}

	// The point of it: no message holds more than about a chunk, where the
	// old form was one message with everything in it.
	dec := gob.NewDecoder(bytes.NewReader(full))
	var h indexCache
	if err := dec.Decode(&h); err != nil {
		t.Fatal(err)
	}
	chunks := 0
	for {
		var c []cacheDir
		if dec.Decode(&c) != nil {
			break
		}
		chunks++
		if len(c) > 4096 {
			t.Fatalf("a chunk of %d directories", len(c))
		}
	}
	if chunks < 3 {
		t.Fatalf("%d chunks for %d bytes", chunks, len(full))
	}

	// A file that stops early is refused, wherever it stops.
	for _, n := range []int{len(full) - 1, len(full) / 2, 200} {
		if _, _, _, err := readCache(bytes.NewReader(full[:n])); err == nil {
			t.Fatalf("a cache cut off at %d of %d bytes was accepted", n, len(full))
		}
	}
}

// A cache written as one value by an earlier NEAR is read, not rebuilt,
// and the next save rewrites it in chunks.
func TestSingleValueCacheIsReadAndRewritten(t *testing.T) {
	a, _ := testApp(t)
	ix := builtIndex(t, a)
	ix.mu.RLock()
	old := indexCache{BuiltAt: ix.builtAt, Dirs: ix.dirs, Count: ix.count,
		Roots: ix.roots, Exclude: ix.excludeList}
	ix.mu.RUnlock()
	f, err := os.Create(ix.cacheFile)
	if err != nil {
		t.Fatal(err)
	}
	if err := gob.NewEncoder(f).Encode(&old); err != nil {
		t.Fatal(err)
	}
	f.Close()

	other := newIndex()
	other.Configure(a.cfg, nil)
	if err := other.LoadCache(); err != nil {
		t.Fatalf("the single-value cache: %v", err)
	}
	sameDirs(t, other.dirs, old.Dirs)
	if other.Count() != old.Count {
		t.Fatalf("%d names, want %d", other.Count(), old.Count)
	}
	if err := other.saveCache(); err != nil {
		t.Fatal(err)
	}
	f, err = os.Open(ix.cacheFile)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	_, back, whole, err := readCache(f)
	if err != nil || whole {
		t.Fatalf("after the save: err %v, still one value: %v", err, whole)
	}
	sameDirs(t, back, old.Dirs)
}

// A header without directories in either form is an old cache.
func TestCacheWithoutDirectoriesIsOld(t *testing.T) {
	var buf bytes.Buffer
	if err := gob.NewEncoder(&buf).Encode(&indexCache{Count: 3}); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := readCache(&buf); !errors.Is(err, errOldCache) {
		t.Fatalf("got %v", err)
	}
}

// The flat view is compacted when enough has changed, not after every change.
func TestFlatViewIsCompactedAfterEnoughChanges(t *testing.T) {
	defer func(d time.Duration) { flatCompactAfter = d }(flatCompactAfter)
	flatCompactAfter = 10 * time.Millisecond
	a, data := testApp(t)
	ix := builtIndex(t, a)
	view := func() *flatIndex {
		ix.mu.RLock()
		defer ix.mu.RUnlock()
		return ix.flat
	}
	first := view()
	p := filepath.Join(data, "zzcompact.txt")
	mustWrite(t, p, "x")
	ix.apply([]fsEvent{{fsCreate, p}})
	if n := ix.flatChurn.Load(); n != 1 {
		t.Fatalf("one new file counted as %d changes", n)
	}
	ix.apply([]fsEvent{{fsRemove, p}})
	if n := ix.flatChurn.Load(); n != 2 {
		t.Fatalf("a new file and its removal counted as %d changes", n)
	}
	time.Sleep(20 * flatCompactAfter)
	if view() != first {
		t.Fatal("two changes compacted the view")
	}

	ix.flatChurn.Store(int64(flatSlack(first.built)) - 1)
	mustWrite(t, p, "x")
	ix.apply([]fsEvent{{fsCreate, p}})
	waitFor(t, "the compaction", func() bool { return view() != first })
	waitFor(t, "the count to start again", func() bool { return ix.flatChurn.Load() == 0 })
	if out, _, _ := ix.Search("zzcompact", 10); len(out) != 1 {
		t.Fatalf("after compaction: %v", out)
	}
}

// The view is built with room for what is appended before it is compacted.
func TestFlatViewHasRoomForAppends(t *testing.T) {
	f := buildFlatIndex(manyDirs())
	names, off, dirIx, low := &f.names[0], &f.off[0], &f.dirIx[0], &f.lowBuf[0]
	var adds []flatAdd
	for i := 0; i < flatSlack(f.built)-20; i++ {
		adds = append(adds, flatAdd{dir: "/big", name: fmt.Sprintf("a-rather-long-file-name-%d.new", i), nameIx: int32(60000 + i)})
	}
	for i := 0; i < 20; i++ {
		adds = append(adds, flatAdd{dir: fmt.Sprintf("/d/new%d", i), name: "x", nameIx: 0})
	}
	f.appendEntries(adds)
	if names != &f.names[0] || off != &f.off[0] || dirIx != &f.dirIx[0] || low != &f.lowBuf[0] {
		t.Fatalf("appending within the slack moved a buffer: names %v, off %v, dirIx %v, lowBuf %v",
			names != &f.names[0], off != &f.off[0], dirIx != &f.dirIx[0], low != &f.lowBuf[0])
	}
}
