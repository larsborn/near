//go:build !windows

package main

import "github.com/gdamore/tcell/v2"

// watchSummon is Windows-only so far: elsewhere a global hotkey can start
// `near -search`, but there is no way yet to ask a running NEAR for it.
func watchSummon(tcell.Screen) {}
