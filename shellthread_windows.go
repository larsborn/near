//go:build windows

package main

import (
	"runtime"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The shell thread owns every COM object of the context menu. It is a
// single-threaded apartment that dispatches window messages whenever it is
// not running a call: the shell marshals calls from its own threads into
// this apartment (the Properties sheet does, for one), and they are
// delivered as messages.

var (
	msgWaitForMultipleObjectsEx = user32.NewProc("MsgWaitForMultipleObjectsEx")
	peekMessageW                = user32.NewProc("PeekMessageW")
	translateMessage            = user32.NewProc("TranslateMessage")
	dispatchMessageW            = user32.NewProc("DispatchMessageW")
)

const (
	qsAllInput         = 0x04FF
	mwmoInputAvailable = 0x0004
	pmRemove           = 0x0001
)

var shellThread struct {
	once  sync.Once
	wake  windows.Handle // auto-reset: calls are queued
	tid   uint32         // the thread's id, so a call from it runs directly
	mu    sync.Mutex
	queue []func()
}

// onShellThread runs f on the shell thread and waits for it. A panic in f
// is raised again here, on the caller's side, where main's recover gives
// the terminal back.
func onShellThread(f func()) {
	shellThread.once.Do(startShellThread)
	if shellThread.wake == 0 || windows.GetCurrentThreadId() == shellThread.tid {
		f() // no thread to hand it to, or already on it
		return
	}
	done := make(chan any, 1)
	shellThread.mu.Lock()
	shellThread.queue = append(shellThread.queue, func() {
		defer func() { done <- recover() }()
		f()
	})
	shellThread.mu.Unlock()
	_ = windows.SetEvent(shellThread.wake)
	if p := <-done; p != nil {
		panic(p)
	}
}

func startShellThread() {
	wake, err := windows.CreateEvent(nil, 0, 0, nil)
	if err != nil {
		return
	}
	ready := make(chan uint32)
	go func() {
		defer guard()
		runtime.LockOSThread() // for ever: the apartment is this thread
		// S_FALSE (already initialised) comes back as an error; any real
		// failure shows in the shell calls themselves.
		_ = windows.CoInitializeEx(0, coinitApartmentThreaded)
		ready <- windows.GetCurrentThreadId()
		var msg [48]byte // MSG on 64-bit Windows
		for {
			_, _, _ = msgWaitForMultipleObjectsEx.Call(1, uintptr(unsafe.Pointer(&wake)), uintptr(windows.INFINITE), qsAllInput, mwmoInputAvailable)
			shellThread.mu.Lock()
			calls := shellThread.queue
			shellThread.queue = nil
			shellThread.mu.Unlock()
			for _, c := range calls {
				c()
			}
			for {
				if r, _, _ := peekMessageW.Call(uintptr(unsafe.Pointer(&msg[0])), 0, 0, 0, pmRemove); r == 0 {
					break
				}
				translateMessage.Call(uintptr(unsafe.Pointer(&msg[0])))
				dispatchMessageW.Call(uintptr(unsafe.Pointer(&msg[0])))
			}
		}
	}()
	shellThread.tid = <-ready
	shellThread.wake = wake
}
