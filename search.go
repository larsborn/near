package main

import (
	"bufio"
	"encoding/gob"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/gdamore/tcell/v2"
)

// Index is an Everything-like in-memory list of every file name below the
// configured roots, kept current by a filesystem watcher. Names are stored
// per directory so that changes are cheap to apply; searching scans the
// names case-insensitively without allocating.
type Index struct {
	mu      sync.RWMutex
	dirs    map[string]nameBlob // directory -> entry names; every directory is a key
	count   int
	builtAt time.Time
	err     error

	building atomic.Bool
	// rebuilding is set for the whole of a RebuildAsync, from before the
	// watcher is stopped until the cache is saved.
	rebuilding atomic.Bool
	saveMu     sync.Mutex  // one saveCache at a time
	loading    atomic.Bool // the cache is being read into memory
	progress   atomic.Int64
	catching   atomic.Bool           // a change-journal catch-up is running
	journals   map[string]journalPos // where the index stands per volume ("C:")
	catchUp    string                // note about the last catch-up, for the search dialog
	walking    atomic.Value          // directory the build is in (string)
	lastPost   time.Time             // last progress event, build goroutine only

	roots       []string
	exclude     excludeSet
	excludeList []string // search_exclude as configured, recorded in the cache
	cacheFile   string
	screen      tcell.Screen
	watch       bool
	maxWatch    int
	dirty       bool
	lastSave    time.Time

	// journalsLive says that a working watcher has applied every change
	// since the positions in journals were taken. Only then may saving the
	// cache move them to "now"; otherwise it would skip changes nobody
	// applied (the whole walk of a rebuild, for one).
	journalsLive bool

	flat        *flatIndex // fast search view, rebuilt in the background
	flatBusy    bool
	flatAgain   bool
	flatCompact bool // a compaction is scheduled
	// flatChurn counts the names added and removed since the flat view was
	// built: what the view carries as appended and as dead entries.
	flatChurn atomic.Int64

	newWatcher func() (fsWatcher, error)
	watcher    fsWatcher
	watchStop  chan struct{}
	watchDone  chan struct{}
	watchN     int
	watchLimit bool
	watchErr   error
}

// EventIndexDone is posted to the screen when a build ends.
type EventIndexDone struct{ tcell.EventTime }

// EventIndexProgress is posted now and then while a build runs so the
// search dialog can show how far it is.
type EventIndexProgress struct{ tcell.EventTime }

// EventIndexChanged is posted when the watcher applied changes.
type EventIndexChanged struct{ tcell.EventTime }

func newIndex() *Index {
	return &Index{dirs: map[string]nameBlob{}, newWatcher: newWatcher, maxWatch: 100000}
}

// Configure sets roots, excludes, cache location and watch settings.
func (ix *Index) Configure(cfg *Config, screen tcell.Screen) {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	ix.roots = expandRoots(cfg.SearchRoots)
	ix.exclude = newExcludeSet(cfg.SearchExclude)
	ix.excludeList = append([]string{}, cfg.SearchExclude...)
	ix.cacheFile = filepath.Join(cfg.dir, "index.gob")
	ix.screen = screen
	ix.watch = cfg.SearchWatch
	if cfg.SearchWatchMaxDirs > 0 {
		ix.maxWatch = cfg.SearchWatchMaxDirs
	}
}

func (ix *Index) Count() int {
	ix.mu.RLock()
	defer ix.mu.RUnlock()
	return ix.count
}

func (ix *Index) BuiltAt() time.Time {
	ix.mu.RLock()
	defer ix.mu.RUnlock()
	return ix.builtAt
}

func (ix *Index) Building() bool { return ix.building.Load() }

// Loading reports that the cache is being read, which on a large index
// takes a moment the search dialog has to explain.
func (ix *Index) Loading() bool { return ix.loading.Load() }

// Roots returns the directories the index covers.
func (ix *Index) Roots() []string {
	ix.mu.RLock()
	defer ix.mu.RUnlock()
	return append([]string{}, ix.roots...)
}

// Walking returns the directory a running build is in.
func (ix *Index) Walking() string {
	if v, ok := ix.walking.Load().(string); ok {
		return v
	}
	return ""
}

// progressEvent reports the build's progress at most every 300 ms.
func (ix *Index) progressEvent(dir string) {
	if time.Since(ix.lastPost) < 300*time.Millisecond {
		return
	}
	ix.lastPost = time.Now()
	ix.walking.Store(dir)
	ix.post(&EventIndexProgress{})
}

func (ix *Index) Err() error {
	ix.mu.RLock()
	defer ix.mu.RUnlock()
	return ix.err
}

// WatchStatus describes the watcher for the status line.
func (ix *Index) WatchStatus() string {
	ix.mu.RLock()
	defer ix.mu.RUnlock()
	switch {
	case ix.watcher == nil && ix.watchErr != nil:
		return "not watching: " + ix.watchErr.Error()
	case ix.watcher == nil:
		return "not watching"
	case ix.watchLimit:
		return fmt.Sprintf("watching %s of %s directories", groupDigits(int64(ix.watchN)), groupDigits(int64(len(ix.dirs))))
	case ix.watcher.Recursive():
		return "watching"
	default:
		return fmt.Sprintf("watching %s directories", groupDigits(int64(ix.watchN)))
	}
}

// ---------------------------------------------------------------- excludes

// excludeSet holds directory names skipped anywhere and exact paths skipped.
type excludeSet struct {
	names map[string]bool
	paths []string // lowercased, forward slashes
}

func newExcludeSet(exclude []string) excludeSet {
	e := excludeSet{names: map[string]bool{}}
	for _, x := range exclude {
		if strings.ContainsAny(x, `/\`) {
			e.paths = append(e.paths, strings.ToLower(filepath.ToSlash(expandPath(x))))
		} else {
			e.names[strings.ToLower(x)] = true
		}
	}
	return e
}

// skipDir reports whether the directory at path should not be indexed.
func (e excludeSet) skipDir(path string) bool {
	if e.names[strings.ToLower(filepath.Base(path))] {
		return true
	}
	lp := strings.ToLower(filepath.ToSlash(path))
	for _, sp := range e.paths {
		if lp == sp {
			return true
		}
	}
	return false
}

// skipPath reports whether a directory between root and path is excluded.
// The root itself and what lies above it are not asked: the walk that
// builds the index does not ask them either, and a root that happens to
// sit under an excluded name (a disk mounted under /run, a folder called
// "backup") was built and then never updated again.
func (e excludeSet) skipPath(path, root string) bool {
	if root != "" && strings.EqualFold(path, root) {
		return false
	}
	for d := filepath.Dir(path); ; d = filepath.Dir(d) {
		if root != "" && strings.EqualFold(d, root) {
			return false
		}
		if e.skipDir(d) {
			return true
		}
		if parent := filepath.Dir(d); parent == d {
			return false
		}
	}
}

// rootOf returns the root that p lies in, spelled as configured, and p
// itself with that spelling for its first part. The change journal names
// directories in the case they have on disk; the index is keyed by the
// roots as they were typed, and where case does not count (a root typed in
// lower case for a directory that has capitals) nothing was found under
// the journal's spelling.
func rootOf(p string, roots []string) (root, spelled string) {
	for _, r := range roots {
		r = filepath.Clean(r)
		if strings.EqualFold(p, r) {
			return r, r
		}
		if rs := withSep(r); len(p) > len(rs) && strings.EqualFold(p[:len(rs)], rs) {
			return r, rs + p[len(rs):]
		}
	}
	return "", p
}

// excluded reports whether p is left out of the index by search_exclude.
func (ix *Index) excluded(p string) bool {
	ix.mu.RLock()
	root, _ := rootOf(p, ix.roots)
	ix.mu.RUnlock()
	return ix.exclude.skipPath(p, root)
}

// ---------------------------------------------------------------- build

// Build walks the roots synchronously and replaces the index contents.
func (ix *Index) Build() {
	if !ix.building.CompareAndSwap(false, true) {
		return
	}
	defer ix.building.Store(false)
	ix.progress.Store(0)
	ix.walking.Store("")
	ix.lastPost = time.Time{}
	ix.mu.RLock()
	roots, exclude := append([]string{}, ix.roots...), ix.exclude
	ix.mu.RUnlock()
	// Where the change journals stand before the walk: changes made during
	// the walk are then replayed by the next catch-up.
	marks := journalPositions(roots)

	dirs := map[string]nameBlob{}
	count := 0
	var firstErr error
	for _, root := range roots {
		root = filepath.Clean(root)
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				if p == root && firstErr == nil {
					firstErr = err
				}
				if d != nil && d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if p == root {
				dirs[p] = nil
				return nil
			}
			if d.IsDir() {
				if exclude.skipDir(p) || d.Type()&fs.ModeSymlink != 0 {
					return fs.SkipDir
				}
				dirs[p] = nil
			}
			parent := filepath.Dir(p)
			dirs[parent] = dirs[parent].add(d.Name())
			count++
			if count%2048 == 0 {
				ix.progress.Store(int64(count))
				ix.progressEvent(parent)
			}
			return nil
		})
		if err != nil && firstErr == nil {
			firstErr = err
		}
	}
	// The walk grew each directory's blob with append, which leaves spare
	// capacity — on a whole-machine index that is a hundred megabytes of
	// nothing. Hand it back before the map goes live.
	for d, names := range dirs {
		dirs[d] = names.compact()
	}
	ix.mu.Lock()
	ix.dirs, ix.count, ix.err, ix.builtAt = dirs, count, firstErr, time.Now()
	ix.journals, ix.catchUp = marks, ""
	ix.journalsLive = false // taken before the walk, and nothing watched during it
	ix.dirty = true
	ix.mu.Unlock()
	ix.rebuildFlat()
}

// rebuildFlat builds the flat search view from the current map, in the
// calling goroutine. If a build is already running the request is queued.
func (ix *Index) rebuildFlat() {
	ix.mu.Lock()
	if ix.flatBusy {
		ix.flatAgain = true
		ix.mu.Unlock()
		return
	}
	ix.flatBusy = true
	ix.mu.Unlock()
	for {
		ix.mu.RLock()
		ix.flatChurn.Store(0) // changes are applied under the write lock, so none is lost
		f := buildFlatIndex(ix.dirs)
		ix.mu.RUnlock()
		ix.mu.Lock()
		ix.flat = f
		again := ix.flatAgain
		ix.flatAgain = false
		if !again {
			ix.flatBusy = false
			ix.mu.Unlock()
			return
		}
		ix.mu.Unlock()
	}
}

// flatCompactAfter is how long after the change that made it due the flat
// view is rebuilt to drop entries that vanished; new entries are appended
// immediately.
var flatCompactAfter = 30 * time.Second // a variable for the tests

// flatSlack is how many changes a flat view of n names takes before it is
// compacted, and how many appended entries it is built with room for.
//
// Compacting builds a second view beside the first — 750 MB on a
// whole-machine index — and nothing needs it: appended entries are
// searched, dead ones fail the check against the map. It only stops the
// view from growing. A machine is never quiet for long, so doing it 30 s
// after any change meant doing it all the time
// (decisions/flat-view-is-compacted-after-enough-changes.md).
func flatSlack(n int) int { return max(n/32, 1024) }

// scheduleFlat compacts the flat view in the background once enough has
// changed since it was built.
func (ix *Index) scheduleFlat() {
	ix.mu.Lock()
	if ix.flatCompact || ix.flat == nil || int(ix.flatChurn.Load()) < flatSlack(ix.flat.built) {
		ix.mu.Unlock()
		return
	}
	ix.flatCompact = true
	ix.mu.Unlock()
	go func() {
		defer guard()
		time.Sleep(flatCompactAfter)
		ix.mu.Lock()
		ix.flatCompact = false
		ix.mu.Unlock()
		ix.rebuildFlat()
		// The old view stayed live while the new one was built; give that
		// back instead of carrying it until the next collection.
		releaseMemory()
	}()
}

// RebuildAsync rebuilds in the background, saves the cache, restarts the
// watcher and posts EventIndexDone.
func (ix *Index) RebuildAsync() {
	// One at a time, decided here and not by Build: a second caller that
	// got past a check made before the first had started building went on
	// to restart the watcher and save the cache in the middle of the walk.
	if ix.Building() || !ix.rebuilding.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer guard()
		defer ix.rebuilding.Store(false)
		ix.StopWatch()
		ix.Build()
		ix.post(&EventIndexDone{})
		if ix.watch {
			ix.StartWatch()
			// What changed during the walk in directories already walked:
			// replayed from the journal positions taken before it, now
			// that the watcher covers everything after.
			_, _ = ix.CatchUp()
		}
		_ = ix.saveCache()
	}()
}

func (ix *Index) post(ev tcell.Event) {
	ix.mu.RLock()
	s := ix.screen
	ix.mu.RUnlock()
	if s == nil {
		return
	}
	switch e := ev.(type) {
	case *EventIndexDone:
		e.SetEventNow()
		postSurely(s, ev) // the end of a build must arrive; progress may be dropped
		return
	case *EventIndexChanged:
		e.SetEventNow()
	case *EventIndexProgress:
		e.SetEventNow()
	}
	_ = s.PostEvent(ev)
}

// closeSaveMax is the index size up to which Close still writes the cache;
// larger indexes take hundreds of milliseconds to encode, which would make
// quitting feel slow, so they rely on the periodic save and the save after
// each rebuild instead.
const closeSaveMax = 200000

// Close stops the watcher and writes the cache if that is cheap.
func (ix *Index) Close() {
	ix.StopWatch()
	if ix.Count() <= closeSaveMax {
		_ = ix.saveCache()
	}
}

// ---------------------------------------------------------------- cache

// The cache file is a gob stream: one indexCache as the header, then the
// directories as []cacheDir values of about cacheChunkBytes each.
//
// It used to be a single value with the whole map in it, and gob builds a
// value's complete encoding in memory before it writes the first byte — on
// a whole-machine index every save allocated 1.7 GB and took the process
// from 0.9 to 2.4 GB, every two minutes. Streamed, a save needs a megabyte.
// See decisions/index-cache-is-written-in-chunks.md.
type indexCache struct {
	BuiltAt time.Time
	// Dirs is the whole map, in caches written before the file was
	// streamed. Such a cache is still read, and rewritten at the next save.
	Dirs     map[string]nameBlob
	Count    int
	Journals map[string]journalPos // change-journal positions the map is current to
	// What the index was built from. A cache made for other roots or
	// other exclusions is not this configuration's index.
	Roots   []string
	Exclude []string
	Format  int // cacheStreamed: NDirs directories follow in chunks
	NDirs   int
}

// cacheDir is one directory of a streamed cache.
type cacheDir struct {
	Dir   string
	Names nameBlob
}

const (
	cacheStreamed   = 2       // indexCache.Format of a streamed cache
	cacheChunkBytes = 1 << 20 // names per chunk, roughly
)

var (
	errOldCache   = errors.New("index cache has an old format")
	errOtherCache = errors.New("index cache was built for other search_roots or search_exclude")
	errCacheShort = errors.New("index cache is incomplete")
)

// writeCache writes the header and then dirs in chunks.
func writeCache(w io.Writer, hdr indexCache, dirs map[string]nameBlob) error {
	bw := bufio.NewWriterSize(w, 1<<20)
	enc := gob.NewEncoder(bw)
	hdr.Dirs, hdr.Format, hdr.NDirs = nil, cacheStreamed, len(dirs)
	if err := enc.Encode(&hdr); err != nil {
		return err
	}
	chunk := make([]cacheDir, 0, 4096)
	size := 0
	for d, names := range dirs {
		chunk = append(chunk, cacheDir{Dir: d, Names: names})
		size += len(d) + len(names)
		if size >= cacheChunkBytes || len(chunk) == cap(chunk) {
			if err := enc.Encode(chunk); err != nil {
				return err
			}
			chunk, size = chunk[:0], 0
		}
	}
	if len(chunk) > 0 {
		if err := enc.Encode(chunk); err != nil {
			return err
		}
	}
	return bw.Flush()
}

// readCache reads a cache in either form. whole reports the old
// single-value form, which the caller should have rewritten.
func readCache(r io.Reader) (hdr indexCache, dirs map[string]nameBlob, whole bool, err error) {
	dec := gob.NewDecoder(bufio.NewReaderSize(r, 1<<20))
	if err = dec.Decode(&hdr); err != nil {
		return hdr, nil, false, err
	}
	if hdr.Format != cacheStreamed {
		if hdr.Dirs == nil {
			return hdr, nil, false, errOldCache
		}
		dirs, hdr.Dirs = hdr.Dirs, nil
		return hdr, dirs, true, nil
	}
	if hdr.NDirs < 0 {
		return hdr, nil, false, errCacheShort
	}
	// Sized up front, so the map does not grow through a dozen rehashes;
	// the hint is bounded because the number comes from a file.
	dirs = make(map[string]nameBlob, min(hdr.NDirs, 1<<22))
	for len(dirs) < hdr.NDirs {
		// A fresh slice each time: gob reuses what it is given, and the
		// blobs of the previous chunk are in the map by now.
		var chunk []cacheDir
		if err = dec.Decode(&chunk); err != nil || len(chunk) == 0 {
			return hdr, nil, false, errCacheShort
		}
		for _, e := range chunk {
			dirs[e.Dir] = e.Names
		}
	}
	return hdr, dirs, false, nil
}

func (ix *Index) saveCache() error {
	ix.saveMu.Lock() // two saves at once would write one temporary file
	defer ix.saveMu.Unlock()
	ix.refreshJournals()
	// "Saved" is noted before the writing starts: a change that arrives
	// while it runs marks the index dirty again and is in the next save.
	ix.mu.Lock()
	if !ix.dirty || ix.cacheFile == "" {
		ix.mu.Unlock()
		return nil
	}
	ix.dirty = false
	ix.mu.Unlock()
	saved := false
	defer func() {
		if !saved {
			ix.mu.Lock()
			ix.dirty = true
			ix.mu.Unlock()
		}
	}()
	ix.mu.RLock()
	c := indexCache{BuiltAt: ix.builtAt, Count: ix.count, Journals: ix.journals,
		Roots: ix.roots, Exclude: ix.excludeList}
	path := ix.cacheFile
	tmp := path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		ix.mu.RUnlock()
		return err
	}
	err = writeCache(f, c, ix.dirs)
	ix.mu.RUnlock()
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	saved = true
	ix.mu.Lock()
	ix.lastSave = time.Now()
	ix.mu.Unlock()
	return nil
}

// LoadCache fills the index from the cache file written by a previous run.
func (ix *Index) LoadCache() error {
	ix.mu.RLock()
	path := ix.cacheFile
	ix.mu.RUnlock()
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	c, dirs, whole, err := readCache(f)
	if err != nil {
		return err
	}
	ix.mu.Lock()
	if !slices.Equal(c.Roots, ix.roots) || !slices.Equal(c.Exclude, ix.excludeList) {
		ix.mu.Unlock()
		return errOtherCache
	}
	// A cache in the single-value form counts as unsaved, so that the next
	// save rewrites it streamed.
	ix.dirs, ix.count, ix.builtAt, ix.dirty = dirs, c.Count, c.BuiltAt, whole
	ix.journals = c.Journals
	ix.journalsLive = false // as of the last run; the catch-up brings them up to date
	ix.mu.Unlock()
	go func() {
		defer guard()
		ix.rebuildFlat()
	}()
	return nil
}

// ---------------------------------------------------------------- change journal

// refreshJournals moves the stored journal positions to now, for volumes
// that had one, so that a saved cache is marked current to this moment.
// (The directory watcher has applied everything up to its batching delay;
// that sub-second window is the price until the journal is tailed live.)
func (ix *Index) refreshJournals() {
	ix.mu.RLock()
	roots := append([]string{}, ix.roots...)
	have := len(ix.journals) > 0 && ix.dirty && ix.journalsLive && ix.watcher != nil && ix.watchErr == nil
	ix.mu.RUnlock()
	if !have {
		return
	}
	now := journalPositions(roots)
	ix.mu.Lock()
	for vol := range ix.journals {
		if p, ok := now[vol]; ok {
			ix.journals[vol] = p
		}
	}
	ix.mu.Unlock()
}

// CatchingUp reports whether a change-journal catch-up is running.
func (ix *Index) CatchingUp() bool { return ix.catching.Load() }

// CatchUpNote describes the last catch-up for the search dialog.
func (ix *Index) CatchUpNote() string {
	ix.mu.RLock()
	defer ix.mu.RUnlock()
	return ix.catchUp
}

// CatchUp brings a cached index up to date from the volumes' change
// journals instead of rebuilding: every directory with a changed listing
// since the stored position is re-read and reconciled. It fails, and the
// caller rebuilds, when any root's volume has no usable journal.
func (ix *Index) CatchUp() (changed int, err error) {
	if !journalsSupported() {
		return 0, errJournalUnusable
	}
	ix.catching.Store(true)
	defer ix.catching.Store(false)
	ix.mu.RLock()
	roots := append([]string{}, ix.roots...)
	journals := map[string]journalPos{}
	for v, p := range ix.journals {
		journals[v] = p
	}
	ix.mu.RUnlock()
	vols := map[string]bool{}
	for _, r := range roots {
		vol := journalVolume(r)
		if vol == "" {
			return 0, errJournalUnusable
		}
		if _, ok := journals[vol]; !ok {
			return 0, errJournalUnusable
		}
		vols[vol] = true
	}
	if len(vols) == 0 {
		return 0, errJournalUnusable
	}
	var dirs []string
	newPos := map[string]journalPos{}
	for vol := range vols {
		d, pos, err := journalChangedDirs(vol, journals[vol])
		if err != nil {
			return 0, err
		}
		dirs = append(dirs, d...)
		newPos[vol] = pos
	}
	changed = ix.syncDirs(dirs)
	ix.mu.Lock()
	ix.journals = newPos
	// Live from here on if a watcher was already running while the journal
	// was read (it is started first): it has everything after these positions.
	ix.journalsLive = ix.watcher != nil && ix.watchErr == nil
	ix.dirty = true
	ix.catchUp = fmt.Sprintf("caught up from the change journal: %s directories changed since the last run", groupDigits(int64(changed)))
	ix.mu.Unlock()
	return changed, nil
}

// syncDirs reconciles the listing of each directory with the disk: names
// that vanished are removed, names that appeared are added (directories
// with their subtree), through the same path as watcher events. A
// directory not yet in the index is added when its parent is. Returns the
// number of directories that actually differed.
func (ix *Index) syncDirs(dirs []string) int {
	ix.mu.RLock()
	roots := append([]string{}, ix.roots...)
	ix.mu.RUnlock()
	final := make([]string, len(roots))
	for i, r := range roots {
		final[i] = finalPath(r)
	}
	changed := 0
	for _, dir := range dirs {
		root, spelled := rootOf(filepath.Clean(dir), roots)
		if root == "" {
			// Under the system's own spelling of a root, then: a short
			// name written out, or a link followed.
			for i, f := range final {
				if f == "" {
					continue
				}
				if fr, fs := rootOf(filepath.Clean(dir), []string{f}); fr != "" {
					root = filepath.Clean(roots[i])
					spelled = root + fs[len(fr):]
					break
				}
			}
		}
		if root == "" || ix.exclude.skipPath(spelled, root) {
			continue
		}
		dir = spelled
		des, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		var batch []fsEvent
		ix.mu.RLock()
		indexed, known := ix.dirs[dir]
		indexed = append(nameBlob(nil), indexed...) // the map's own is rewritten in place by apply
		_, parentKnown := ix.dirs[filepath.Dir(dir)]
		ix.mu.RUnlock()
		if !known {
			if parentKnown && !ix.exclude.skipDir(dir) {
				batch = append(batch, fsEvent{fsCreate, dir}) // a new directory: added with its subtree
			}
		} else {
			onDisk := map[string]bool{}
			for _, de := range des {
				onDisk[de.Name()] = true
				batch = append(batch, fsEvent{fsCreate, filepath.Join(dir, de.Name())})
			}
			// Only names that are new or gone make events; unchanged names
			// are dropped again below.
			have := map[string]bool{}
			indexed.each(func(_ int, nb []byte) bool {
				n := string(nb)
				have[n] = true
				if !onDisk[n] {
					batch = append(batch, fsEvent{fsRemove, filepath.Join(dir, n)})
				}
				return true
			})
			kept := batch[:0]
			for _, ev := range batch {
				if ev.Op == fsCreate && have[filepath.Base(ev.Path)] {
					continue
				}
				kept = append(kept, ev)
			}
			batch = kept
		}
		if len(batch) > 0 {
			ix.apply(batch)
			changed++
		}
	}
	return changed
}

// underAnyRoot reports whether p lies in one of the roots.
func underAnyRoot(p string, roots []string) bool {
	for _, r := range roots {
		r = filepath.Clean(r)
		if strings.EqualFold(p, r) || strings.HasPrefix(strings.ToLower(p), strings.ToLower(withSep(r))) {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------- search

// matcher is one query term.
type matcher struct {
	s    string
	b    []byte // s again, so the scan does not convert it per candidate
	path bool   // contains a separator: matches the full path
	glob bool   // contains * ? [: glob against the base name
}

func parseTerms(query string) []matcher {
	terms := strings.Fields(strings.ToLower(query))
	ms := make([]matcher, 0, len(terms))
	for _, t := range terms {
		s := strings.ReplaceAll(t, `\`, `/`)
		ms = append(ms, matcher{
			s:    s,
			b:    []byte(s),
			path: strings.ContainsAny(t, `/\`),
			glob: strings.ContainsAny(t, "*?["),
		})
	}
	return ms
}

// Search matches every whitespace-separated term of query. A term matches
// the base name; if it contains a path separator it matches the full path.
// Terms with * ? or [ are glob patterns against the base name. Up to max
// results are returned, sorted, with the number of matches counted and
// whether counting stopped at searchCountCap. The flat view is used when
// it exists; right after a build the slower map scan serves.
func (ix *Index) Search(query string, max int) (out []string, total int, capped bool) {
	ms := parseTerms(query)
	if len(ms) == 0 {
		return nil, 0, false
	}
	ix.mu.RLock()
	defer ix.mu.RUnlock()
	if ix.flat != nil {
		return ix.flat.search(ms, ix.dirs, max)
	}
	needPath := false
	for _, m := range ms {
		needPath = needPath || m.path
	}
	var buf []byte
	for dir, names := range ix.dirs {
		if capped {
			break
		}
		names.each(func(_ int, nb []byte) bool {
			if needPath {
				buf = append(buf[:0], dir...)
				buf = append(buf, '/')
				buf = append(buf, nb...)
			}
			for _, m := range ms {
				switch {
				case m.glob:
					if matched, _ := filepath.Match(m.s, lowerASCII(string(nb))); !matched {
						return true
					}
				case m.path:
					if !containsFold(buf, m.s) {
						return true
					}
				default:
					if !containsFold(nb, m.s) {
						return true
					}
				}
			}
			total++
			if len(out) < max {
				out = append(out, filepath.Join(dir, string(nb)))
			}
			if total >= searchCountCap {
				capped = true
				return false
			}
			return true
		})
	}
	sortByName(out)
	return out, total, capped
}

// containsFold reports whether s contains the lowercase term, ignoring
// ASCII case and treating / and \ alike. Non-ASCII text falls back to a
// full Unicode lowering.
func containsFold[T string | []byte](s T, term string) bool {
	if term == "" {
		return true
	}
	if !isASCII(s) || !isASCII(term) {
		return strings.Contains(strings.ReplaceAll(strings.ToLower(string(s)), `\`, `/`), term)
	}
	n := len(term)
	for i := 0; i+n <= len(s); i++ {
		j := 0
		for ; j < n; j++ {
			c := s[i+j]
			if c >= 'A' && c <= 'Z' {
				c += 'a' - 'A'
			} else if c == '\\' {
				c = '/'
			}
			if c != term[j] {
				break
			}
		}
		if j == n {
			return true
		}
	}
	return false
}

func hasUpper(s string) bool {
	for i := 0; i < len(s); i++ {
		if c := s[i]; (c >= 'A' && c <= 'Z') || c >= 0x80 {
			return true
		}
	}
	return false
}

func isASCII[T string | []byte](s T) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

// ---------------------------------------------------------------- watching

const (
	watchBatchDelay = 300 * time.Millisecond
	watchBatchMax   = 2 * time.Second
	cacheSaveEvery  = 2 * time.Minute
)

// StartWatch starts watching the roots and applying changes to the index.
func (ix *Index) StartWatch() {
	ix.StopWatch()
	w, err := ix.newWatcher()
	ix.mu.Lock()
	if err != nil {
		ix.watchErr = err
		ix.mu.Unlock()
		return
	}
	// The watcher is published complete, with the loop that ends it
	// already running: a StopWatch that came while the watches below were
	// still being added found a watcher without its channels and closed nil.
	stop, done := make(chan struct{}), make(chan struct{})
	ix.watcher, ix.watchErr, ix.watchN, ix.watchLimit = w, nil, 0, false
	ix.watchStop, ix.watchDone = stop, done
	go ix.watchLoop(w, stop, done)
	roots := append([]string{}, ix.roots...)
	var dirs []string
	if !w.Recursive() {
		for d := range ix.dirs {
			dirs = append(dirs, d)
		}
		sort.Strings(dirs) // parents before children, so shallow dirs win the cap
	}
	ix.mu.Unlock()

	if w.Recursive() {
		for _, r := range roots {
			err := w.Add(r)
			ix.mu.Lock()
			if ix.watcher != w {
				ix.mu.Unlock()
				return // stopped meanwhile
			}
			if err != nil {
				ix.watchErr = err
			} else {
				ix.watchN++
			}
			ix.mu.Unlock()
		}
	} else {
		for _, d := range dirs {
			if !ix.addDirWatch(d) {
				break
			}
		}
	}
}

// addDirWatch adds one directory watch (non-recursive backends) and
// reports false once the cap or a system limit is hit.
func (ix *Index) addDirWatch(dir string) bool {
	ix.mu.Lock()
	w, n, max := ix.watcher, ix.watchN, ix.maxWatch
	ix.mu.Unlock()
	if w == nil {
		return false
	}
	if n >= max {
		ix.mu.Lock()
		ix.watchLimit = true
		ix.mu.Unlock()
		return false
	}
	if err := w.Add(dir); err != nil {
		// Only running out of watches ends it. A directory that is gone
		// or may not be read is one directory: giving up there left
		// everything sorted after it unwatched.
		if !errors.Is(err, syscall.ENOSPC) && !errors.Is(err, syscall.EMFILE) && !errors.Is(err, syscall.ENFILE) {
			return true
		}
		ix.mu.Lock()
		ix.watchLimit, ix.watchErr = true, err
		ix.mu.Unlock()
		return false
	}
	ix.mu.Lock()
	ix.watchN++
	ix.mu.Unlock()
	return true
}

// StopWatch stops the watcher, if any.
func (ix *Index) StopWatch() {
	ix.mu.Lock()
	w, stop, done := ix.watcher, ix.watchStop, ix.watchDone
	ix.watcher, ix.watchStop, ix.watchDone = nil, nil, nil
	ix.journalsLive = false
	ix.mu.Unlock()
	if w == nil {
		return
	}
	close(stop)
	_ = w.Close()
	<-done
}

func (ix *Index) watchLoop(w fsWatcher, stop, done chan struct{}) {
	defer guard()
	defer close(done)
	var batch []fsEvent
	var flush <-chan time.Time
	var first time.Time
	saveTick := time.NewTicker(cacheSaveEvery)
	defer saveTick.Stop()
	for {
		select {
		case <-stop:
			return
		case ev, ok := <-w.Events():
			if !ok {
				return
			}
			if ev.Op == fsOverflow {
				batch = nil
				flush = nil
				go ix.RebuildAsync()
				continue
			}
			if len(batch) == 0 {
				first = time.Now()
			}
			batch = append(batch, ev)
			if time.Since(first) > watchBatchMax {
				ix.apply(batch)
				batch, flush = nil, nil
			} else {
				flush = time.After(watchBatchDelay)
			}
		case <-flush:
			ix.apply(batch)
			batch, flush = nil, nil
		case <-saveTick.C:
			_ = ix.saveCache()
		}
	}
}

// apply folds a batch of change events into the index.
func (ix *Index) apply(batch []fsEvent) {
	if len(batch) == 0 {
		return
	}
	removes := map[string]bool{}
	var creates []string
	for _, ev := range batch {
		p := filepath.Clean(ev.Path)
		if ix.excluded(p) {
			continue
		}
		removes[p] = true // a create is applied as remove + add, so it is idempotent
		if ev.Op == fsCreate {
			creates = append(creates, p)
		}
	}
	sort.Strings(creates) // parents before children

	ix.mu.Lock()
	var adds []flatAdd
	before := ix.count
	gone := map[string]bool{} // directories removed, whose subtrees go with them
	for p := range removes {
		isDir, moved := ix.removeNameLocked(p)
		if moved != nil {
			adds = append(adds, *moved)
		}
		if isDir {
			gone[p] = true
		}
	}
	if len(gone) > 0 {
		// Every indexed directory is dropped if it or one of its parents is
		// gone. Walking up from each directory costs its depth; comparing
		// each against every removed prefix cost (directories x removals),
		// which for a deleted tree of a few thousand directories held this
		// lock for seconds.
		for d, names := range ix.dirs {
			for x := d; ; {
				if gone[x] {
					ix.count -= names.count()
					delete(ix.dirs, d)
					break
				}
				parent := filepath.Dir(x)
				if parent == x {
					break
				}
				x = parent
			}
		}
	}
	churn := before - ix.count // names that went; the ones that came are in adds
	var newDirs []string
	for _, p := range creates {
		st, err := os.Lstat(p)
		if err != nil {
			continue
		}
		if _, known := ix.dirs[filepath.Dir(p)]; !known {
			continue // outside the index (parent excluded or not indexed)
		}
		if st.IsDir() && st.Mode()&os.ModeSymlink == 0 {
			if ix.exclude.skipDir(p) {
				continue
			}
			dirs, treeAdds := ix.addTreeLocked(p)
			newDirs = append(newDirs, dirs...)
			adds = append(adds, treeAdds...)
		} else if fa, ok := ix.addNameLocked(p); ok {
			adds = append(adds, fa)
		}
	}
	ix.dirty = true
	ix.flatChurn.Add(int64(churn + len(adds)))
	if ix.flat != nil {
		ix.flat.appendEntries(adds)
	}
	ix.mu.Unlock()
	ix.scheduleFlat()

	if w := ix.currentWatcher(); w != nil && !w.Recursive() {
		for _, d := range newDirs {
			if !ix.addDirWatch(d) {
				break
			}
		}
	}
	ix.post(&EventIndexChanged{})
}

func (ix *Index) currentWatcher() fsWatcher {
	ix.mu.RLock()
	defer ix.mu.RUnlock()
	return ix.watcher
}

// removeNameLocked drops p from its parent's names (swapping the last name
// into its slot so the other positions stay valid for the flat view) and
// reports whether p is a directory key (whose subtree the caller must drop
// too). The moved name, if any, is returned so the flat view can relearn
// its position.
func (ix *Index) removeNameLocked(p string) (isDir bool, moved *flatAdd) {
	parent, name := filepath.Dir(p), filepath.Base(p)
	if names, ok := ix.dirs[parent]; ok {
		if i := names.indexOf(name); i >= 0 {
			out, movedTo, movedName := names.removeAt(i)
			if movedTo >= 0 {
				moved = &flatAdd{dir: parent, name: string(movedName), nameIx: int32(movedTo)}
			}
			ix.dirs[parent] = out
			ix.count--
		}
	}
	_, isDir = ix.dirs[p]
	return isDir, moved
}

// addNameLocked adds p under its parent and returns the flat entry to
// append, or false if it was already there.
func (ix *Index) addNameLocked(p string) (flatAdd, bool) {
	parent, name := filepath.Dir(p), filepath.Base(p)
	names := ix.dirs[parent]
	if names.indexOf(name) >= 0 {
		return flatAdd{}, false
	}
	ni := names.count()
	ix.dirs[parent] = names.add(name)
	ix.count++
	return flatAdd{dir: parent, name: name, nameIx: int32(ni)}, true
}

// addTreeLocked indexes a new directory and everything below it, returning
// the directories added and the flat entries to append.
func (ix *Index) addTreeLocked(root string) ([]string, []flatAdd) {
	var added []string
	var adds []flatAdd
	if fa, ok := ix.addNameLocked(root); ok {
		adds = append(adds, fa)
	}
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if p != root && (ix.exclude.skipDir(p) || d.Type()&fs.ModeSymlink != 0) {
				return fs.SkipDir
			}
			if _, ok := ix.dirs[p]; !ok {
				ix.dirs[p] = nil
			}
			added = append(added, p)
		}
		if p != root {
			if fa, ok := ix.addNameLocked(p); ok {
				adds = append(adds, fa)
			}
		}
		return nil
	})
	return added, adds
}

// expandRoots turns the configured search_roots into directories: "*"
// stands for every fixed drive, "~" and environment variables are expanded,
// and roots inside other roots are dropped.
func expandRoots(roots []string) []string {
	var out []string
	for _, r := range roots {
		if strings.TrimSpace(r) == "*" {
			out = append(out, fixedDrives()...)
			continue
		}
		out = append(out, expandPath(r))
	}
	return outerRoots(out)
}

// outerRoots drops roots that lie inside another root (and duplicates), so
// ["~", "C:\\"] walks and watches the home directory only once.
func outerRoots(roots []string) []string {
	var out []string
	for i, r := range roots {
		r = filepath.Clean(r)
		inner := false
		for j, o := range roots {
			o = filepath.Clean(o)
			if j == i || (o == r && j > i) {
				continue
			}
			if o == r || strings.HasPrefix(foldPath(r), foldPath(withSep(o))) {
				inner = true
				break
			}
		}
		if !inner {
			out = append(out, r)
		}
	}
	return out
}

// foldPath lowercases a path where the file system ignores case.
func foldPath(p string) string {
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		return strings.ToLower(p)
	}
	return p
}

// withSep returns the directory with one trailing separator.
func withSep(dir string) string {
	return strings.TrimRight(dir, `\/`) + string(filepath.Separator)
}
