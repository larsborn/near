package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

// Notes live in a hidden JSON file inside each directory, mapping an
// entry name to its note text. The file is not shown in the panel.

// readNotes reads a directory's notes. A directory without a notes file
// has none; a file that is there and cannot be read or understood is an
// error, and whoever wants to write the notes back must not: the empty
// set it would start from deletes the file.
func readNotes(dir, notesFile string) (map[string]string, error) {
	notes := map[string]string{}
	path := filepath.Join(dir, notesFile)
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return notes, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &notes); err != nil {
		return nil, fmt.Errorf("%s: %v", path, err)
	}
	if notes == nil {
		notes = map[string]string{} // the file said null; writers add to it
	}
	return notes, nil
}

// loadNotes is readNotes for showing them: what cannot be read is shown
// as no notes.
func loadNotes(dir, notesFile string) map[string]string {
	notes, err := readNotes(dir, notesFile)
	if err != nil {
		return map[string]string{}
	}
	return notes
}

func saveNotes(dir, notesFile string, notes map[string]string) error {
	path := filepath.Join(dir, notesFile)
	for k, v := range notes {
		if v == "" {
			delete(notes, k)
		}
	}
	if len(notes) == 0 {
		err := os.Remove(path)
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	// Sorted keys keep the file stable for version control.
	keys := make([]string, 0, len(notes))
	for k := range notes {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	ordered := make(map[string]string, len(notes))
	for _, k := range keys {
		ordered[k] = notes[k]
	}
	data, err := json.MarshalIndent(ordered, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, append(data, '\n'), 0o644); err != nil {
		return err
	}
	hideFile(path)
	return nil
}

// renameNotes lets the notes of dir follow entries that were renamed in
// it. All of them move at once, from the notes as they were: taken one
// after the other, a swap (a to b, b to a) wrote the first note over the
// second before that one had moved. Nothing is written when none of the
// entries has a note.
func renameNotes(dir, notesFile string, renamed []renamePair) {
	if len(renamed) == 0 {
		return
	}
	notes, err := readNotes(dir, notesFile)
	if err != nil {
		return
	}
	moved := map[string]string{}
	for _, p := range renamed {
		if text, ok := notes[p.Old]; ok {
			moved[p.New] = text
		}
	}
	if len(moved) == 0 {
		return
	}
	for _, p := range renamed {
		delete(notes, p.Old)
	}
	for name, text := range moved {
		notes[name] = text
	}
	_ = saveNotes(dir, notesFile, notes)
}

// moveNote transfers the note of oldName in srcDir to newName in dstDir.
// It is written to its new place before it is taken from the old one, so
// that a write that fails leaves the note where it was.
func moveNote(srcDir, oldName, dstDir, newName, notesFile string) {
	src, err := readNotes(srcDir, notesFile)
	if err != nil {
		return
	}
	text, ok := src[oldName]
	if !ok {
		return
	}
	if dstDir == srcDir {
		delete(src, oldName)
		src[newName] = text
		_ = saveNotes(srcDir, notesFile, src)
		return
	}
	dst, err := readNotes(dstDir, notesFile)
	if err != nil {
		return
	}
	dst[newName] = text
	if saveNotes(dstDir, notesFile, dst) != nil {
		return
	}
	delete(src, oldName)
	_ = saveNotes(srcDir, notesFile, src)
}

func copyNote(srcDir, oldName, dstDir, newName, notesFile string) {
	src, err := readNotes(srcDir, notesFile)
	if err != nil {
		return
	}
	text, ok := src[oldName]
	if !ok {
		return
	}
	dst, err := readNotes(dstDir, notesFile)
	if err != nil {
		return
	}
	dst[newName] = text
	_ = saveNotes(dstDir, notesFile, dst)
}

func deleteNote(dir, name, notesFile string) {
	notes, err := readNotes(dir, notesFile)
	if err != nil {
		return
	}
	if _, ok := notes[name]; !ok {
		return
	}
	delete(notes, name)
	_ = saveNotes(dir, notesFile, notes)
}
