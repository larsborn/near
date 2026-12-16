package main

// Regression tests for the compare findings of the review of 2026-12-02.

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// Two files with nothing in common are compared within a fixed amount of
// memory, and the result is still a correct edit script.
func TestDiffOfUnrelatedFilesIsBounded(t *testing.T) {
	const n = 6000
	a, b := make([]string, n), make([]string, n)
	for i := range a {
		a[i], b[i] = fmt.Sprintf("a%d", i), fmt.Sprintf("b%d", i)
	}
	a[0], b[0] = "same start", "same start"
	a[n-1], b[n-1] = "same end", "same end"
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	ops, exact := myersDiffMax(a, b, diffMaxD)
	runtime.ReadMemStats(&after)
	if exact {
		t.Fatal("12000 differing lines were compared line by line")
	}
	if mb := (after.TotalAlloc - before.TotalAlloc) >> 20; mb > 200 {
		t.Fatalf("%d MB allocated", mb)
	}
	if got := applyOps(a, b, ops); strings.Join(got, "\n") != strings.Join(b, "\n") {
		t.Fatal("the edit script does not turn the left file into the right one")
	}
	if ops[0].kind != '=' || ops[len(ops)-1].kind != '=' {
		t.Fatal("the common start and end were not matched")
	}
	// Below the limit nothing changes: the script is exact and minimal.
	ops, exact = myersDiffMax([]string{"a", "b", "c", "d"}, []string{"a", "x", "c", "d", "e"}, diffMaxD)
	changes := 0
	for _, op := range ops {
		if op.kind != '=' {
			changes++
		}
	}
	if !exact || changes != 3 {
		t.Fatalf("exact=%v changes=%d, want an exact script with 3 changes", exact, changes)
	}
}

// Compare folders: a file against a directory of the same name differs;
// "by content" looks at the bytes and not at the times.
func TestCompareFoldersKindsAndContent(t *testing.T) {
	a, data := testApp(t)
	l, r := filepath.Join(data, "alpha"), filepath.Join(data, "beta")
	mustWrite(t, filepath.Join(l, "thing"), "a file")
	if err := os.Mkdir(filepath.Join(r, "thing"), 0o755); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(l, "same.txt"), "identical")
	mustWrite(t, filepath.Join(r, "same.txt"), "identical")
	past := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(filepath.Join(r, "same.txt"), past, past); err != nil {
		t.Fatal(err)
	}
	if err := a.navigate(a.panels[0].Tab(), l, ""); err != nil {
		t.Fatal(err)
	}
	if err := a.navigate(a.panels[1].Tab(), r, ""); err != nil {
		t.Fatal(err)
	}
	lt, rt := a.panels[0].Tab(), a.panels[1].Tab()
	a.compareDirs(true)
	if !lt.Selected["thing"] || !rt.Selected["thing"] {
		t.Fatalf("file against directory not marked: %v / %v", lt.Selected, rt.Selected)
	}
	if lt.Selected["same.txt"] || rt.Selected["same.txt"] {
		t.Fatal("identical files were marked because their times differ")
	}
	a.compareDirs(false)
	if !lt.Selected["same.txt"] || rt.Selected["same.txt"] {
		t.Fatalf("by time, the newer one is marked: %v / %v", lt.Selected, rt.Selected)
	}
}

// Many lines inserted into a file, or removed from it, are an exact diff,
// not one "too different to align": after the common start and end, one
// side has nothing left.
func TestDiffOfALargeInsertionIsExact(t *testing.T) {
	a := []string{"head", "tail"}
	b := []string{"head"}
	for i := 0; i < diffMaxD+1000; i++ {
		b = append(b, fmt.Sprintf("new %d", i))
	}
	b = append(b, "tail")
	for _, c := range []struct{ l, r []string }{{a, b}, {b, a}} {
		ops, exact := myersDiffMax(c.l, c.r, diffMaxD)
		if !exact {
			t.Fatal("a plain insertion or removal was reported as too different")
		}
		if got := applyOps(c.l, c.r, ops); strings.Join(got, "\n") != strings.Join(c.r, "\n") {
			t.Fatal("the edit script does not turn the left file into the right one")
		}
	}
}
