#!/bin/sh
# Installs Idea to Press for the current user, so it shows in the app
# launcher with its icon (and in the title bar and taskbar on Wayland,
# where the icon comes from the .desktop file, not from the window), and
# .itp books show its icon in the file manager and open in it.
#
#   ./install.sh            install (or update) the program
#   ./install.sh uninstall  remove it again (books are not touched)
#
# Works from the unpacked Linux download (the program beside this script)
# and from the source folder after a build (build/bin/idea-to-press):
#   wails build -tags webkit2_41 && build/linux/install.sh
set -e

here=$(cd "$(dirname "$0")" && pwd)
data=${XDG_DATA_HOME:-$HOME/.local/share}
bin=$HOME/.local/bin
name=idea-to-press

# Installed into the home folder of whoever runs it, so not as root:
# with sudo it would go to root's home, where nobody would find it.
if [ "$(id -u)" = 0 ]; then
	echo "Run this without sudo: Idea to Press is installed for your own user." >&2
	exit 1
fi

# The package command for what the program needs, for this distro.
needs() {
	ids=""
	[ -r /etc/os-release ] && ids=$(. /etc/os-release && echo "$ID $ID_LIKE")
	case " $ids " in
	*" arch "*) echo "sudo pacman -S --needed webkit2gtk-4.1" ;;
	*" fedora "* | *" rhel "*) echo "sudo dnf install webkit2gtk4.1" ;;
	*" suse "* | *" opensuse "*) echo "sudo zypper install libwebkit2gtk-4_1-0" ;;
	*" debian "* | *" ubuntu "*) echo "sudo apt install libwebkit2gtk-4.1-0" ;;
	*) echo "" ;;
	esac
}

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

# The download has the program beside this script; the source folder
# has it in build/bin after a build.
if [ -x "$here/$name" ]; then
	prog=$here/$name
elif [ -x "$here/../bin/$name" ]; then
	prog=$(cd "$here/../bin" && pwd)/$name
else
	echo "$name not found: build it first (wails build -tags webkit2_41)." >&2
	exit 1
fi

# Libraries the program can't find. Checked before installing, but it
# installs anyway: the missing library can be added afterwards.
missing=""
if command -v ldd >/dev/null; then
	missing=$(ldd "$prog" 2>&1 | grep -E 'not found' || true)
fi

# COSMIC looks for icon folders only when it starts, so its launcher
# doesn't see one made now until the next login.
relogin=""
case "$XDG_CURRENT_DESKTOP" in
*COSMIC*) [ -d "$data/icons/hicolor" ] || relogin=1 ;;
esac

mkdir -p "$bin" "$data/applications" "$data/icons/hicolor/256x256/apps" \
	"$data/icons/hicolor/256x256/mimetypes" "$data/mime/packages"
# Copy to a temporary name, then rename, so a running copy is not disturbed.
cp "$prog" "$bin/.$name.new"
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
[ -z "$relogin" ] || echo "If the icon is missing in the launcher, log out and back in."

if [ -n "$missing" ]; then
	echo
	if echo "$missing" | grep -q 'GLIBC'; then
		echo "WARNING: this version of Linux is too old for Idea to Press."
		echo "It needs one from 2022 or later (for example Ubuntu 22.04, Debian 12 or Fedora 36)."
	else
		echo "WARNING: Idea to Press can't start yet. It needs WebKitGTK 4.1, which isn't installed."
		cmd=$(needs)
		if [ -n "$cmd" ]; then
			echo "Install it with this command (it asks for your password), then start Idea to Press:"
			echo
			echo "    $cmd"
		else
			echo "Install the WebKitGTK 4.1 package with your system's software manager."
		fi
	fi
	echo
	# The first few only: without WebKitGTK the list is about 20 lines.
	echo "Missing:"
	echo "$missing" | head -n 4 | sed 's/^[[:space:]]*/    /'
	[ "$(echo "$missing" | wc -l)" -le 4 ] || echo "    …"
	exit 2
fi
