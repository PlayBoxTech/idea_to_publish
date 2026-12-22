#!/bin/sh
# Installs Idea to Press for the current user, so it shows in the app
# launcher with its icon (and in the title bar and taskbar on Wayland,
# where the icon comes from the .desktop file, not from the window), and
# .itp books show its icon in the file manager and open in it.
#
#   build/linux/install.sh            install (or update) the built program
#   build/linux/install.sh uninstall  remove it again (books are not touched)
#
# Build first: wails build -tags webkit2_41
set -e

here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/../.." && pwd)
data=${XDG_DATA_HOME:-$HOME/.local/share}
bin=$HOME/.local/bin
name=idea-to-press

# No gtk-update-icon-cache here: a cache in the user's icon folder made
# Plasma stop finding the icon (it trusts the cache over the folder).
refresh() {
	command -v update-mime-database >/dev/null && update-mime-database "$data/mime" >/dev/null 2>&1 || true
	command -v update-desktop-database >/dev/null && update-desktop-database -q "$data/applications" || true
	command -v kbuildsycoca6 >/dev/null && kbuildsycoca6 >/dev/null 2>&1 || true
	command -v kbuildsycoca5 >/dev/null && kbuildsycoca5 >/dev/null 2>&1 || true
}

if [ "$1" = "uninstall" ]; then
	rm -f "$bin/$name" "$data/applications/$name.desktop" "$data/icons/hicolor/256x256/apps/$name.png" \
		"$data/icons/hicolor/256x256/mimetypes/application-x-$name.png" "$data/mime/packages/$name.xml"
	refresh
	echo "Idea to Press removed. Books, settings and backups were left alone."
	exit 0
fi

if [ ! -x "$root/build/bin/$name" ]; then
	echo "build/bin/$name not found: build it first (wails build -tags webkit2_41)." >&2
	exit 1
fi

mkdir -p "$bin" "$data/applications" "$data/icons/hicolor/256x256/apps" \
	"$data/icons/hicolor/256x256/mimetypes" "$data/mime/packages"
# Copy to a temporary name, then rename, so a running copy is not disturbed.
cp "$root/build/bin/$name" "$bin/.$name.new"
mv -f "$bin/.$name.new" "$bin/$name"
cp "$here/icon.png" "$data/icons/hicolor/256x256/apps/$name.png"
cp "$here/icon.png" "$data/icons/hicolor/256x256/mimetypes/application-x-$name.png"
cp "$here/$name-mime.xml" "$data/mime/packages/$name.xml"
# Full path in Exec: ~/.local/bin is not on every PATH.
sed "s|^Exec=[^ ]*|Exec=$bin/$name|" "$here/$name.desktop" >"$data/applications/$name.desktop"
refresh
# Open .itp books with Idea to Press when double-clicked.
command -v xdg-mime >/dev/null && xdg-mime default "$name.desktop" application/x-$name || true
echo "Installed: $bin/$name"
echo "Idea to Press is in the app launcher (Office). Restart it if it is running to see the icon."
