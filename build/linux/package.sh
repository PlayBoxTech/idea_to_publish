#!/bin/sh
# Makes the Linux download: build/bin/idea-to-press-<version>-linux-<arch>.tar.gz,
# holding the program, install.sh and the files it installs.
#
# Run by release.sh, which builds the program for it first.
#
# Don't use wails build -clean: it empties build/bin, books and all.
set -e

here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/../.." && pwd)
name=idea-to-press
prog=$root/build/bin/$name

if [ ! -x "$prog" ]; then
	echo "build/bin/$name not found: build it first (build/linux/release.sh)." >&2
	exit 1
fi

# Refuse a program that wouldn't start on every 64-bit processor: one built
# on a Linux made for newer ones (CachyOS), or with GOAMD64 set higher.
command -v readelf >/dev/null || { echo "readelf (binutils) is needed to check the program." >&2; exit 1; }
isa=$(LC_ALL=C readelf -n "$prog" 2>/dev/null | sed -n 's/.*x86 ISA needed: //p')
goamd64=$(go version -m "$prog" | sed -n 's/.*GOAMD64=//p')
case "$isa $goamd64" in
*v[2-9]*)
	echo "build/bin/$name would not start on older processors (needs: $isa; Go: $goamd64)." >&2
	echo "Build it with build/linux/release.sh instead." >&2
	exit 1
	;;
esac

version=$(sed -n 's/^[[:space:]]*Version[[:space:]]*=[[:space:]]*"\([^"]*\)".*/\1/p' "$root/version.go")
[ -n "$version" ] || { echo "Version not found in version.go." >&2; exit 1; }
case $(uname -m) in
x86_64) arch=amd64 ;;
aarch64) arch=arm64 ;;
*) arch=$(uname -m) ;;
esac

dir=$name-$version-linux-$arch
out=$root/build/bin/$dir.tar.gz
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

mkdir "$tmp/$dir"
cp "$prog" "$here/install.sh" "$here/icon.png" "$here/$name.desktop" "$here/$name-mime.xml" "$tmp/$dir/"
cp "$root/LICENSE" "$root/THIRD_PARTY_NOTICES.md" "$tmp/$dir/"
cat >"$tmp/$dir/README.txt" <<EOF
Idea to Press $version for Linux

To install, open a terminal in this folder and run:

    ./install.sh

It installs Idea to Press for your user only (no password needed): the
program goes in ~/.local/bin, and it appears in your app launcher, under
Office. Books (.itp files) then open in it with a double-click.

Idea to Press needs WebKitGTK 4.1. If it isn't installed, install.sh says
so and gives the command to add it for your version of Linux.

To remove it again:

    ./install.sh uninstall

Your books, settings and backups are never touched.

More: https://github.com/PlayBoxTech/idea_to_publish
EOF
chmod 755 "$tmp/$dir/$name" "$tmp/$dir/install.sh"
chmod 644 "$tmp/$dir/icon.png" "$tmp/$dir/$name.desktop" "$tmp/$dir/$name-mime.xml" \
	"$tmp/$dir/LICENSE" "$tmp/$dir/THIRD_PARTY_NOTICES.md" "$tmp/$dir/README.txt"

tar -C "$tmp" --owner=0 --group=0 --numeric-owner -czf "$out.new" "$dir"
mv -f "$out.new" "$out"
echo "Made $out"
(cd "$(dirname "$out")" && sha256sum "$(basename "$out")")
