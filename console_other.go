//go:build !windows

package main

// ensureConsole is a no-op outside Windows: a terminal is either there or
// tcell reports its absence.
func ensureConsole() {}

// restoreConsoleInput is Windows-only; tcell owns the tty settings here.
func restoreConsoleInput() {}

// decodeConsoleOutput is Windows-only: elsewhere programs write UTF-8.
func decodeConsoleOutput(b []byte) []byte { return b }

// newConsoleDecoder is the same for a stream of reads; nothing is held back.
func newConsoleDecoder() (decode func([]byte) []byte, rest func() []byte) {
	return func(b []byte) []byte { return b }, func() []byte { return nil }
}
