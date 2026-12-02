package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
)

// pump delivers queued screen events (console output, command done) to the app.
func pump(a *App) {
	for a.screen.HasPendingEvent() {
		a.handleEvent(a.screen.PollEvent())
	}
	a.draw()
}

func waitCommand(t *testing.T, a *App) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		pump(a)
		if a.running == nil {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("command did not finish")
}

func TestConsoleParser(t *testing.T) {
	c := newConsole(tcell.StyleDefault, 100)
	c.Feed([]byte("plain \x1b[31mred\x1b[0m end\r\nsecond\tcol\n"))
	c.Feed([]byte("progress 1\rprogress 2\n"))
	c.Feed([]byte("\x1b]0;title\x07after osc\n"))
	c.Feed([]byte("part"))
	got := c.Text()
	want := "plain red end\nsecond  col\nprogress 2\nafter osc\npart"
	if got != want {
		t.Fatalf("console text = %q, want %q", got, want)
	}
	if len(c.lines[0]) != 3 {
		t.Fatalf("expected 3 styled segments, got %d: %+v", len(c.lines[0]), c.lines[0])
	}
	fg, _, _ := c.lines[0][1].st.Decompose()
	if fg != tcell.PaletteColor(1) {
		t.Fatalf("red segment colour = %v", fg)
	}
	rows := wrapLine(conLine{{"abcdefghij", tcell.StyleDefault}}, 4)
	if len(rows) != 3 || rows[0][0].text != "abcd" || rows[2][0].text != "ij" {
		t.Fatalf("wrap = %+v", rows)
	}
}

func TestConsoleRunAndStay(t *testing.T) {
	a, _ := testApp(t)
	typeText(a, "echo hello console")
	key(a, "Enter")
	if !a.hideAll || a.running == nil {
		t.Fatalf("command should run in the console view: hideAll=%v running=%v", a.hideAll, a.running != nil)
	}
	waitCommand(t, a)
	out := a.console.Text()
	if !strings.Contains(out, "echo hello console") || !strings.Contains(out, "\nhello console") {
		t.Fatalf("console = %q", out)
	}
	// The panels were visible before, so they come back (FAR behaviour),
	// with the tail of the output in a band under them.
	txt0 := screenText(a)
	if a.hideAll || a.cmd.String() != "" || !strings.Contains(txt0, "Name") {
		t.Fatal("panels should be back after the command")
	}
	if !strings.Contains(txt0, "hello console") {
		t.Fatalf("last output should stay visible under the panels:\n%s", txt0)
	}
	if band := a.consoleBand(); band != a.cfg.ConsoleRows || a.panelHeight(0) != a.h-bottomRows-band {
		t.Fatalf("band=%d panel height=%d", band, a.panelHeight(0))
	}
	// Ctrl+Down reclaims band rows for the panels; Ctrl+Up gives them back.
	key(a, "Ctrl+Down")
	key(a, "Ctrl+Down")
	if band := a.consoleBand(); band != a.cfg.ConsoleRows-2 || a.panelHeight(0) != a.h-bottomRows-band {
		t.Fatalf("after Ctrl+Down: band=%d panel height=%d", band, a.panelHeight(0))
	}
	for i := 0; i < 10; i++ {
		key(a, "Ctrl+Down")
	}
	if a.consoleBand() != 0 || a.panelHeight(0) != a.h-bottomRows {
		t.Fatalf("panels should be able to take the whole height: band=%d", a.consoleBand())
	}
	key(a, "Ctrl+Up")
	if a.consoleBand() != 1 {
		t.Fatalf("Ctrl+Up should reopen the band: %d", a.consoleBand())
	}
	// ... and the output waits behind Ctrl+O, with no "press Enter" pause anywhere.
	key(a, "Ctrl+O")
	txt := screenText(a)
	if !a.hideAll || !strings.Contains(txt, "hello console") || strings.Contains(txt, "Press Enter") {
		t.Fatalf("screen:\n%s", txt)
	}
	// Started from the console view, a command leaves the console in place.
	typeText(a, "exit 3")
	key(a, "Enter")
	waitCommand(t, a)
	if !a.hideAll {
		t.Fatal("console view should stay when it was active before the command")
	}
	if !strings.Contains(a.console.Text(), "[exit 3") {
		t.Fatalf("exit status missing: %q", a.console.Text())
	}
	typeText(a, "cd alpha")
	key(a, "Enter")
	if !strings.HasSuffix(a.tab().Path, "alpha") || !strings.Contains(a.console.Text(), ">cd alpha") {
		t.Fatalf("cd in console view: path=%s console=%q", a.tab().Path, a.console.Text())
	}
	// Ctrl+O brings the panels back, and again returns to the console with its content.
	key(a, "Ctrl+O")
	if a.hideAll || !strings.Contains(screenText(a), "Name") {
		t.Fatal("Ctrl+O should show the panels")
	}
	key(a, "Ctrl+O")
	if !a.hideAll || !strings.Contains(screenText(a), "hello console") {
		t.Fatal("Ctrl+O again should show the console with its history")
	}
}

// A running command reads what is typed: Enter sends the line, Ctrl+D ends
// the input (sort prints its sorted input only at end of input).
// A program that reads without asking anything — no half-written line on
// screen — gets what is typed only when Ctrl+Enter says so; plain Enter
// would queue it as the next command.
func TestConsoleStdin(t *testing.T) {
	a, _ := testApp(t)
	typeText(a, "sort")
	key(a, "Enter")
	if a.running == nil || a.cmdStdin == nil {
		t.Fatal("command should be running with an input pipe")
	}
	typeText(a, "pear")
	key(a, "Ctrl+Enter") // the first line has to say so
	typeText(a, "apple")
	key(a, "Enter") // from then on Enter keeps feeding the same command
	if len(a.cmdQueue) != 0 {
		t.Fatalf("feeding a command must not queue anything: %v", a.cmdQueue)
	}
	key(a, "Ctrl+D")
	waitCommand(t, a)
	out := a.console.Text()
	if i, j := strings.LastIndex(out, "apple"), strings.LastIndex(out, "pear"); i < 0 || j < 0 || i > j {
		t.Fatalf("sort should have printed its input sorted:\n%s", out)
	}
	if !strings.Contains(out, "^D") || a.cmdStdin != nil {
		t.Fatalf("Ctrl+D should end the input: %q", out)
	}
}

// A command typed while another one runs waits its turn instead of being
// lost, and runs when the first has finished.
func TestConsoleQueuesTypedCommands(t *testing.T) {
	a, _ := testApp(t)
	if runtime.GOOS == "windows" {
		typeText(a, "ping -n 2 127.0.0.1")
	} else {
		typeText(a, "sleep 1")
	}
	key(a, "Enter")
	if a.running == nil {
		t.Fatal("the first command should be running")
	}
	a.draw()
	if s := screenText(a); !strings.Contains(s, "Enter: queue it") {
		t.Fatalf("the input row should say what Enter does:\n%s", s)
	}
	typeText(a, "echo second-one")
	key(a, "Enter")
	if len(a.cmdQueue) != 1 {
		t.Fatalf("the typed command should be waiting, queue is %v", a.cmdQueue)
	}
	if a.cmd.String() != "" {
		t.Fatalf("the input row should be empty again, holds %q", a.cmd.String())
	}
	if !strings.Contains(a.console.Text(), "[queued: echo second-one]") {
		t.Fatalf("queuing should be visible:\n%s", a.console.Text())
	}
	if len(a.history) == 0 || a.history[len(a.history)-1] != "echo second-one" {
		t.Fatalf("a queued command belongs in the history: %v", a.history)
	}
	waitCommand(t, a) // the first finishes, the queued one starts and finishes
	if !strings.Contains(a.console.Text(), "second-one") {
		t.Fatalf("the queued command should have run:\n%s", a.console.Text())
	}
	if len(a.cmdQueue) != 0 || a.running != nil {
		t.Fatalf("nothing should be left over: queue %v running %v", a.cmdQueue, a.running != nil)
	}
}

// When the running command has asked something — a line it wrote without
// finishing — Enter answers it instead of queuing.
func TestConsoleEnterAnswersAPrompt(t *testing.T) {
	a, _ := testApp(t)
	if runtime.GOOS == "windows" {
		typeText(a, "ping -n 30 127.0.0.1")
	} else {
		typeText(a, "sleep 30")
	}
	key(a, "Enter")
	if a.running == nil {
		t.Fatal("the command should be running")
	}
	a.console.Feed([]byte("Stage this hunk [y,n,q]? ")) // a question, no newline
	if !a.console.Pending() {
		t.Fatal("an unfinished line is what waiting for an answer looks like")
	}
	a.draw()
	if s := screenText(a); !strings.Contains(s, "Enter: answer the command") {
		t.Fatalf("the input row should say that Enter answers:\n%s", s)
	}
	typeText(a, "y")
	key(a, "Enter")
	if len(a.cmdQueue) != 0 {
		t.Fatalf("an answer must not be queued as a command: %v", a.cmdQueue)
	}
	if !strings.Contains(a.console.Text(), "y") {
		t.Fatalf("the answer should be echoed:\n%s", a.console.Text())
	}
	// Ctrl+Enter is the way to queue one anyway.
	typeText(a, "echo later")
	key(a, "Ctrl+Enter")
	if len(a.cmdQueue) != 1 {
		t.Fatalf("Ctrl+Enter should queue while a question is open: %v", a.cmdQueue)
	}
	key(a, "Ctrl+C")
	waitCommand(t, a)
}

// Dragging the mouse over console rows marks text and copies it on release.
func TestConsoleMouseSelectionCopies(t *testing.T) {
	a, _ := testApp(t)
	a.draw()
	typeText(a, "echo hello wide world")
	key(a, "Enter")
	waitCommand(t, a)
	a.draw()
	rows := strings.Split(screenText(a), "\n")
	y := -1
	for i, r := range rows {
		if strings.HasPrefix(r, "hello wide world") {
			y = i
		}
	}
	if y < 0 {
		t.Fatalf("output row not found:\n%s", screenText(a))
	}
	x := strings.Index(rows[y], "wide")
	a.handleEvent(tcell.NewEventMouse(x, y, tcell.ButtonPrimary, 0))
	a.handleEvent(tcell.NewEventMouse(x+8, y, tcell.ButtonPrimary, 0)) // drag
	a.draw()
	if !a.sel.active {
		t.Fatal("dragging should mark text")
	}
	a.handleEvent(tcell.NewEventMouse(x+8, y, tcell.ButtonNone, 0)) // release copies
	if a.clipboard != "wide worl" {
		t.Fatalf("copied %q", a.clipboard)
	}
	if !strings.Contains(a.status, "Copied") {
		t.Fatalf("status = %q", a.status)
	}
	// A key drops the marking; a whole-row drag yields the trimmed row.
	key(a, "Ctrl+O")
	if a.sel.active {
		t.Fatal("a key should drop the marking")
	}
	a.draw()
	rows = strings.Split(screenText(a), "\n")
	for i, r := range rows {
		if strings.HasPrefix(r, "hello wide world") {
			y = i
		}
	}
	a.handleEvent(tcell.NewEventMouse(0, y, tcell.ButtonPrimary, 0))
	a.handleEvent(tcell.NewEventMouse(a.w-1, y, tcell.ButtonPrimary, 0))
	a.handleEvent(tcell.NewEventMouse(a.w-1, y, tcell.ButtonNone, 0))
	if a.clipboard != "hello wide world" {
		t.Fatalf("whole row copied %q", a.clipboard)
	}
}

// Ctrl+C arriving as a console control event (the command switched the
// console to processed input) stops the command just like the key.
func TestInterruptEventStopsCommand(t *testing.T) {
	a, _ := testApp(t)
	if runtime.GOOS == "windows" {
		typeText(a, "ping -n 30 127.0.0.1")
	} else {
		typeText(a, "sleep 30")
	}
	key(a, "Enter")
	if a.running == nil {
		t.Fatal("command should be running")
	}
	start := time.Now()
	ev := &EventInterrupt{}
	ev.SetEventNow()
	a.handleEvent(ev)
	waitCommand(t, a)
	if time.Since(start) > 10*time.Second {
		t.Fatal("the interrupt took too long to stop the command")
	}
	if !strings.Contains(a.console.Text(), "^C") {
		t.Fatalf("console = %q", a.console.Text())
	}
	// Without a running command the event is ignored.
	a.handleEvent(ev)
	if a.quit {
		t.Fatal("an interrupt must not quit NEAR")
	}
}

func TestConsoleCtrlC(t *testing.T) {
	a, _ := testApp(t)
	if runtime.GOOS == "windows" {
		typeText(a, "ping -n 30 127.0.0.1")
	} else {
		typeText(a, "sleep 30")
	}
	key(a, "Enter")
	if a.running == nil {
		t.Fatal("command should be running")
	}
	// No prompt while the command runs; what is typed is input for the
	// command and shown on the input row without a prompt.
	typeText(a, "typed")
	promptRow := strings.Split(screenText(a), "\n")[a.h-2]
	if a.cmd.String() != "typed" || strings.Contains(promptRow, ">") || !strings.HasPrefix(promptRow, "typed") {
		key(a, "Ctrl+C")
		waitCommand(t, a)
		t.Fatalf("typed input should show without a prompt while running: cmd=%q row=%q", a.cmd.String(), promptRow)
	}
	key(a, "Enter") // sent to the command, which ignores it
	start := time.Now()
	key(a, "Ctrl+C")
	waitCommand(t, a)
	if time.Since(start) > 10*time.Second {
		t.Fatal("Ctrl+C took too long to stop the command")
	}
	if !strings.Contains(a.console.Text(), "^C") {
		t.Fatalf("console = %q", a.console.Text())
	}
}

func TestInteractiveDetection(t *testing.T) {
	a, _ := testApp(t)
	for cmd, want := range map[string]bool{
		"vim file.txt": true, "/usr/bin/vim x": true, "VIM.EXE x": true, "ssh host": true,
		"git status": false, "echo vim": false, "": false,
	} {
		if got := a.isInteractive(cmd); got != want {
			t.Errorf("isInteractive(%q) = %v, want %v", cmd, got, want)
		}
	}
}

func TestConsoleScroll(t *testing.T) {
	a, _ := testApp(t)
	for i := 0; i < 100; i++ {
		a.console.Println("line "+string(rune('A'+i%26)), tcell.StyleDefault)
	}
	a.hideAll = true
	a.draw()
	if !strings.Contains(screenText(a), "line V") { // last line: 99 % 26 = 21 -> V
		t.Fatalf("newest output should be visible:\n%s", screenText(a))
	}
	key(a, "PgUp")
	if a.console.scroll == 0 {
		t.Fatal("PgUp should scroll the console")
	}
	key(a, "End")
	if a.console.scroll != 0 {
		t.Fatal("End should scroll back to the bottom")
	}
}

// Aliases and functions from shell_rc are available to console commands.
func TestConsoleShellRC(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shells only")
	}
	a, root := testApp(t)
	rc := filepath.Join(root, "rc.sh")
	if err := os.WriteFile(rc, []byte("alias zzalias='echo via alias'\nzzfunc() { echo via function; }\ncd /\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.cfg.ShellRC = rc
	for _, sh := range []string{"sh", "bash"} {
		if _, err := exec.LookPath(sh); err != nil {
			continue
		}
		a.cfg.Shell = sh
		typeText(a, "zzalias; zzfunc; pwd")
		key(a, "Enter")
		waitCommand(t, a)
		out := a.console.Text()
		if !strings.Contains(out, "\nvia alias") || !strings.Contains(out, "\nvia function") {
			t.Fatalf("%s: console = %q", sh, out)
		}
		// The rc file's cd must not move the command out of the panel directory.
		// pwd prints the directory with links resolved (macOS keeps its
		// temporary directories behind one: /var is /private/var).
		ran := false
		for _, want := range []string{a.tab().Path, resolved(a.tab().Path)} {
			ran = ran || strings.Contains(out, "\n"+want+"\n") || strings.HasSuffix(out, "\n"+want)
		}
		if !ran {
			t.Fatalf("%s: command did not run in the panel directory: %q", sh, out)
		}
	}
	// A missing file is reported once and the command still runs.
	a.cfg.ShellRC = filepath.Join(root, "missing.sh")
	typeText(a, "echo still runs")
	key(a, "Enter")
	waitCommand(t, a)
	if !strings.Contains(a.console.Text(), "\nstill runs") {
		t.Fatalf("console = %q", a.console.Text())
	}
}

// resolved is p with symbolic links followed, or p itself.
func resolved(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return p
}
