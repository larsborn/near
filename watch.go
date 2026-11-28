package main

import (
	"github.com/fsnotify/fsnotify"
)

// fsOp is the kind of change a watcher reports.
type fsOp int

const (
	fsCreate   fsOp = iota // a file or directory appeared (also: renamed to)
	fsRemove               // a file or directory vanished (also: renamed from)
	fsOverflow             // events were lost; the index must be rebuilt
)

type fsEvent struct {
	Op   fsOp
	Path string
}

// fsWatcher is a filesystem change source. Recursive backends watch a whole
// tree per Add; others need one Add per directory.
type fsWatcher interface {
	Add(dir string) error
	Recursive() bool
	Events() <-chan fsEvent
	Close() error
}

// fsnotifyWatcher is the portable backend (inotify, kqueue, or a
// non-recursive ReadDirectoryChangesW): one watch per directory.
type fsnotifyWatcher struct {
	w      *fsnotify.Watcher
	events chan fsEvent
	done   chan struct{} // closed by Close, so a blocked send gives up
}

func newFsnotifyWatcher() (fsWatcher, error) {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	fw := &fsnotifyWatcher{w: w, events: make(chan fsEvent, 4096), done: make(chan struct{})}
	go fw.loop()
	return fw, nil
}

func (fw *fsnotifyWatcher) loop() {
	defer guard()
	defer close(fw.events)
	for {
		select {
		case ev, ok := <-fw.w.Events:
			if !ok {
				return
			}
			switch {
			case ev.Has(fsnotify.Create):
				if !fw.send(fsEvent{fsCreate, ev.Name}) {
					return
				}
			case ev.Has(fsnotify.Remove) || ev.Has(fsnotify.Rename):
				if !fw.send(fsEvent{fsRemove, ev.Name}) {
					return
				}
			}
		case err, ok := <-fw.w.Errors:
			if !ok {
				return
			}
			if err == fsnotify.ErrEventOverflow && !fw.send(fsEvent{Op: fsOverflow}) {
				return
			}
		}
	}
}

func (fw *fsnotifyWatcher) Add(dir string) error   { return fw.w.Add(dir) }
func (fw *fsnotifyWatcher) Recursive() bool        { return false }
func (fw *fsnotifyWatcher) Events() <-chan fsEvent { return fw.events }

// send delivers an event unless the watcher has been closed: by then nobody
// may be reading Events() any more, and the loop would never end.
func (fw *fsnotifyWatcher) send(e fsEvent) bool {
	select {
	case fw.events <- e:
		return true
	case <-fw.done:
		return false
	}
}

func (fw *fsnotifyWatcher) Close() error {
	select {
	case <-fw.done:
	default:
		close(fw.done)
	}
	return fw.w.Close()
}
