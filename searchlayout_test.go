package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// searchRows returns the result rows of the open search dialog, as drawn.
func searchRows(a *App, d *SearchDialog) []string {
	var out []string
	lines := strings.Split(screenText(a), "\n")
	for i := 0; i < len(d.results) && d.listTop+i < len(lines); i++ {
		out = append(out, lines[d.listTop+i])
	}
	return out
}

func searchApp(t *testing.T, paths ...string) (*App, *SearchDialog) {
	t.Helper()
	a, data := testApp(t)
	for _, p := range paths {
		full := filepath.Join(data, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a.reloadAll()
	a.index.Configure(a.cfg, nil)
	a.index.Build()
	return a, nil
}

// The results are a table: the name in its own column first, then where
// the file is, then size and time — the name is what was searched for,
// so it should start at the same place on every row.
func TestSearchResultsAreColumns(t *testing.T) {
	a, _ := searchApp(t,
		"Projects/LatW/report-rentenversicherung.tex",
		"Sync/Doc/aaa-rentenversicherung.pdf",
		"Desktop/Hold/zzz-rentenversicherung.pdf",
	)
	key(a, "Ctrl+F")
	typeText(a, "rentenversicherung")
	waitSearch(t, a)
	d := a.top().(*SearchDialog)
	if len(d.results) != 3 {
		t.Fatalf("expected 3 results, got %d", len(d.results))
	}
	screen := screenText(a)
	header := strings.Split(screen, "\n")[d.listTop-1]
	for _, want := range []string{"Name", "Path", "Size", "Date", "Time"} {
		if !strings.Contains(header, want) {
			t.Errorf("the header is missing %q: %q", want, header)
		}
	}

	rows := searchRows(a, d)
	// Every name starts in the same column, which is the point of the change.
	col := strings.Index(rows[0], "aaa-")
	if col < 0 {
		t.Fatalf("first row does not start with the name: %q", rows[0])
	}
	for _, r := range rows {
		if i := strings.IndexAny(strings.TrimRight(r, " "), "arz"); i != col {
			t.Errorf("a name starts at column %d, not %d: %q", i, col, r)
		}
	}
	// The path follows, after the separator, and the directory is there.
	if !strings.Contains(rows[0], "│") {
		t.Errorf("no column separator in %q", rows[0])
	}
	if !strings.Contains(rows[0], "Sync") {
		t.Errorf("the path column should show where the file is: %q", rows[0])
	}
}

// Sorted by name, so the Name column reads in order even when the same
// name appears in several directories.
func TestSearchResultsSortByName(t *testing.T) {
	a, _ := searchApp(t,
		"zzz-dir/bbb-target.txt",
		"aaa-dir/ccc-target.txt",
		"mmm-dir/aaa-target.txt",
	)
	key(a, "Ctrl+F")
	typeText(a, "target")
	waitSearch(t, a)
	d := a.top().(*SearchDialog)
	var names []string
	for _, p := range d.results {
		names = append(names, filepath.Base(p))
	}
	want := "aaa-target.txt|bbb-target.txt|ccc-target.txt"
	if got := strings.Join(names, "|"); got != want {
		t.Errorf("results are ordered %q, want %q", got, want)
	}
}

// A narrow dialog keeps the name and the path and drops the rest, rather
// than squeezing five columns into nothing.
func TestSearchColumnsDropExtrasWhenNarrow(t *testing.T) {
	wide := searchColumns(120)
	if wide.size == 0 || wide.date == 0 || wide.clock == 0 {
		t.Errorf("a wide dialog should have all the columns: %+v", wide)
	}
	if wide.name <= wide.path {
		t.Errorf("the name should get the larger share: %+v", wide)
	}
	narrow := searchColumns(50)
	if narrow.size != 0 || narrow.date != 0 || narrow.clock != 0 {
		t.Errorf("a narrow dialog should drop size and time: %+v", narrow)
	}
	if narrow.name+narrow.path+1 != 50 {
		t.Errorf("the columns should fill the width: %+v", narrow)
	}
	if !strings.Contains(narrow.header(), "Name") || strings.Contains(narrow.header(), "Size") {
		t.Errorf("narrow header is %q", narrow.header())
	}
}

// The list moved down a row for the header, so a click still lands on the
// row it points at.
func TestSearchClickHitsTheRightRow(t *testing.T) {
	a, _ := searchApp(t, "a/one-hit.txt", "b/two-hit.txt", "c/three-hit.txt")
	key(a, "Ctrl+F")
	typeText(a, "hit")
	waitSearch(t, a)
	d := a.top().(*SearchDialog)
	if len(d.results) != 3 {
		t.Fatalf("expected 3 results, got %d", len(d.results))
	}
	rows := searchRows(a, d)
	// The second drawn row must be the second result.
	if base := filepath.Base(d.results[1]); !strings.Contains(rows[1], strings.TrimSuffix(base, ".txt")) {
		t.Fatalf("row 1 shows %q, expected %q", rows[1], base)
	}
}
