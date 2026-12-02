package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/gdamore/tcell/v2"
)

// FAR's "Apply command" (Ctrl+G): a command template is run once for every
// selected entry with FAR's substitutions.
// applyTokens documents FAR's substitutions; the dialog lays them out in
// two aligned columns.
var applyTokens = [][2]string{
	{"!.!", "name with extension"},
	{"!", "name without extension"},
	{"!~", "extension"},
	{"!\\", "directory with separator"},
	{"!/", "directory without separator"},
	{"!:", "drive"},
	{"!&", "all selected names"},
	{"!@!", "file listing all selected paths"},
	{"!!", "a literal !"},
	{"!?Title?Default!", "asks once, before running"},
}

// applyHelpLines formats the token table for a dialog of inner width w:
// the short tokens in two aligned columns, the prompt form on its own line.
func applyHelpLines(w int) []string {
	const tokW, descW = 5, 31
	short := applyTokens[:len(applyTokens)-1]
	perRow := maxInt(1, w/(tokW+descW))
	var lines []string
	for i := 0; i < len(short); i += perRow {
		var b strings.Builder
		for j := i; j < i+perRow && j < len(short); j++ {
			b.WriteString(padRight(short[j][0], tokW))
			b.WriteString(padRight(short[j][1], descW))
		}
		lines = append(lines, strings.TrimRight(b.String(), " "))
	}
	last := applyTokens[len(applyTokens)-1]
	lines = append(lines, last[0]+"  "+last[1])
	return append(lines, "Symbols are inserted as they are (quote them: \"!.!\"); NEAR's {file} {path} {dir} {other} are quoted.")
}

// ApplyDialog asks for the command template.
type ApplyDialog struct {
	edit    *LineEdit
	targets []Entry
	OnOK    func(template string)
}

func (a *App) applyCommand() {
	if a.inArchive("applying a command") {
		return
	}
	t := a.tab()
	targets := t.Targets()
	if len(targets) == 0 {
		return
	}
	d := &ApplyDialog{edit: newLineEdit(a.lastApply), targets: targets}
	d.OnOK = func(template string) {
		a.lastApply = template
		a.runApply(template, targets)
	}
	a.push(d)
}

func (d *ApplyDialog) HandleKey(a *App, ev *tcell.EventKey) {
	switch keyName(ev) {
	case "Esc":
		a.pop()
	case "Enter":
		s := strings.TrimSpace(d.edit.String())
		if s == "" {
			return
		}
		a.pop()
		d.OnOK(s)
	default:
		d.edit.HandleKey(ev, a)
	}
}

func (d *ApplyDialog) Draw(a *App) {
	th := a.theme
	w := clampInt(a.w-10, 60, 76)
	help := applyHelpLines(w - 4)
	h := 5 + len(help)
	x, y := a.center(w, h)
	a.drawBox(x, y, w, h, th.Dialog, "Apply command")
	a.print(x+2, y+1, w-4, th.Dialog, "Apply command to "+plural(len(d.targets), "selected entry")+":")
	d.edit.Draw(a, x+2, y+2, w-4, th.InputFocus, true)
	a.separator(x, y+3, w, th.Dialog)
	for i, l := range help {
		a.print(x+2, y+4+i, w-4, th.DialogHint, fitLeft(l, w-4))
	}
}

// runApply resolves !?prompts?, then queues one command per target.
func (a *App) runApply(template string, targets []Entry) {
	a.askPrompts(template, "Apply command", func(cmd string) { a.applyExpanded(cmd, targets) })
}

// askPrompts resolves FAR's !?Title?Default! prompts one after another,
// asking the user for each, then calls then with the completed template.
func (a *App) askPrompts(template, title string, then func(string)) {
	a.askPromptsFrom(template, 0, title, then)
}

// askPromptsFrom looks for the next prompt at or after from. What the user
// answers is text, not template: its "!" are doubled so that the symbol
// expansion that follows gives them back unchanged instead of reading
// "Done!" as "Done" plus a file name, and the search goes on behind the
// answer so that an answer cannot itself be taken for a prompt.
func (a *App) askPromptsFrom(template string, from int, title string, then func(string)) {
	for i := from; i+1 < len(template); i++ {
		if template[i] != '!' {
			continue
		}
		if template[i+1] == '!' {
			i++ // "!!" is a literal "!", not the start of anything
			continue
		}
		if template[i+1] != '?' {
			continue
		}
		rest := template[i+2:]
		end := strings.Index(rest, "!")
		if end < 0 {
			break
		}
		spec := rest[:end]
		prompt, def := spec, ""
		if q := strings.Index(spec, "?"); q >= 0 {
			prompt, def = spec[:q], spec[q+1:]
		}
		at := i
		a.input(title, prompt+":", def, func(v string) {
			v = strings.ReplaceAll(v, "!", "!!")
			next := template[:at] + v + template[at+len("!?"+spec+"!"):]
			a.askPromptsFrom(next, at+len(v), title, then)
		})
		return
	}
	then(template)
}

// newListFile writes the full paths of the targets to a temporary file
// for FAR's "!@!" and remembers it, so that it is removed again once no
// command can still be reading it.
func (a *App) newListFile(dir string, targets []Entry) (string, error) {
	a.dropListFiles()
	f, err := os.CreateTemp("", "near-list-*.txt")
	if err != nil {
		return "", err
	}
	for _, e := range targets {
		fmt.Fprintln(f, filepath.Join(dir, e.Name))
	}
	if err := f.Close(); err != nil {
		os.Remove(f.Name())
		return "", err
	}
	a.listFiles = append(a.listFiles, f.Name())
	return f.Name(), nil
}

// dropListFiles removes earlier list files, unless a command that may be
// using one is still running or waiting; quitting removes them regardless.
func (a *App) dropListFiles() {
	if a.running != nil || len(a.cmdQueue) > 0 {
		return
	}
	a.removeListFiles()
}

func (a *App) removeListFiles() {
	for _, f := range a.listFiles {
		_ = os.Remove(f)
	}
	a.listFiles = nil
}

func (a *App) applyExpanded(template string, targets []Entry) {
	t := a.tab()
	var listFile string
	if strings.Contains(template, "!@!") {
		var err error
		if listFile, err = a.newListFile(t.Path, targets); err != nil {
			a.setErr(err)
			return
		}
	}
	var all []string
	for _, e := range targets {
		all = append(all, shQuote(e.Name))
	}
	lines := make([]string, 0, len(targets))
	for _, e := range targets {
		lines = append(lines, a.expandTemplate(template, e, t.Current(), listFile, strings.Join(all, " ")))
	}
	t.Selected = map[string]bool{}
	a.queueCommands(lines, t.Path)
}

// expandApply applies FAR's substitutions for one entry.
// more are further pairs for the same pass (NEAR's own placeholders).
func expandApply(tpl, dir string, e Entry, listFile, allNames string, more ...string) string {
	name := e.Name
	ext := e.Ext()
	base := name
	if ext != "" {
		base = name[:len(name)-len(ext)-1]
	}
	drive := ""
	if runtime.GOOS == "windows" {
		drive = filepath.VolumeName(dir)
	}
	dirSlash := dir
	if !strings.HasSuffix(dirSlash, string(filepath.Separator)) {
		dirSlash += string(filepath.Separator)
	}
	// Longest tokens first so "!.!" is not read as "!" + ".!". As in FAR the
	// symbols are inserted as they are: quote them yourself ("!.!") where a
	// name with spaces matters. !& quotes each name.
	r := strings.NewReplacer(append([]string{
		"!!", "\x00",
		"!@!", listFile,
		"!.!", name,
		"!&", allNames,
		"!~", ext,
		"!`", ext,
		"!\\", dirSlash,
		"!/", strings.TrimSuffix(dir, string(filepath.Separator)),
		"!:", drive,
		"!", base,
	}, more...)...)
	return strings.ReplaceAll(r.Replace(tpl), "\x00", "!")
}

// queueCommands runs several command lines one after another in the
// console view.
func (a *App) queueCommands(lines []string, cwd string) {
	for _, l := range lines {
		a.cmdQueue = append(a.cmdQueue, queuedCommand{line: l, cwd: cwd})
	}
	a.startQueued()
}

// startQueued starts the next queued command if none is running.
func (a *App) startQueued() {
	if a.running != nil || len(a.cmdQueue) == 0 {
		return
	}
	next := a.cmdQueue[0]
	a.cmdQueue = a.cmdQueue[1:]
	a.runInConsole(next.line, next.cwd)
}

type queuedCommand struct{ line, cwd string }
