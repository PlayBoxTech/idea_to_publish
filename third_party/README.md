# Third-party code kept in this repo

## wails/

A copy of Wails v2.17.3 (`github.com/wailsapp/wails/v2`), used through the
`replace` line in `go.mod`, with one fix for Linux: changing the menu after
the window is open (greying items out, Open Recent) did nothing. Upstream:
- never kept the menu, so `MenuUpdateApplicationMenu` passed nil and returned;
- built a new GTK menu bar but never put it in the window (or showed its
  headings), and left the old one's shortcuts attached;
- ran GTK calls from Go goroutines instead of the main thread;
- would crash on a click from a menu its handler no longer knew.

Changed lines are marked `PATCHED (Idea to Press)`, in
`internal/frontend/desktop/linux/menu.go` and `gtk.go`. The whole change is
in `wails-linux-menu.patch`.

To upgrade Wails: copy the new version from `~/go/pkg/mod` here (make it
writable), apply the patch (`patch -p1 -d third_party/wails <
third_party/wails-linux-menu.patch`), and change the Wails version in
`go.mod` and the CLI install command in CLAUDE.md. Drop the copy and the
`replace` line if Wails fixes this upstream.
