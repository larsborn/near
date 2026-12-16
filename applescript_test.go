//go:build !windows

package main

import "testing"

// A file name cannot end the AppleScript string it is put in: backslashes
// and quotes are both escaped, each once.
func TestAppleScriptString(t *testing.T) {
	for in, want := range map[string]string{
		`plain`:                   `plain`,
		`x\`:                      `x\\`,
		`say "hi"`:                `say \"hi\"`,
		`a\" & (do shell script)`: `a\\\" & (do shell script)`,
	} {
		if got := appleScriptString(in); got != want {
			t.Errorf("appleScriptString(%q) = %q, want %q", in, got, want)
		}
	}
}
