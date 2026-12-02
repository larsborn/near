package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode"
)

// shQuote quotes a path for the platform shell.
func shQuote(s string) string {
	if runtime.GOOS == "windows" {
		// Backslashes before a quote escape it for the programs that split
		// their own command line, so `"C:\"` reads as C:" and swallows what
		// follows. Doubled, they are backslashes again and the quote closes.
		if n := len(s) - len(strings.TrimRight(s, `\`)); n > 0 {
			s += strings.Repeat(`\`, n)
		}
		return `"` + s + `"`
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// needsQuoting reports whether a name has to be quoted to reach a program
// as one argument, unchanged. It is decided by what is known to be
// harmless — letters, digits and a few signs — and not by a list of
// characters known to mean something to a shell, which was always one
// short: the backtick, a line break, cmd's % ^ , ; = were all missing.
func needsQuoting(s string) bool {
	if s == "" || s[0] == '-' || s[0] == '~' {
		return true
	}
	for _, r := range s {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
		case strings.ContainsRune("._-/+@:~", r): // "~" only means something in front (RUNNER~1)
		case r == '\\' && runtime.GOOS == "windows":
		default:
			return true
		}
	}
	return false
}

// expandPlaceholders replaces {file} {path} {files} {paths} {dir} {other}
// {name} {ext} with values from the active panel, quoted for the shell.
func (a *App) expandPlaceholders(cmd string) string {
	return a.expandFor(cmd, a.tab().Current())
}

// expandFor is expandPlaceholders with an explicit current entry. It is
// for text somebody typed, such as the command line: what stands inside
// quotes there is left exactly as it is. A file name put on the command
// line by Ctrl+Enter is quoted when it contains a brace, and a file may be
// called "{file}&calc.exe" — expanded inside the name, the placeholder
// brought its own quotes and ended the name's, and the rest of the name was
// run as a command.
func (a *App) expandFor(cmd string, cur *Entry) string {
	r := strings.NewReplacer(a.placeholderPairs(cur)...)
	var out strings.Builder
	start := 0 // start of the unquoted stretch being collected
	flush := func(end int) {
		out.WriteString(r.Replace(cmd[start:end]))
	}
	windows := runtime.GOOS == "windows"
	for i := 0; i < len(cmd); i++ {
		c := cmd[i]
		switch {
		case c == '\\' && !windows && i+1 < len(cmd):
			// An escaped character is not the start of anything.
			flush(i)
			out.WriteString(cmd[i : i+2])
			i++
			start = i + 1
		case c == '"' || c == '\'' && !windows:
			end := i + 1
			for end < len(cmd) && cmd[end] != c {
				if cmd[end] == '\\' && c == '"' && !windows && end+1 < len(cmd) {
					end++
				}
				end++
			}
			if end < len(cmd) {
				end++ // the closing quote
			}
			flush(i)
			out.WriteString(cmd[i:end])
			i = end - 1
			start = end
		}
	}
	flush(len(cmd))
	return out.String()
}

// placeholderPairs returns the placeholders and what they stand for, as
// arguments for strings.NewReplacer.
func (a *App) placeholderPairs(cur *Entry) []string {
	t := a.tab()
	var file, name, ext string
	if cur != nil && !cur.IsUp {
		file = cur.Name
		name, ext = file, cur.Ext()
		if ext != "" {
			name = file[:len(file)-len(ext)-1]
		}
	}
	targets := t.Targets()
	var files, paths []string
	for _, e := range targets {
		files = append(files, shQuote(e.Name))
		paths = append(paths, shQuote(filepath.Join(t.Path, e.Name)))
	}
	return []string{
		"{file}", shQuote(file),
		"{path}", shQuote(filepath.Join(t.Path, file)),
		"{files}", strings.Join(files, " "),
		"{paths}", strings.Join(paths, " "),
		"{dir}", shQuote(t.Path),
		"{other}", shQuote(a.other().diskDir()),
		"{name}", shQuote(name),
		"{ext}", shQuote(ext),
	}
}

// expandTemplate expands a command template — an Apply command, a menu
// item — for one entry: FAR's symbols and NEAR's placeholders together, in
// one pass over the template. Done one after the other, the second pass
// also read the file names the first had put in.
func (a *App) expandTemplate(tpl string, e Entry, cur *Entry, listFile, allNames string) string {
	return expandApply(tpl, a.tab().Path, e, listFile, allNames, a.placeholderPairs(cur)...)
}

func (a *App) shell() string {
	if a.cfg.Shell != "" {
		return a.cfg.Shell
	}
	return defaultShell()
}

// shellScript returns what the shell gets after -c: the command line,
// preceded by sourcing shell_rc when one is configured, so that aliases and
// functions from that file are available. Non-interactive bash does not
// expand aliases unless told to, and an alias only takes effect on the line
// after its definition, hence the option and the line break. The working
// directory is restored afterwards: rc files written for a terminal may cd.
func (a *App) shellScript(cmdline string) string {
	rc := strings.TrimSpace(a.cfg.ShellRC)
	if rc == "" || runtime.GOOS == "windows" {
		return cmdline
	}
	if strings.HasPrefix(rc, "~") {
		if home, err := os.UserHomeDir(); err == nil {
			rc = home + rc[1:]
		}
	}
	if _, err := os.Stat(rc); err != nil {
		a.setErr(fmt.Errorf("shell_rc: %v", err))
		return cmdline
	}
	q := "'" + strings.ReplaceAll(rc, "'", `'\''`) + "'"
	return "__near_pwd=$PWD; command -v shopt >/dev/null 2>&1 && shopt -s expand_alias" + "es; . " + q +
		"; cd \"$__near_pwd\"; unset __near_pwd\n" + cmdline
}

func (a *App) editor() string {
	for _, e := range []string{a.cfg.Editor, os.Getenv("VISUAL"), os.Getenv("EDITOR")} {
		if strings.TrimSpace(e) != "" {
			return e
		}
	}
	return defaultEditor()
}

// runShell runs a command line through the shell. Unless detach is set the
// terminal is handed over to the command; with wait the user must press
// Enter afterwards so output stays readable.
func (a *App) runShell(cmdline, cwd string, wait, detach bool) {
	cmd := shellCommand(a.shell(), a.shellScript(cmdline))
	cmd.Dir = cwd
	if detach {
		if err := cmd.Start(); err != nil {
			a.setErr(err)
			return
		}
		go func() { _ = cmd.Wait() }()
		a.setStatus("Started: " + fitLeft(cmdline, 60))
		return
	}
	if err := a.screen.Suspend(); err != nil {
		a.setErr(err)
		return
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if runtime.GOOS != "windows" {
		fmt.Print("\x1b[0m\x1b[2J\x1b[H")
	}
	fmt.Printf("$ %s\n", cmdline)
	err := cmd.Run()
	if err != nil {
		fmt.Fprintf(os.Stderr, "\n[NEAR] %v\n", err)
	}
	if wait || err != nil {
		fmt.Print("\n[NEAR] Press Enter to return ")
		_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
	}
	if err := a.screen.Resume(); err != nil {
		a.setErr(err)
	}
	a.screen.Sync()
	a.reloadAll()
}

// editFile opens path in the built-in editor, or the external one when
// internal_editor is off.
func (a *App) editFile(path string) { a.editFileThen(path, !a.cfg.InternalEditor, nil) }

// editFileThen edits path and runs done when the editor is left. The
// external editor blocks, the built-in one calls done from its close.
func (a *App) editFileThen(path string, external bool, done func()) {
	if !strings.HasPrefix(filepath.Base(path), "near-rename-") {
		a.fileHistory = pushHistory(a.fileHistory, path, historyMax)
	}
	if external {
		a.runShell(a.editor()+" "+shQuote(path), filepath.Dir(path), false, false)
		if done != nil {
			done()
		}
		return
	}
	e, err := newEditor(path, a.cfg.EditorTabSize)
	if err != nil {
		a.setErr(err)
		return
	}
	e.OnClose = func(saved bool) {
		if saved {
			a.reloadAll()
		}
		if done != nil {
			done()
		}
	}
	a.push(e)
}

func (a *App) openWithOS(path string) {
	if err := osOpen(path); err != nil {
		a.setErr(fmt.Errorf("open %s: %v", filepath.Base(path), err))
		return
	}
	a.fileHistory = pushHistory(a.fileHistory, path, historyMax)
	a.setStatus("Opened " + filepath.Base(path))
}
