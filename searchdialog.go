package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/mattn/go-runewidth"
)

// SearchDialog is the Everything-like file name search over the index.
// Searches run in a goroutine so typing is never held up; each result
// carries the generation of the query it answers and stale ones are dropped.
type SearchDialog struct {
	edit    *LineEdit
	results []string
	total   int
	capped  bool
	cursor  int
	top     int
	last    string // query the shown results belong to
	indexN  int    // index size when the results were computed
	gen     int    // generation of the latest query
	busy    bool   // a search is running
	pending bool   // the query changed while a search was running
	note    string // what the last action did, shown in the footer
	box     rect   // where the dialog was drawn, for the mouse
	listTop int    // screen row of the first result

	// Size and time of the rows drawn, filled in as they are needed and
	// kept until the results change: the index holds names only, so this
	// is the one place that has to touch the disk, and it must not do it
	// again on every redraw.
	info map[string]os.FileInfo
}

// stat returns what is known about a result, or nil. A failure is cached
// too, so a vanished file is not stat'ed again on every keystroke.
func (d *SearchDialog) stat(path string) os.FileInfo {
	if fi, ok := d.info[path]; ok {
		return fi
	}
	if d.info == nil {
		d.info = map[string]os.FileInfo{}
	}
	fi, err := os.Lstat(path)
	if err != nil {
		fi = nil
	}
	d.info[path] = fi
	return fi
}

// EventSearchResult delivers results computed in the background.
type EventSearchResult struct {
	tcell.EventTime
	gen     int
	query   string
	results []string
	total   int
	capped  bool
	indexN  int
}

func (a *App) showSearch() {
	d := &SearchDialog{edit: newLineEdit("")}
	a.ensureIndex() // the index is only loaded once something wants it
	if a.index.Count() == 0 && !a.index.Building() && !a.index.Loading() {
		a.rebuildIndex()
	}
	a.push(d)
}

// update starts a search for the current text unless one is running, in
// which case it runs again as soon as that one finishes.
func (d *SearchDialog) update(a *App) {
	if d.busy {
		d.pending = true
		return
	}
	q := d.edit.String()
	if q == d.last && a.index.Count() == d.indexN {
		return
	}
	d.busy = true
	d.gen++
	gen, max, screen := d.gen, a.cfg.SearchMaxResults, a.screen
	n := a.index.Count()
	ix := a.index
	go func() {
		defer guard()
		out, total, capped := ix.Search(q, max)
		ev := &EventSearchResult{gen: gen, query: q, results: out, total: total, capped: capped, indexN: n}
		ev.SetEventNow()
		postSurely(screen, ev) // lost, the dialog would wait for this search for ever
	}()
}

// apply takes a background result; only the latest generation counts.
func (d *SearchDialog) apply(a *App, ev *EventSearchResult) {
	d.busy = false
	if ev.gen == d.gen {
		// The same query answered again, because the index changed under
		// it: the cursor stays on the file it was on. Put back on the
		// first row, Enter opened another file than the one just chosen.
		keep := ""
		if ev.query == d.last && d.cursor < len(d.results) {
			keep = d.results[d.cursor]
		}
		top := d.top
		d.results, d.total, d.capped = ev.results, ev.total, ev.capped
		d.last, d.indexN = ev.query, ev.indexN
		d.cursor, d.top = 0, 0
		if keep != "" {
			for i, r := range d.results {
				if r == keep {
					d.cursor, d.top = i, top
					break
				}
			}
		}
		d.info = nil // other files now
	}
	if d.pending || ev.gen != d.gen || d.edit.String() != d.last {
		d.pending = false
		d.update(a)
	}
}

func (d *SearchDialog) rows(a *App) int { return maxInt(1, a.h-8) }

func (d *SearchDialog) open(a *App, newTab bool) {
	if d.cursor >= len(d.results) {
		return
	}
	path := d.results[d.cursor]
	a.pop()
	t := a.tab()
	if newTab {
		a.doAction("new_tab")
		t = a.tab()
	}
	dir, name := filepath.Split(path)
	if isDir(path) {
		dir, name = path, ""
	}
	if err := a.navigate(t, filepath.Clean(dir), name); err != nil {
		a.setErr(err)
	}
}

func (d *SearchDialog) HandleKey(a *App, ev *tcell.EventKey) {
	rows := d.rows(a)
	name := keyName(ev)
	d.note = ""
	// The panel keys for copying a path and for the context menu work on a
	// result too, whatever they are bound to.
	if ok, dirOnly := a.copyPathKey(name); ok {
		d.copyResult(a, dirOnly)
		return
	}
	if a.keymap[name] == "context_menu" {
		d.showMenu(a)
		return
	}
	if a.keymap[name] == "new_tab" { // any key bound to it, not only the first
		d.open(a, true)
		return
	}
	switch name {
	case "Esc":
		a.pop()
	case "Enter":
		d.open(a, false)
	case "Shift+Enter", "Ctrl+Enter":
		d.open(a, true)
	case "Ctrl+R", "F5":
		a.rebuildIndex()
	case "Up":
		d.cursor = clampInt(d.cursor-1, 0, maxInt(0, len(d.results)-1))
	case "Down":
		d.cursor = clampInt(d.cursor+1, 0, maxInt(0, len(d.results)-1))
	case "PgUp":
		d.cursor = clampInt(d.cursor-rows, 0, maxInt(0, len(d.results)-1))
	case "PgDn":
		d.cursor = clampInt(d.cursor+rows, 0, maxInt(0, len(d.results)-1))
	// Home and End belong to the query being typed, like everywhere else a
	// line is edited; the result list gets them with Ctrl.
	case "Ctrl+Home":
		d.cursor = 0
	case "Ctrl+End":
		d.cursor = maxInt(0, len(d.results)-1)
	default:
		if d.edit.HandleKey(ev, a) {
			d.update(a)
		}
	}
}

// current returns the selected result, or "".
func (d *SearchDialog) current() string {
	if d.cursor < 0 || d.cursor >= len(d.results) {
		return ""
	}
	return d.results[d.cursor]
}

// copyResult copies the selected result's path, or only the directory it
// is in, to the clipboard.
func (d *SearchDialog) copyResult(a *App, dirOnly bool) {
	p := d.current()
	if p == "" {
		return
	}
	what := "path"
	if dirOnly {
		p, what = filepath.Dir(p), "directory"
	}
	a.setClipboard(p)
	d.note = "Copied the " + what + ": " + p
}

// showMenu offers what can be done with the selected result, with the keys
// that do the same thing.
func (d *SearchDialog) showMenu(a *App) {
	if d.current() == "" {
		return
	}
	copyKey := a.keyFor("copy_path")
	items := []ListItem{
		{Label: "Go to the file", Hotkey: 'G', Right: "Enter", Data: "goto"},
		{Label: "Open in a new tab", Hotkey: 'O', Right: a.keyFor("new_tab"), Data: "tab"},
		{Sep: true},
		{Label: "Copy the path", Hotkey: 'C', Right: copyKey, Data: "copy"},
		{Label: "Copy the directory", Hotkey: 'D', Right: shiftKey(copyKey), Data: "copydir"},
		{Sep: true},
		{Label: "Rebuild the index", Hotkey: 'R', Right: "Ctrl+R", Data: "reindex"},
	}
	m := a.list(filepath.Base(d.current()), items, func(_ int, li ListItem) {
		switch li.Data.(string) {
		case "goto":
			d.open(a, false)
		case "tab":
			d.open(a, true)
		case "copy":
			d.copyResult(a, false)
		case "copydir":
			d.copyResult(a, true)
		case "reindex":
			a.rebuildIndex()
		}
	})
	m.Menu = true
}

// HandleMouse lets the mouse pick a result and open the menu on it.
func (d *SearchDialog) HandleMouse(a *App, ev *tcell.EventMouse) {
	x, y := ev.Position()
	b := ev.Buttons()
	switch {
	case b&tcell.WheelUp != 0:
		d.cursor = clampInt(d.cursor-1, 0, maxInt(0, len(d.results)-1))
		return
	case b&tcell.WheelDown != 0:
		d.cursor = clampInt(d.cursor+1, 0, maxInt(0, len(d.results)-1))
		return
	}
	if x < d.box.x || x >= d.box.x+d.box.w || y < d.listTop || y >= d.listTop+d.rows(a) {
		return
	}
	if idx := d.top + (y - d.listTop); idx < len(d.results) {
		d.cursor = idx
		d.note = ""
		if b&tcell.ButtonSecondary != 0 {
			d.showMenu(a)
		}
	}
}

func (d *SearchDialog) Draw(a *App) {
	th := a.theme
	// Results may have changed because the index finished building.
	if d.last != "" && a.index.Count() != d.indexN {
		d.update(a)
	}
	rows := d.rows(a)
	w := clampInt(a.w-4, 40, a.w)
	h := rows + 6 // the extra row is the column header
	x, y := a.center(w, h)
	d.box, d.listTop = rect{x, y, w, h}, y+4
	a.drawBox(x, y, w, h, th.Dialog, "Search file names")
	a.print(x+2, y+1, 8, th.Dialog, "Find:")
	d.edit.Draw(a, x+8, y+1, w-10, th.InputFocus, true)
	a.hline(x+1, y+2, w-2, th.Dialog, '─')
	a.screen.SetContent(x, y+2, '╟', nil, th.Dialog)
	a.screen.SetContent(x+w-1, y+2, '╢', nil, th.Dialog)
	if d.cursor < d.top {
		d.top = d.cursor
	}
	if d.cursor >= d.top+rows {
		d.top = d.cursor - rows + 1
	}
	iw := w - 4
	cols := searchColumns(iw)
	a.print(x+2, y+3, iw, th.Dialog, cols.header())
	if len(d.results) == 0 {
		// Say what is going on instead of leaving the list blank.
		for i, line := range d.stateLines(a) {
			if i < rows {
				a.print(x+2, y+4+i, iw, th.ListDim, fitLeft(line, iw))
			}
		}
	}
	for i := 0; i < rows; i++ {
		idx := d.top + i
		if idx >= len(d.results) {
			break
		}
		ry := y + 4 + i
		p := d.results[idx]
		dir, name := filepath.Split(p)
		// The name is what was searched for, so it comes first and in the
		// plain colour; the directory follows, dimmed, as in the panel.
		st, dst := th.Dialog, th.ListDim
		if idx == d.cursor {
			st, dst = th.ListCursor, th.ListCursor
			a.fill(x+1, ry, w-2, 1, st)
		}
		cx := x + 2
		cx += a.print(cx, ry, cols.name, st.Bold(idx == d.cursor), padRight(name, cols.name))
		cx += a.print(cx, ry, 1, dst, "│")
		cx += a.print(cx, ry, cols.path, dst, padRight(fitRight(strings.TrimSuffix(dir, string(filepath.Separator)), cols.path), cols.path))
		if cols.size == 0 {
			continue
		}
		size, date, clock := "", "", ""
		if fi := d.stat(p); fi != nil {
			size = humanSize(fi.Size())
			if fi.IsDir() {
				size = "Folder"
			}
			date = fi.ModTime().Format(a.cfg.DateFormat)
			clock = fi.ModTime().Format(a.cfg.TimeFormat)
		}
		cx += a.print(cx, ry, 1, dst, "│")
		cx += a.print(cx, ry, cols.size, st, padLeft(size, cols.size))
		cx += a.print(cx, ry, 1, dst, "│")
		cx += a.print(cx, ry, cols.date, dst, padLeft(date, cols.date))
		cx += a.print(cx, ry, 1, dst, "│")
		a.print(cx, ry, cols.clock, dst, padLeft(clock, cols.clock))
	}
	a.hline(x+1, y+h-2, w-2, th.Dialog, '─')
	a.screen.SetContent(x, y+h-2, '╟', nil, th.Dialog)
	a.screen.SetContent(x+w-1, y+h-2, '╢', nil, th.Dialog)
	var status string
	switch {
	case a.index.Building():
		status = fmt.Sprintf("indexing %s… %s names so far", rootsLabel(a.index.Roots()), groupDigits(a.index.progress.Load()))
	case a.index.Count() == 0 && a.index.Err() != nil:
		status = "indexing failed: " + a.index.Err().Error()
	case a.index.Count() == 0:
		status = "index is empty, Ctrl+R rebuilds it"
	case d.last == "" && d.busy:
		status = "searching…"
	case d.last == "":
		status = fmt.Sprintf("%s names, built %s, %s", groupDigits(int64(a.index.Count())), a.index.BuiltAt().Format("15:04"), a.index.WatchStatus())
	case d.capped:
		status = fmt.Sprintf("%s+ matches, showing first %d", groupDigits(int64(d.total)), len(d.results))
	case d.total > len(d.results):
		status = fmt.Sprintf("%s matches, showing first %d", groupDigits(int64(d.total)), len(d.results))
	default:
		status = fmt.Sprintf("%d matches", d.total)
	}
	foot := fmt.Sprintf("Enter: go to   %s: new tab   Ctrl+R: rebuild   %s: menu   Esc: close",
		a.keyFor("new_tab"), a.keyFor("context_menu"))
	if d.note != "" {
		foot = d.note
	}
	status = fitLeft(status, w-4)
	sw := runewidth.StringWidth(status)
	if fw := w - 6 - sw; fw > 0 {
		a.print(x+2, y+h-1, fw, th.DialogHint, fitLeft(foot, fw))
	}
	a.print(x+w-2-sw, y+h-1, sw, th.DialogHint, status)
	_ = strings.TrimSpace
}

// stateLines describes the dialog's state while there are no results to
// show: the index being built, failed or empty, a search running, or a
// query without matches.
func (d *SearchDialog) stateLines(a *App) []string {
	ix := a.index
	fix := []string{"", "Check search_roots in", "  " + a.cfg.path, "and press Ctrl+R to rebuild the index."}
	switch {
	case ix.Loading():
		return []string{"Loading the index of " + rootsLabel(ix.Roots()) + "…", "", "Results appear in a moment."}
	case ix.Building():
		lines := []string{"Building the index of " + rootsLabel(ix.Roots()) + "…", groupDigits(ix.progress.Load()) + " names so far"}
		if dir := ix.Walking(); dir != "" {
			lines = append(lines, "Reading "+dir)
		}
		if ix.Count() == 0 {
			lines = append(lines, "", "Results appear when the build is done.")
		}
		return lines
	case ix.Count() == 0 && ix.Err() != nil:
		return append([]string{"Indexing failed:", "  " + ix.Err().Error()}, fix...)
	case ix.Count() == 0:
		return append([]string{"The index is empty: nothing was found below", "  " + rootsLabel(ix.Roots())}, fix...)
	case d.busy:
		return []string{"Searching…"}
	case d.edit.String() == "":
		lines := []string{fmt.Sprintf("Type to search %s names in %s.", groupDigits(int64(ix.Count())), rootsLabel(ix.Roots()))}
		if ix.CatchingUp() {
			lines = append(lines, "Catching up with the change journal…")
		} else if note := ix.CatchUpNote(); note != "" {
			lines = append(lines, "The index "+note+".")
		}
		return lines
	case d.last == d.edit.String():
		return []string{fmt.Sprintf("No matches for %q.", d.last)}
	}
	return nil
}

// searchCols is the width of each column of the result list.
type searchCols struct{ name, path, size, date, clock int }

// searchColumns splits the width between the columns. Name and path get
// what is left after the fixed ones, which are dropped altogether when
// the dialog is too narrow to be worth it — a name and where it is are
// the point, the rest is detail.
func searchColumns(iw int) searchCols {
	c := searchCols{size: 7, date: 10, clock: 5}
	fixed := 1 + c.size + 1 + c.date + 1 + c.clock
	if iw < fixed+40 {
		c.size, c.date, c.clock, fixed = 0, 0, 0, 0
	}
	avail := maxInt(2, iw-fixed-1) // 1 for the name/path separator
	c.name = avail * 55 / 100
	c.path = avail - c.name
	return c
}

// header is the column title row, laid out like the panel's.
func (c searchCols) header() string {
	h := padRight("Name", c.name) + "│" + padRight("Path", c.path)
	if c.size == 0 {
		return h
	}
	return h + "│" + padLeft("Size", c.size) + "│" + center("Date", c.date) + "│" + center("Time", c.clock)
}

// center pads s to w with the text in the middle.
func center(s string, w int) string {
	s = fitLeft(s, w)
	if pad := (w - runewidth.StringWidth(s)) / 2; pad > 0 {
		s = strings.Repeat(" ", pad) + s
	}
	return padRight(s, w)
}

// rootsLabel lists the index roots for messages.
func rootsLabel(roots []string) string {
	if len(roots) == 0 {
		return "no search roots"
	}
	return strings.Join(roots, ", ")
}
