package main

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Browsing inside a zip archive. A tab with Zip != nil lists one directory
// inside an archive instead of one on disk. The archive is never written
// to: everything that would change it is refused, while files can be
// looked at, opened through a temporary copy, and extracted to the other
// panel.

// zipItem is one entry of an archive, named by its full path inside it.
type zipItem struct {
	name  string // slash separated, no leading or trailing slash
	isDir bool
	size  int64
	mod   time.Time
}

// zipState is what a tab needs to show a place inside an archive.
type zipState struct {
	archive string    // the .zip on disk
	dir     string    // directory inside it, "" at the root
	items   []zipItem // the whole archive, read once when entering
}

// isZipName reports whether a file is an archive NEAR can browse. Only
// plain .zip: other zip-based formats (.docx, .jar) belong to the programs
// that own them, and Enter should hand those over as before.
func isZipName(name string) bool {
	return strings.EqualFold(filepath.Ext(name), ".zip")
}

// label is the panel's path row: the archive followed by the place inside
// it, so it reads like a path.
func (z *zipState) label() string {
	if z.dir == "" {
		return z.archive
	}
	return filepath.Join(z.archive, filepath.FromSlash(z.dir))
}

// readZip lists an archive, adding the directories that are only implied
// by the names of the files in them.
func readZip(archive string) ([]zipItem, error) {
	r, err := zip.OpenReader(archive)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	var items []zipItem
	dirs := map[string]bool{}
	add := func(it zipItem) {
		if it.isDir {
			if dirs[it.name] {
				return
			}
			dirs[it.name] = true
		}
		items = append(items, it)
	}
	for _, f := range r.File {
		name := zipName(f)
		if name == "" || name == "." || name == ".." || strings.HasPrefix(name, "../") {
			continue // nothing outside the archive's own tree
		}
		isDir := f.FileInfo().IsDir()
		// Every directory above it exists even when the archive does not
		// say so.
		for p := path.Dir(name); p != "." && p != "/"; p = path.Dir(p) {
			add(zipItem{name: p, isDir: true, mod: f.Modified})
		}
		add(zipItem{name: name, isDir: isDir, size: int64(f.UncompressedSize64), mod: f.Modified})
	}
	return items, nil
}

// list returns the entries of the current directory inside the archive.
func (z *zipState) list() []Entry {
	prefix := ""
	if z.dir != "" {
		prefix = z.dir + "/"
	}
	var out []Entry
	for _, it := range z.items {
		if !strings.HasPrefix(it.name, prefix) {
			continue
		}
		rest := it.name[len(prefix):]
		if rest == "" || strings.Contains(rest, "/") {
			continue // deeper down, shown when that directory is opened
		}
		mode := os.FileMode(0o644)
		if it.isDir {
			mode |= os.ModeDir
		}
		out = append(out, Entry{Name: rest, IsDir: it.isDir, Size: it.size, ModTime: it.mod, Mode: mode})
	}
	sort.Slice(out, func(i, j int) bool { return naturalCompare(out[i].Name, out[j].Name) < 0 })
	return out
}

// find returns the item with the given path inside the archive.
func (z *zipState) find(name string) (zipItem, bool) {
	for _, it := range z.items {
		if it.name == name {
			return it, true
		}
	}
	return zipItem{}, false
}

// inner is the full path inside the archive of an entry of the current
// directory.
func (z *zipState) inner(name string) string {
	if z.dir == "" {
		return name
	}
	return z.dir + "/" + name
}

// ---------------------------------------------------------------- panel

// enterArchive opens an archive in a panel.
func (a *App) enterArchive(t *Tab, archive string) {
	items, err := readZip(archive)
	if err != nil {
		a.setErr(fmt.Errorf("%s: %v", filepath.Base(archive), err))
		return
	}
	if cur := t.Current(); cur != nil {
		t.posMem[t.Path] = cur.Name
	}
	t.Zip = &zipState{archive: archive, items: items}
	t.Path = archive
	t.Find = nil
	t.Cursor, t.Top = 0, 0
	t.Selected = map[string]bool{}
	a.applyZip(t)
	a.setStatus(fmt.Sprintf("%s: %d entries, read only", filepath.Base(archive), len(items)))
}

// leaveArchive returns to the directory the archive is in.
func (a *App) leaveArchive(t *Tab) {
	z := t.Zip
	t.Zip = nil
	dir, name := filepath.Split(z.archive)
	t.Path = filepath.Clean(dir)
	if !a.loadTab(t) {
		// The directory was not read (Esc in the slow-directory box): the
		// panel still lists the archive, so it stays in it. Left as a
		// directory, "docs" in the archive passed for "docs" beside it.
		t.Zip, t.Path = z, z.archive
		return
	}
	t.Cursor, t.Top = 0, 0
	t.Selected = map[string]bool{}
	t.SetCursorOn(name)
}

// zipGoTo moves to a directory inside the archive ("" is its root).
func (a *App) zipGoTo(t *Tab, dir string) {
	if cur := t.Current(); cur != nil {
		t.posMem[t.Zip.label()] = cur.Name
	}
	t.Zip.dir = dir
	t.Cursor, t.Top = 0, 0
	t.Selected = map[string]bool{}
	a.applyZip(t)
	if name := t.posMem[t.Zip.label()]; name != "" {
		t.SetCursorOn(name)
	}
}

// applyZip installs the current archive directory as the tab's listing.
func (a *App) applyZip(t *Tab) {
	t.Apply(t.Zip.list(), nil, nil)
	t.CachedAt = time.Time{}
}

// zipUp goes one level up inside the archive, or out of it at the root.
func (a *App) zipUp(t *Tab) {
	if t.Zip.dir == "" {
		a.leaveArchive(t)
		return
	}
	up := path.Dir(t.Zip.dir)
	if up == "." || up == "/" {
		up = ""
	}
	a.zipGoTo(t, up)
}

// diskDir is the directory a panel stands for on disk: inside an archive
// that is the directory the archive itself is in, so a copy aimed at the
// other panel lands somewhere real instead of inside a file.
func (t *Tab) diskDir() string {
	if t.Zip != nil {
		return filepath.Dir(t.Zip.archive)
	}
	return t.Path
}

// inArchive reports whether the active panel is inside an archive, and
// says so when it is: the archive cannot be changed.
func (a *App) inArchive(what string) bool {
	if a.tab().Zip == nil {
		return false
	}
	a.setErr(fmt.Errorf("%s is not possible inside an archive", what))
	return true
}

// ---------------------------------------------------------------- files

// zipTempDir is where files taken out of an archive to be looked at are
// put; it is removed when NEAR quits.
var zipTempDir string

func (a *App) zipTemp() (string, error) {
	if zipTempDir != "" {
		return zipTempDir, nil
	}
	d, err := os.MkdirTemp("", "near-zip-")
	if err != nil {
		return "", err
	}
	zipTempDir = d
	return d, nil
}

// cleanZipTemp removes the extracted copies; NEAR calls it when quitting.
func cleanZipTemp() {
	if zipTempDir != "" {
		_ = os.RemoveAll(zipTempDir)
		zipTempDir = ""
	}
}

// zipName is an entry's path as NEAR shows it: forward slashes, cleaned,
// nothing leading or trailing.
func zipName(f *zip.File) string {
	return strings.Trim(path.Clean(strings.ReplaceAll(f.Name, `\`, "/")), "/")
}

// extractFile writes one entry of an open archive to dst. Like a copy it
// goes to a temporary file first, so an extraction that fails half way
// leaves a file that was already there as it was.
func extractFile(f *zip.File, dst string) error {
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.CreateTemp(filepath.Dir(dst), copyPartPrefix+"*")
	if err != nil {
		return err
	}
	part := out.Name()
	if _, err := io.Copy(out, rc); err != nil {
		out.Close()
		os.Remove(part)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(part)
		return err
	}
	_ = os.Chmod(part, 0o644)
	_ = os.Chtimes(part, f.Modified, f.Modified)
	if err := os.Rename(part, dst); err != nil {
		os.Remove(part)
		return err
	}
	return nil
}

// extractOne writes one file out of an archive to dst.
func extractOne(archive, name, dst string) error {
	r, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer r.Close()
	for _, f := range r.File {
		if zipName(f) == name && !f.FileInfo().IsDir() {
			return extractFile(f, dst)
		}
	}
	return fmt.Errorf("%s is not in the archive", name)
}

// zipCopyOut extracts one file to the temporary directory and returns the
// copy's path, so it can be viewed or opened.
func (a *App) zipCopyOut(z *zipState, name string) (string, error) {
	dir, err := a.zipTemp()
	if err != nil {
		return "", err
	}
	dst := filepath.Join(dir, filepath.FromSlash(name))
	if err := extractOne(z.archive, name, dst); err != nil {
		return "", err
	}
	return dst, nil
}

// zipInfo lets an archive entry stand where a file's os.FileInfo is wanted,
// so the "Destination exists" box can compare the two.
type zipInfo struct{ it zipItem }

func (z zipInfo) Name() string       { return path.Base(z.it.name) }
func (z zipInfo) Size() int64        { return z.it.size }
func (z zipInfo) ModTime() time.Time { return z.it.mod }
func (z zipInfo) IsDir() bool        { return z.it.isDir }
func (z zipInfo) Sys() any           { return nil }
func (z zipInfo) Mode() os.FileMode {
	if z.it.isDir {
		return os.ModeDir | 0o755
	}
	return 0o644
}

// zipJob is one entry to extract and where it goes.
type zipJob struct {
	it  zipItem
	rel string // its path below the directory being extracted from
	out string
}

// zipPlan lists what extracting the targets into dst writes: the entries
// themselves and, for directories, everything below them.
func zipPlan(z *zipState, targets []Entry, dst string) []zipJob {
	base := z.dir
	if base != "" {
		base += "/"
	}
	var plan []zipJob
	for _, e := range targets {
		inner := z.inner(e.Name)
		for _, it := range z.items {
			if it.name == inner || strings.HasPrefix(it.name, inner+"/") {
				rel := strings.TrimPrefix(it.name, base)
				plan = append(plan, zipJob{it: it, rel: rel, out: filepath.Join(dst, filepath.FromSlash(rel))})
			}
		}
	}
	return plan
}

// extractTo extracts the targets into dst under the copy dialog's policy
// for files that are already there. "Ask" shows the same comparison a copy
// does; extraction used to overwrite whatever was in the way without a word.
func (a *App) extractTo(t *Tab, targets []Entry, dst, policy string) {
	plan := zipPlan(t.Zip, targets, dst)
	var conflicts []conflict
	for _, j := range plan {
		if j.it.isDir {
			continue
		}
		if di, err := os.Lstat(j.out); err == nil {
			conflicts = append(conflicts, conflict{name: filepath.Base(j.out), path: j.out, dst: di, src: zipInfo{j.it}})
		}
	}
	run := func(policy string) {
		if err := os.MkdirAll(dst, 0o755); err != nil {
			a.setErr(err)
			return
		}
		a.extractPlan(t, plan, dst, policy)
	}
	switch policy {
	case "Overwrite", "Skip", "Only newer":
		run(policy)
	default: // Ask
		if len(conflicts) == 0 {
			run("Skip")
			return
		}
		a.confirm("Destination exists", a.conflictLines(conflicts),
			[]string{"Overwrite", "Skip existing", "Cancel"}, func(r int) {
				switch r {
				case 0:
					run("Overwrite")
				case 1:
					run("Skip")
				}
			})
	}
}

// extractPlan writes the planned entries, reporting progress and stopping
// on Esc. The archive is opened once for all of them.
func (a *App) extractPlan(t *Tab, plan []zipJob, dst, policy string) {
	r, err := zip.OpenReader(t.Zip.archive)
	if err != nil {
		a.setErr(err)
		return
	}
	defer r.Close()
	files := make(map[string]*zip.File, len(r.File))
	for _, f := range r.File {
		if !f.FileInfo().IsDir() {
			files[zipName(f)] = f
		}
	}
	done, kept, failed := 0, 0, 0
	var lastErr error
	fail := func(err error) {
		failed++
		lastErr = err
	}
	for _, j := range plan {
		// An archive may name entries that climb out of the destination.
		if !underAnyRoot(j.out, []string{dst}) {
			fail(fmt.Errorf("%s points outside the destination", j.rel))
			continue
		}
		if j.it.isDir {
			if err := os.MkdirAll(j.out, 0o755); err != nil {
				fail(err)
			}
			continue
		}
		if di, err := os.Lstat(j.out); err == nil {
			if policy == "Skip" || policy == "Only newer" && !j.it.mod.After(di.ModTime()) {
				kept++
				continue
			}
		}
		if !a.progress("Extracting", j.rel, -1, -1) {
			a.setStatus(fmt.Sprintf("Extraction stopped: %d files written", done))
			a.reloadAll()
			return
		}
		f := files[j.it.name]
		if f == nil {
			fail(fmt.Errorf("%s is not in the archive", j.it.name))
			continue
		}
		if err := extractFile(f, j.out); err != nil {
			fail(err)
			continue
		}
		done++
	}
	t.Selected = map[string]bool{}
	a.reloadAll()
	if failed > 0 {
		a.setErr(fmt.Errorf("extracted %d files, %d failed: %v", done, failed, lastErr))
		return
	}
	msg := fmt.Sprintf("Extracted %d files to %s", done, fitRight(dst, 50))
	if kept > 0 {
		msg += fmt.Sprintf(", %d already there left alone", kept)
	}
	a.setStatus(msg)
}
