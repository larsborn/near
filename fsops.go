package main

import (
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// errCancelled is returned when the user aborts a long operation.
var errCancelled = errors.New("cancelled")

// progressFn reports the item being worked on and, for a file copy, the
// bytes done so far and the total (-1 when unknown); returning false cancels.
type progressFn func(item string, done, total int64) bool

// copyChunk is the block size for file copies; progress is reported and
// cancellation checked after every block.
const copyChunk = 4 << 20

// copyPace, when set, is called after every chunk; tests use it to make
// copies take a predictable time so queue states can be observed.
var copyPace func()

func isSubPath(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	if err != nil {
		return false
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false // "..foo" is a name like any other
	}
	return !filepath.IsAbs(rel)
}

// insideItself reports whether dst lies in the directory src, also when it
// is reached through a link: "into L", L pointing at src, never ends.
func insideItself(src, dst string) bool {
	if isSubPath(src, dst) {
		return true
	}
	rs, err := filepath.EvalSymlinks(src)
	if err != nil {
		return false
	}
	// dst need not exist yet; resolve the part of it that does.
	rest := ""
	for d := dst; ; {
		if rd, err := filepath.EvalSymlinks(d); err == nil {
			return isSubPath(rs, filepath.Join(rd, rest))
		}
		parent := filepath.Dir(d)
		if parent == d {
			return false
		}
		rest = filepath.Join(filepath.Base(d), rest)
		d = parent
	}
}

// copyFlags tune copyTree: Deref copies what symbolic links point to,
// KeepTimes preserves modification times. Overwrite replaces whatever is in
// the way; OnlyNewer replaces a file only when the source is newer, and is
// asked about every file, not once for the directory the files are in.
type copyFlags struct {
	Overwrite bool
	OnlyNewer bool
	Deref     bool
	KeepTimes bool
}

// replaces reports whether src may take the place of the existing dst.
func (f copyFlags) replaces(src, dst string) bool {
	return f.Overwrite || f.OnlyNewer && newerThan(src, dst)
}

// errDstExists is what a move reports for an entry it left alone because
// the destination has one already; merging a directory steps over it.
var errDstExists = errors.New("exists")

// copyTree copies a file, symlink or directory tree from src to dst.
func copyTree(src, dst string, flags copyFlags, progress progressFn) error {
	info, err := os.Lstat(src)
	if err != nil {
		return err
	}
	if flags.Deref && info.Mode()&os.ModeSymlink != 0 {
		if info, err = os.Stat(src); err != nil {
			return err
		}
	}
	if info.IsDir() && insideItself(src, dst) {
		return fmt.Errorf("cannot copy %s into itself", filepath.Base(src))
	}
	return copyNode(src, dst, info, flags, progress)
}

func copyNode(src, dst string, info os.FileInfo, flags copyFlags, progress progressFn) error {
	if !progress(src, -1, -1) {
		return errCancelled
	}
	if flags.Deref && info.Mode()&os.ModeSymlink != 0 {
		target, err := os.Stat(src)
		if err != nil {
			return nil // dangling link: nothing to copy
		}
		info = target
	}
	switch {
	case info.Mode()&os.ModeSymlink != 0:
		target, err := os.Readlink(src)
		if err != nil {
			return err
		}
		if di, err := os.Lstat(dst); err == nil {
			if !flags.replaces(src, dst) {
				return nil
			}
			if di.IsDir() {
				return fmt.Errorf("%s: a link cannot replace a directory", filepath.Base(dst))
			}
		}
		// The link is made beside the destination and takes its name only
		// once it exists: removing what is there first lost it whenever
		// the link could not be made (Windows without the privilege).
		part := filepath.Join(filepath.Dir(dst), partName())
		if err := os.Symlink(target, part); err != nil {
			return err
		}
		if err := os.Rename(part, dst); err != nil {
			os.Remove(part)
			return err
		}
		return nil
	case info.IsDir():
		if err := os.MkdirAll(dst, info.Mode().Perm()|0o700); err != nil {
			return err
		}
		des, err := os.ReadDir(src)
		if err != nil {
			return err
		}
		for _, de := range des {
			ci, err := de.Info()
			if err != nil {
				return err
			}
			if err := copyNode(filepath.Join(src, de.Name()), filepath.Join(dst, de.Name()), ci, flags, progress); err != nil {
				return err
			}
		}
		if flags.KeepTimes {
			return os.Chtimes(dst, info.ModTime(), info.ModTime())
		}
		return nil
	default:
		if isSpecial(info.Mode()) {
			// Opening a named pipe waits for someone to write to it, for
			// ever; a device has no end.
			return fmt.Errorf("%s is a pipe, socket or device and cannot be copied", filepath.Base(src))
		}
		if _, err := os.Lstat(dst); err == nil && !flags.replaces(src, dst) {
			return nil
		}
		return copyFile(src, dst, info, flags.KeepTimes, progress)
	}
}

// isSpecial reports whether a file is one that must not be read like a
// file: a named pipe, a socket or a device. (Not "everything that is not
// regular": on Windows that would include files kept in the cloud.)
func isSpecial(m os.FileMode) bool {
	return m&(os.ModeNamedPipe|os.ModeSocket|os.ModeDevice|os.ModeCharDevice) != 0
}

// copyPartPrefix marks the file a copy is written to until it is complete.
// The name does not include the destination's, which may already be as long
// as a file name is allowed to be.
const copyPartPrefix = ".near-part-"

// copyFile copies one file in blocks, reporting progress after each.
//
// The data goes to a temporary file beside the destination, which takes
// the destination's name only once everything is written. A copy that is
// cancelled or fails therefore leaves whatever was there before untouched:
// writing into the destination itself meant that giving up on an overwrite
// destroyed the old file and delivered no new one.
func copyFile(src, dst string, info os.FileInfo, keepTimes bool, progress progressFn) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := createPart(filepath.Dir(dst), info.Mode().Perm()|0o600)
	if err != nil {
		return err
	}
	part := out.Name()
	fail := func(err error) error {
		out.Close()
		os.Remove(part)
		return err
	}
	total := info.Size()
	buf := make([]byte, copyChunk)
	var done int64
	for {
		n, rerr := in.Read(buf)
		if n > 0 {
			if _, werr := out.Write(buf[:n]); werr != nil {
				return fail(werr)
			}
			done += int64(n)
			if copyPace != nil {
				copyPace()
			}
			if progress != nil && !progress(src, done, total) {
				return fail(errCancelled)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return fail(rerr)
		}
	}
	if err := out.Close(); err != nil {
		os.Remove(part)
		return err
	}
	// The source's time, then the real name.
	if keepTimes {
		_ = os.Chtimes(part, info.ModTime(), info.ModTime())
	}
	if err := os.Rename(part, dst); err != nil {
		os.Remove(part)
		return err
	}
	return nil
}

// moveTree renames src to dst, falling back to copy and delete across
// devices.
func moveTree(src, dst string, flags copyFlags, progress progressFn) error {
	if !progress(src, -1, -1) {
		return errCancelled
	}
	if di, err := os.Lstat(dst); err == nil {
		// The entry itself under another spelling — "foo.txt" to "FOO.TXT"
		// where case does not count — is a plain rename, whatever the
		// policy: nothing is in the way but the entry.
		if sameEntry(src, dst) {
			return os.Rename(src, dst)
		}
		// A link moved onto what it points to would replace the file by a
		// link to itself.
		if sameFile(src, dst) {
			return fmt.Errorf("%s is a link to %s", filepath.Base(src), filepath.Base(dst))
		}
		exists := fmt.Errorf("%s %w", filepath.Base(dst), errDstExists)
		if !flags.Overwrite && !flags.OnlyNewer {
			return exists
		}
		// Overwriting never means clearing the destination first. Two
		// directories are merged, as a copy merges them and as FAR does:
		// removing the one in the way took everything that existed only
		// there with it. A file is replaced by the rename below, which
		// is atomic, or by the copy, which writes beside it first.
		si, serr := os.Lstat(src)
		switch {
		case serr != nil:
			return serr
		case si.IsDir() && di.IsDir():
			return mergeMove(src, dst, flags, progress)
		case si.IsDir() != di.IsDir():
			return fmt.Errorf("%s: a file and a directory cannot replace each other", filepath.Base(dst))
		case !flags.replaces(src, dst):
			return exists // "Only newer", and this one is not
		}
	}
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	// Another volume: copy, then remove. The copy stands in for a rename,
	// so it keeps what a rename keeps — times, links as links — whatever
	// the dialog says about copies. Following links here dropped the
	// dangling ones, which the removal then deleted.
	flags.Overwrite, flags.KeepTimes, flags.Deref = true, true, false
	if err := copyTree(src, dst, flags, progress); err != nil {
		return err
	}
	return os.RemoveAll(src)
}

// errStayed is what a merging move reports when it moved what it was to
// move and files remain in the source because the destination's are not
// older. It is not a failure, but the source must not be removed.
var errStayed = errors.New("some files were not newer and stayed")

// mergeMove moves the contents of directory src into the existing directory
// dst, entry by entry, and removes src once it is empty. Entries that exist
// on both sides are overwritten (files) or merged in turn (directories);
// whatever exists only in dst stays.
func mergeMove(src, dst string, flags copyFlags, progress progressFn) error {
	des, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	stayed := false
	for _, de := range des {
		err := moveTree(filepath.Join(src, de.Name()), filepath.Join(dst, de.Name()), flags, progress)
		switch {
		case errors.Is(err, errDstExists), errors.Is(err, errStayed):
			// Not newer than what is there, here or further down: it
			// stays in the source, and so does every directory above it.
			stayed = true
		case err != nil:
			return err
		}
	}
	if stayed {
		return errStayed // the source still holds what was not moved
	}
	return os.Remove(src)
}

// newerThan reports whether src was modified after dst (true if dst is missing).
func newerThan(src, dst string) bool {
	ds, err := os.Stat(dst)
	if err != nil {
		return true
	}
	ss, err := os.Stat(src)
	return err == nil && ss.ModTime().After(ds.ModTime())
}

// sameEntry reports whether a and b name one directory entry: unlike
// sameFile it does not follow links, so a link and its target differ.
func sameEntry(a, b string) bool {
	ia, err1 := os.Lstat(a)
	ib, err2 := os.Lstat(b)
	return err1 == nil && err2 == nil && os.SameFile(ia, ib)
}

// partName returns a name for a file that is still being written.
func partName() string {
	return copyPartPrefix + strconv.FormatUint(rand.Uint64(), 36)
}

// createPart creates a new file in dir for a copy in progress. The mode
// goes through the process's umask like any created file's: setting it
// afterwards made every copy of a world-writable file world-writable.
func createPart(dir string, perm os.FileMode) (*os.File, error) {
	for {
		f, err := os.OpenFile(filepath.Join(dir, partName()), os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
		if !os.IsExist(err) {
			return f, err
		}
	}
}

func sameFile(a, b string) bool {
	ia, err1 := os.Stat(a)
	ib, err2 := os.Stat(b)
	return err1 == nil && err2 == nil && os.SameFile(ia, ib)
}

func deleteTree(path string, progress progressFn) error {
	if !progress(path, -1, -1) {
		return errCancelled
	}
	return os.RemoveAll(path)
}

// humanSize formats a byte count compactly ("12.3 M").
func humanSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	v := float64(n) / float64(div)
	suffix := "KMGTPE"[exp]
	if v >= 100 {
		return fmt.Sprintf("%.0f %c", v, suffix)
	}
	return fmt.Sprintf("%.1f %c", v, suffix)
}

// uniqueTempName returns a name in dir that does not exist yet.
func uniqueTempName(dir, base string, i int) string {
	for n := 0; ; n++ {
		name := fmt.Sprintf("%s.near-tmp-%d-%d", base, i, n)
		if _, err := os.Lstat(filepath.Join(dir, name)); os.IsNotExist(err) {
			return name
		}
	}
}

// renameMany applies a set of renames inside dir, using temporary names so
// that swaps and chains (a->b, b->c) work. Notes follow the entries.
func renameMany(dir string, pairs []renamePair, notesFile string) error {
	var tmp []string
	for i, p := range pairs {
		if p.Old == p.New {
			tmp = append(tmp, "")
			continue
		}
		t := uniqueTempName(dir, p.Old, i)
		if err := os.Rename(filepath.Join(dir, p.Old), filepath.Join(dir, t)); err != nil {
			// Nothing has its new name yet: put back what was moved aside,
			// so a rename that cannot happen changes nothing at all.
			for j, moved := range tmp {
				if moved == "" {
					continue
				}
				if back := os.Rename(filepath.Join(dir, moved), filepath.Join(dir, pairs[j].Old)); back != nil {
					// Say where it is rather than leave it to be found.
					err = fmt.Errorf("%w; %s is now called %s", err, pairs[j].Old, moved)
				}
			}
			return err
		}
		tmp = append(tmp, t)
	}
	// giveBack returns an entry that could not take its new name to its old
	// one, and says what happened to it. The old name can be taken by now
	// (another entry of the same batch was renamed to it); only then does
	// the temporary name stay, and the message names it.
	giveBack := func(i int, why string) error {
		old := filepath.Join(dir, pairs[i].Old)
		if _, err := os.Lstat(old); os.IsNotExist(err) {
			if os.Rename(filepath.Join(dir, tmp[i]), old) == nil {
				return fmt.Errorf("%s was not renamed: %s", pairs[i].Old, why)
			}
		}
		return fmt.Errorf("%s: %s; it is now called %s", pairs[i].Old, why, tmp[i])
	}
	var firstErr error
	var renamed []renamePair
	for i, p := range pairs {
		if tmp[i] == "" {
			continue
		}
		dst := filepath.Join(dir, p.New)
		if _, err := os.Lstat(dst); err == nil {
			// Target appeared meanwhile: never clobber it.
			if e := giveBack(i, p.New+" exists"); firstErr == nil {
				firstErr = e
			}
			continue
		}
		if err := os.Rename(filepath.Join(dir, tmp[i]), dst); err != nil {
			if e := giveBack(i, err.Error()); firstErr == nil {
				firstErr = e
			}
			continue
		}
		renamed = append(renamed, p)
	}
	renameNotes(dir, notesFile, renamed)
	return firstErr
}
