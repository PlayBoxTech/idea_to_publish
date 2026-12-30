# Third-party code kept in this repo

## wails/

A copy of Wails v2.17.3 (`github.com/wailsapp/wails/v2`), used through the
`replace` line in `go.mod`, with two fixes for Linux.

**Menus:** changing the menu after the window is open (greying items out,
Open Recent) did nothing. Upstream:
- never kept the menu, so `MenuUpdateApplicationMenu` passed nil and returned;
- built a new GTK menu bar but never put it in the window (or showed its
  headings), and left the old one's shortcuts attached;
- ran GTK calls from Go goroutines instead of the main thread;
- would crash on a click from a menu its handler no longer knew.

**File windows:** upstream always shows GTK's own, which on Plasma looks out of
place and hides drives mounted under `/mnt`. Now the desktop's own window is
used (the FileChooser portal, through `GtkFileChooserNative`), and GTK's where
there is no such portal (folders need version 3 of it). GTK only uses portals
when `GTK_USE_PORTAL=1` is set before it starts, so `frontend.go` sets it
unless it is already set; starting the app with `GTK_USE_PORTAL=0` keeps
GTK's windows.

Changed lines are marked `PATCHED (Idea to Press)`, in `menu.go`, `gtk.go`,
`window.c` and `frontend.go` in `internal/frontend/desktop/linux`. The whole
change is in `wails-linux.patch`.

To upgrade Wails: copy the new version from `~/go/pkg/mod` here (make it
writable), apply the patch (`patch -p1 -d third_party/wails <
third_party/wails-linux.patch`), and change the Wails version in
`go.mod` and the CLI install command in CLAUDE.md. Drop the copy and the
`replace` line if Wails fixes this upstream.
