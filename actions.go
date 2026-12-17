package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
)

// ---------------------------------------------------------------- selection

func (a *App) selectPattern(selectIt bool) {
	verb := "Select"
	if !selectIt {
		verb = "Unselect"
	}
	a.input(verb+" by pattern", "Glob (*.txt), or re:<regex>:", "*", func(pat string) {
		pat = strings.TrimSpace(pat)
		if pat == "" {
			return
		}
		t := a.tab()
		var re *regexp.Regexp
		if strings.HasPrefix(pat, "re:") {
			var err error
			if re, err = regexp.Compile("(?i)" + pat[3:]); err != nil {
				a.setErr(err)
				return
			}
		}
		n := 0
		for _, e := range t.Entries {
			if e.IsUp {
				continue
			}
			var ok bool
			if re != nil {
				ok = re.MatchString(e.Name)
			} else {
				ok, _ = filepath.Match(strings.ToLower(pat), strings.ToLower(e.Name))
			}
			if !ok {
				continue
			}
			n++
			if selectIt {
				t.Selected[e.Name] = true
			} else {
				delete(t.Selected, e.Name)
			}
		}
		a.setStatus(fmt.Sprintf("%d entries matched", n))
	})
}

// ---------------------------------------------------------------- progress

// progress draws the box for a long-running synchronous operation
// (deleting, comparing) and returns false when the user pressed Esc
// meanwhile. Copies and moves use the transfer queue instead.
func (a *App) progress(title, item string, done, total int64) bool {
	if a.escPending() {
		a.lastProgress = time.Time{}
		return false
	}
	if item == a.lastProgressItem && time.Since(a.lastProgress) < 80*time.Millisecond {
		return true
	}
	a.lastProgress, a.lastProgressItem = time.Now(), item
	a.spinner++
	a.drawAll() // base screen without presenting it; the box goes on top, then one Show
	th := a.theme
	w := clampInt(a.w-10, 40, 76)
	h := 5
	x, y := a.center(w, h)
	spin := []string{"|", "/", "-", "\\"}[a.spinner%4]
	a.drawBox(x, y, w, h, th.Dialog, title+" "+spin)
	a.print(x+2, y+1, w-4, th.Dialog, fitRight(item, w-4))
	a.print(x+2, y+3, w-4, th.DialogHint, "Esc: cancel")
	a.screen.Show()
	return true
}

func fmtDuration(d time.Duration) string {
	d = d.Round(time.Second)
	h := int(d.Hours())
	m := int(d.Minutes()) % 60
	sec := int(d.Seconds()) % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, sec)
	}
	return fmt.Sprintf("%d:%02d", m, sec)
}

// ---------------------------------------------------------------- copy / move

func (a *App) copyOrMove(move bool) {
	t := a.tab()
	targets := t.Targets()
	if len(targets) == 0 {
		return
	}
	if t.Zip != nil {
		if move {
			a.setErr(fmt.Errorf("moving out of an archive is not possible; F5 extracts a copy"))
			return
		}
		a.copyMoveDialog(false, targets, a.other().diskDir(), func(dst string, opts copyOptions) {
			dst = strings.TrimSpace(dst)
			if dst == "" {
				return
			}
			a.extractTo(t, targets, userPath(a.other().diskDir(), dst), opts.Policy)
		})
		return
	}
	a.copyMoveDialog(move, targets, a.other().diskDir(), func(dst string, opts copyOptions) {
		dst = strings.TrimSpace(dst)
		if dst == "" {
			return
		}
		a.doCopyOrMove(t, targets, userPath(t.Path, dst), move, opts)
	})
}

// doCopyOrMove copies or moves targets to dst. opts.Policy is one of
// existingPolicies: "Ask" confirms when destinations exist, "Overwrite" and
// "Skip" decide for all, "Only newer" overwrites when the source is newer.
func (a *App) doCopyOrMove(tab *Tab, targets []Entry, dst string, move bool, opts copyOptions) {
	srcs := make([]transferSrc, len(targets))
	for i, e := range targets {
		srcs[i] = transferSrc{path: filepath.Join(tab.Path, e.Name), name: e.Name}
	}
	a.transferPaths(srcs, dst, move, opts, func(t *transfer) {
		if !opts.KeepSelection {
			tab.Selected = map[string]bool{}
		}
	})
}

// transferSrc is one entry to copy or move: its full path, and the name it
// is called by in messages (a search result's relative path, say).
type transferSrc struct{ path, name string }

// transferPaths is doCopyOrMove for entries given by path, which need not
// share a directory (files pasted from Explorer). starting is called with
// the transfer just before it is queued, and may be nil.
func (a *App) transferPaths(srcs []transferSrc, dst string, move bool, opts copyOptions, starting func(*transfer)) {
	policy := opts.Policy
	dstIsDir := isDir(dst)
	if len(srcs) > 1 && !dstIsDir {
		a.confirm("Destination does not exist", []string{"Create directory " + fitRight(dst, 50) + "?"}, []string{"Create", "Cancel"}, func(r int) {
			if r != 0 {
				return
			}
			if err := os.MkdirAll(dst, 0o755); err != nil {
				a.setErr(err)
				return
			}
			a.transferPaths(srcs, dst, move, opts, starting)
		})
		return
	}
	// Destination path per entry.
	type job struct{ src, dst, name string }
	var jobs []job
	var conflicts []conflict
	for _, s := range srcs {
		src := s.path
		d := dst
		if dstIsDir {
			// Search results are named by their relative path; copy the
			// entry itself, not the directories above it.
			d = filepath.Join(dst, filepath.Base(src))
		}
		if di, err := os.Lstat(d); err == nil && !sameFile(src, d) {
			si, _ := os.Lstat(src) // nil is fine: the box then shows what it can
			conflicts = append(conflicts, conflict{name: filepath.Base(d), path: d, dst: di, src: si})
		}
		jobs = append(jobs, job{src, d, s.name})
	}
	// Search results from different directories can share a name, and
	// would then be written to one destination, each over the one before:
	// with a move, all but the last were gone.
	taken := map[string]string{}
	for _, j := range jobs {
		k := foldPath(filepath.Clean(j.dst))
		if first, dup := taken[k]; dup {
			a.setErr(fmt.Errorf("%s and %s would both become %s; nothing was done", first, j.name, filepath.Base(j.dst)))
			return
		}
		taken[k] = j.name
	}
	run := func(overwriteAll bool) {
		t := &transfer{move: move, flags: copyFlags{Overwrite: overwriteAll, Deref: opts.Deref, KeepTimes: opts.KeepTimes},
			policy: policy, notes: a.cfg.NotesFile}
		for _, j := range jobs {
			t.jobs = append(t.jobs, transferJob{src: j.src, dst: j.dst, name: j.name})
		}
		if starting != nil {
			starting(t)
		}
		a.startTransfer(t, opts.Background)
	}
	switch policy {
	case "Overwrite":
		run(true)
	case "Skip", "Only newer":
		run(false)
	default: // Ask
		if len(conflicts) > 0 {
			a.confirm("Destination exists", a.conflictLines(conflicts),
				[]string{"Overwrite", "Skip existing", "Cancel"}, func(r int) {
					switch r {
					case 0:
						run(true)
					case 1:
						run(false)
					}
				})
			return
		}
		run(false)
	}
}

// ---------------------------------------------------------------- rename / mkdir / delete

// copyAsCurrent is FAR's Shift+F5: copy the entry under the cursor to
// another name beside it. The counterpart of Shift+F6, which renames it
// instead, so it works the same way — the cursor entry whatever is
// selected, and the selection is left alone afterwards. A path may be
// typed instead of a bare name, relative to the entry's own directory.
func (a *App) copyAsCurrent() {
	if a.inArchive("copying to a new name") {
		return
	}
	t := a.tab()
	e := t.Current()
	if e == nil || e.IsUp {
		return
	}
	src := filepath.Join(t.Path, e.Name)
	dir, old := t.Path, e.Name
	if t.Find != nil {
		// A search result is named by its relative path; copy it beside itself.
		dir, old = filepath.Join(t.Path, filepath.Dir(e.Name)), filepath.Base(e.Name)
	}
	title := "Copy"
	if e.IsDir {
		title = "Copy directory"
	}
	a.input(title, "Copy "+fitRight(old, 40)+" to:", old, func(name string) {
		name = strings.TrimSpace(name)
		if name == "" {
			return
		}
		dst := userPath(dir, name)
		// Copying a file onto itself would truncate it. An existing
		// directory is fine: the entry is then copied into it, as with F5.
		if sameFile(src, dst) && !isDir(dst) {
			a.setErr(fmt.Errorf("%s is the entry being copied", name))
			return
		}
		a.doCopyOrMove(t, []Entry{*e}, dst, false, copyOptions{KeepTimes: true, KeepSelection: true})
	})
}

func (a *App) renameCurrent() {
	if a.inArchive("renaming") {
		return
	}
	t := a.tab()
	e := t.Current()
	if e == nil || e.IsUp {
		return
	}
	dir, old := t.Path, e.Name
	if t.Find != nil {
		// A search result is named by its relative path; rename it in place.
		dir, old = filepath.Join(t.Path, filepath.Dir(e.Name)), filepath.Base(e.Name)
	}
	a.input("Rename", "New name:", old, func(name string) {
		name = strings.TrimSpace(name)
		if name == "" || name == old {
			return
		}
		if strings.ContainsAny(name, `/\`) {
			a.setErr(fmt.Errorf("name must not contain path separators"))
			return
		}
		// Renaming onto something that is already there would destroy it,
		// so it has to be asked for — with the same comparison the copy
		// box shows, because a one-line status message is easy to miss
		// when the two names differ by a single letter. OK is the default
		// button, so Enter does nothing.
		if di, err := os.Lstat(filepath.Join(dir, name)); err == nil && !sameEntry(filepath.Join(dir, old), filepath.Join(dir, name)) {
			si, _ := os.Lstat(filepath.Join(dir, old))
			lines := a.conflictLines([]conflict{{name: name, path: filepath.Join(dir, name), dst: di, src: si}})
			buttons := []string{"OK", "Overwrite"}
			switch {
			case di.IsDir():
				// Overwriting would mean deleting a whole tree, which is
				// not what anyone means by renaming a file.
				buttons = []string{"OK"}
				lines = append(lines, "", "A directory of that name is in the way; nothing was renamed.")
			case a.renameUsesTrash(dir):
				lines = append(lines, "", "Overwrite moves the entry in the way to the "+trashName+" first.")
			default:
				lines = append(lines, "", "Overwrite deletes the entry in the way for good.")
			}
			a.confirm("Name already taken", lines, buttons, func(r int) {
				if r == 1 {
					a.renameOver(t, dir, old, name)
				}
			})
			return
		}
		if err := renameMany(dir, []renamePair{{Old: old, New: name}}, a.cfg.NotesFile); err != nil {
			a.setErr(err)
		}
		a.reloadAll()
		t.SetCursorOn(name)
	})
}

// renameOver renames old to name when something is already called that.
// renameMany is built never to clobber, so the entry in the way is
// removed first — to the Recycle Bin when deletes go there, which is what
// makes overwriting by rename recoverable.
// renameUsesTrash says whether overwriting by a rename in dir puts the
// entry in the way into the Recycle Bin. Where there is none the shell would
// delete it for good while the box promised the bin, so it is the permanent
// way there, and the box says so
// (decisions/no-recycle-bin-means-a-permanent-delete-that-asks.md).
func (a *App) renameUsesTrash(dir string) bool {
	return a.cfg.DeleteToTrash && trashAvailable(dir)
}

// renameReplacing renames src onto an existing file dst in one step. Windows
// refuses to replace a read-only file, which deleting it first used to get
// round; the attribute is cleared for the attempt and put back if it fails.
func renameReplacing(src, dst string) error {
	err := os.Rename(src, dst)
	if err == nil {
		return nil
	}
	fi, serr := os.Lstat(dst)
	if serr != nil || !fi.Mode().IsRegular() || fi.Mode().Perm()&0o200 != 0 {
		return err
	}
	if os.Chmod(dst, fi.Mode().Perm()|0o200) != nil {
		return err
	}
	if err := os.Rename(src, dst); err != nil {
		_ = os.Chmod(dst, fi.Mode().Perm())
		return err
	}
	return nil
}

func (a *App) renameOver(t *Tab, dir, old, name string) {
	victim := absPath(filepath.Join(dir, name))
	if a.renameUsesTrash(dir) {
		if err := trashPaths([]string{victim}); err != nil {
			a.setErr(fmt.Errorf("%s could not go to the %s: %v", name, trashName, err))
			return
		}
		deleteNote(dir, name, a.cfg.NotesFile)
		if err := renameMany(dir, []renamePair{{Old: old, New: name}}, a.cfg.NotesFile); err != nil {
			a.setErr(err)
		}
	} else {
		// Without the Recycle Bin the rename itself replaces the file, in
		// one step. Deleting first lost it whenever the rename then
		// failed.
		if err := renameReplacing(filepath.Join(dir, old), victim); err != nil {
			a.setErr(err)
			return
		}
		deleteNote(dir, name, a.cfg.NotesFile)
		renameNotes(dir, a.cfg.NotesFile, []renamePair{{Old: old, New: name}})
	}
	a.reloadAll()
	t.SetCursorOn(name)
}

func (a *App) makeDir() {
	if a.inArchive("creating a directory") {
		return
	}
	t := a.tab()
	a.input("Create directory", "Name:", "", func(name string) {
		name = strings.TrimSpace(name)
		if name == "" {
			return
		}
		full := userPath(t.Path, name)
		if err := os.MkdirAll(full, 0o755); err != nil {
			a.setErr(err)
			return
		}
		a.reloadAll()
		t.SetCursorOn(strings.Split(name, string(filepath.Separator))[0])
	})
}

func (a *App) deleteSelected(permanent bool) {
	if a.inArchive("deleting") {
		return
	}
	t := a.tab()
	targets := t.Targets()
	if len(targets) == 0 {
		return
	}
	// Where there is no Recycle Bin the shell deletes for good without a
	// word, and NEAR then said "moved to the Recycle Bin". Such a delete
	// is what it is: permanent, and asked about even when deletes are not.
	noBin := !permanent && !trashAvailable(t.Path)
	if noBin {
		permanent = true
	}
	run := func() {
		var err error
		done := 0
		if permanent {
			for _, e := range targets {
				full := filepath.Join(t.Path, e.Name)
				if err = deleteTree(full, func(item string, _, _ int64) bool { return a.progress("Deleting", item, -1, -1) }); err != nil {
					break
				}
				a.deleteNoteOf(t, e.Name)
				done++
			}
		} else {
			var paths []string
			for _, e := range targets {
				paths = append(paths, filepath.Join(t.Path, e.Name))
			}
			a.progress("Moving to the "+trashName, fitLeft(targets[0].Name, 60), -1, -1)
			if err = trashPaths(paths); err == nil {
				for _, e := range targets {
					a.deleteNoteOf(t, e.Name)
				}
				done = len(targets)
			} else {
				// The Recycle Bin may have taken some of them: those are
				// gone, and their notes go with them.
				for _, e := range targets {
					if _, serr := os.Lstat(filepath.Join(t.Path, e.Name)); os.IsNotExist(serr) {
						a.deleteNoteOf(t, e.Name)
						done++
					}
				}
			}
		}
		t.Selected = map[string]bool{}
		a.reloadAll()
		switch {
		case err != nil:
			a.setErr(fmt.Errorf("delete: %v (%d done)", err, done))
		case permanent:
			a.setStatus(fmt.Sprintf("Deleted %d entries", done))
		default:
			a.setStatus(fmt.Sprintf("Moved %d entries to the %s", done, trashName))
		}
	}
	if !a.cfg.ConfirmDelete && !noBin {
		run()
		return
	}
	lines := []string{}
	for i, e := range targets {
		if i == 8 {
			lines = append(lines, fmt.Sprintf("… and %d more", len(targets)-8))
			break
		}
		n := e.Name
		if e.IsDir {
			n += string(filepath.Separator)
		}
		lines = append(lines, "  "+n)
	}
	title := fmt.Sprintf("Move %d entries to the %s?", len(targets), trashName)
	button := "Move"
	if permanent {
		title = fmt.Sprintf("Delete %d entries permanently?", len(targets))
		button = "Delete"
	}
	if noBin {
		lines = append(lines, "", "There is no "+trashName+" here: what is deleted is gone.")
	}
	a.confirm(title, lines, []string{button, "Cancel"}, func(r int) {
		if r == 0 {
			run()
		}
	})
}

// ---------------------------------------------------------------- notes

// deleteNoteOf removes the note of an entry of t that no longer exists.
func (a *App) deleteNoteOf(t *Tab, entry string) {
	dir, name := t.where(entry)
	deleteNote(dir, name, a.cfg.NotesFile)
}

func (a *App) editNote() {
	if a.inArchive("editing a note") {
		return
	}
	t := a.tab()
	e := t.Current()
	if e == nil || e.IsUp {
		return
	}
	// A search result is named by its relative path; its note belongs to
	// the directory it is in, under its own name, like any other entry's.
	dir, name := t.where(e.Name)
	notes, err := readNotes(dir, a.cfg.NotesFile)
	if err != nil {
		// Writing over notes that could not be read would lose them all.
		a.setErr(fmt.Errorf("the notes here cannot be read: %v", err))
		return
	}
	a.textDialog("Note for "+fitLeft(name, 40), notes[name], func(text string) {
		notes, err := readNotes(dir, a.cfg.NotesFile)
		if err != nil {
			a.setErr(err)
			return
		}
		if strings.TrimSpace(text) == "" {
			delete(notes, name)
		} else {
			notes[name] = text
		}
		if err := saveNotes(dir, a.cfg.NotesFile, notes); err != nil {
			a.setErr(err)
			return
		}
		a.dirs.drop(dir) // a cached listing of a network drive carries the notes
		if t.Find == nil {
			t.Notes = notes
		}
		if strings.TrimSpace(text) == "" {
			a.setStatus("Note removed")
		} else {
			a.setStatus("Note saved")
		}
	})
}

// ---------------------------------------------------------------- menus

// openMenu shows a menu at the top level; Esc closes it.
func (a *App) openMenu(m *Menu) *ListDialog { return a.openMenuLevel(m, nil) }

// openMenuLevel shows one level of a menu. back, when set, reopens the
// level above, so that Esc (and Left) step out one menu at a time instead
// of closing the lot.
func (a *App) openMenuLevel(m *Menu, back func()) *ListDialog {
	items := make([]ListItem, 0, len(m.Items))
	for i, it := range m.Items {
		if it.Title == "-" || it.Title == "---" {
			items = append(items, ListItem{Sep: true, Data: i})
			continue
		}
		var hk rune
		if it.Hotkey != "" {
			hk = []rune(it.Hotkey)[0]
		}
		right := ""
		if it.Submenu != "" {
			right = "▸"
		}
		items = append(items, ListItem{Label: it.Title, Hotkey: hk, Right: right, Sub: it.Submenu != "", Data: i})
	}
	name := m.Name // by name: editing may reallocate a.cfg.Menus, making m stale
	// Reopening this very level, for a submenu to come back to and for the
	// editing keys to use after they changed something.
	here := func() {
		if again := a.cfg.menu(name); again != nil {
			a.openMenuLevel(again, back)
		}
	}
	d := a.list(name, items, func(_ int, li ListItem) {
		it := m.Items[li.Data.(int)]
		if it.Submenu != "" {
			sub := a.cfg.menu(it.Submenu)
			if sub == nil {
				a.setErr(fmt.Errorf("no menu named %q", it.Submenu))
				return
			}
			a.openMenuLevel(sub, here)
			return
		}
		if it.Command == "" {
			return
		}
		a.runMenuItem(it)
	})
	d.Menu = true
	d.Hint = "Ins Del F4 Alt+F4 Ctrl+Up Ctrl+Down"
	if back != nil {
		d.Hint += "   Esc: back"
		d.OnClose = back
	}
	d.OnKey = func(a *App, d *ListDialog, ev *tcell.EventKey) bool { return a.userMenuKey(name, back, d, ev) }
	return d
}

func (a *App) showMenuList() {
	if len(a.cfg.Menus) == 0 {
		a.setStatus("No menus defined in " + a.cfg.path)
		return
	}
	var items []ListItem
	for i, m := range a.cfg.Menus {
		items = append(items, ListItem{Label: m.Name, Right: normKey(m.Key), Data: i})
	}
	d := a.list("Menus", items, func(_ int, li ListItem) {
		a.openMenu(&a.cfg.Menus[li.Data.(int)])
	})
	d.Searchable = true
	where := a.cfg.path
	if _, err := os.Stat(a.menusFile()); err == nil {
		where = a.menusFile()
	}
	d.Hint = "Menus are defined in " + fitRight(where, 50)
}

func (a *App) showSortMenu() {
	t := a.tab()
	var items []ListItem
	for i, n := range sortNames {
		r := ""
		if SortMode(i) == t.Sort {
			r = "•"
		}
		items = append(items, ListItem{Label: n, Hotkey: []rune(n)[0], Right: r, Data: i})
	}
	items = append(items, ListItem{Sep: true})
	rev := ""
	if t.SortRev {
		rev = "•"
	}
	items = append(items, ListItem{Label: "Reverse order", Hotkey: 'r', Right: rev, Data: -1})
	d := a.list("Sort by", items, func(_ int, li ListItem) {
		if i := li.Data.(int); i < 0 {
			t.SortRev = !t.SortRev
		} else {
			t.Sort = SortMode(i)
		}
		a.loadTab(t)
	})
	d.Cursor = int(t.Sort)
}

func (a *App) showLocations() {
	var items []ListItem
	for _, l := range listLocations() {
		items = append(items, ListItem{Label: l.Name, Right: "", Data: l.Path})
	}
	home, _ := os.UserHomeDir()
	items = append(items, ListItem{Sep: true}, ListItem{Label: "Home", Hotkey: '~', Right: fitRight(home, 30), Data: home})
	for _, b := range a.cfg.Bookmarks {
		p := expandPath(b.Path)
		if p == home {
			continue
		}
		items = append(items, ListItem{Label: b.Name, Right: fitRight(p, 30), Data: p})
	}
	items = append(items, ListItem{Sep: true})
	for i, p := range a.panels {
		for j, tab := range p.Tabs {
			side := "left"
			if i == 1 {
				side = "right"
			}
			items = append(items, ListItem{Label: fmt.Sprintf("%s tab %d", side, j+1), Right: fitRight(tab.Path, 36), Data: tab.Path})
		}
	}
	d := a.list("Locations", items, func(_ int, li ListItem) {
		if err := a.navigate(a.tab(), li.Data.(string), ""); err != nil {
			a.setErr(err)
		}
	})
	d.Searchable = true
	d.Width = clampInt(a.w-10, 40, 78)
}

// ---------------------------------------------------------------- view / edit

func (a *App) viewCurrent() {
	t := a.tab()
	e := t.Current()
	if e == nil || e.IsUp || e.IsDir {
		return
	}
	if t.Zip != nil {
		tmp, err := a.zipCopyOut(t.Zip, t.Zip.inner(e.Name))
		if err != nil {
			a.setErr(err)
			return
		}
		a.viewFile(tmp)
		return
	}
	a.viewFile(filepath.Join(t.Path, e.Name))
}

func (a *App) viewFile(full string) {
	v, err := newFileViewer(full)
	if err != nil {
		a.setErr(err)
		return
	}
	// Carry over what was last looked for inside files: the hits are marked
	// at once after a Find file content search, the view opens on the first
	// of them, and F7 offers the same text again.
	if v.query = a.lastContentSearch; v.query != "" {
		v.find(a, 0)
	}
	a.fileHistory = pushHistory(a.fileHistory, full, historyMax)
	a.push(v)
}

func (a *App) editCurrent() {
	if a.inArchive("editing") {
		return
	}
	t := a.tab()
	e := t.Current()
	if e == nil || e.IsUp || e.IsDir {
		return
	}
	a.editFile(filepath.Join(t.Path, e.Name))
}
