package main

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// Opening a book from the file manager (double-clicking a .itp): the file
// comes as an argument on the command line. Only one copy of the app runs:
// a second launch hands its book to the running one (SingleInstanceLock),
// so the same book is never open in two windows.

// singleInstanceID names the app for Wails' single-instance lock.
var singleInstanceID = "ideatopress-8d0c3f6e-0d55-4c6b-9a43-2f1d5b7e2a61"

// bookArg returns the first argument naming an existing book file
// (.itp, or 0.0.1 alpha's .sqlite), as a full path, or "".
func bookArg(args []string) string {
	for _, arg := range args {
		if arg == "" || strings.HasPrefix(arg, "-") {
			continue
		}
		arg = strings.TrimPrefix(arg, "file://")
		ext := strings.ToLower(filepath.Ext(arg))
		if ext != FileExt && ext != OldFileExt {
			continue
		}
		abs, err := filepath.Abs(arg)
		if err != nil {
			continue
		}
		if fi, err := os.Stat(abs); err == nil && fi.Mode().IsRegular() {
			return abs
		}
	}
	return ""
}

// absArgs makes book arguments full paths in place. Wails passes a second
// launch's arguments to the first with the program's folder, not the one
// it was started in, so a relative path would be read from the wrong place.
func absArgs(args []string) {
	for i, arg := range args {
		if p := bookArg([]string{arg}); p != "" {
			args[i] = p
		}
	}
}

// StartFile returns the book named on the command line, once; the page
// opens it instead of showing the welcome screen.
func (a *App) StartFile() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	p := a.startFile
	a.startFile = ""
	a.startAsked = true
	return p
}

// fileOpened is macOS's way of opening a book from Finder (Mac.OnFileOpen):
// macOS passes no arguments, but sends the file as an event, both when the
// double-click starts the app and when it is already running. Before the
// page has asked for StartFile the book waits there; after, it goes to the
// page like a second launch's book on Windows and Linux.
func (a *App) fileOpened(path string) {
	p := bookArg([]string{path})
	if p == "" {
		return
	}
	a.mu.Lock()
	if !a.startAsked {
		a.startFile = p
		a.mu.Unlock()
		return
	}
	a.mu.Unlock()
	// Called on macOS's main thread: emit from another so the page's
	// JavaScript, also run there, can't wait on this call.
	go func() {
		if a.ctx == nil {
			return
		}
		runtime.WindowUnminimise(a.ctx)
		runtime.WindowShow(a.ctx)
		runtime.EventsEmit(a.ctx, "open:file", p)
	}()
}

// singleInstance is the lock: a second launch brings this window forward
// and, if it named a book, opens it here (through the page, so the open
// scene is saved first).
func (a *App) singleInstance() *options.SingleInstanceLock {
	return &options.SingleInstanceLock{
		UniqueId: singleInstanceID,
		OnSecondInstanceLaunch: func(d options.SecondInstanceData) {
			if a.ctx == nil {
				return
			}
			runtime.WindowUnminimise(a.ctx)
			runtime.WindowShow(a.ctx)
			if p := bookArg(d.Args); p != "" {
				runtime.EventsEmit(a.ctx, "open:file", p)
			}
		},
	}
}
