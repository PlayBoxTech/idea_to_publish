#!/bin/sh
# Builds the program for the Linux download, to run on any 64-bit Intel or
# AMD processor, then packages it (package.sh). Needs Docker or Podman.
#
#   build/linux/release.sh
#
# Why not just "wails build": every program gets a few startup pieces from
# the Linux it is built on. CachyOS (and others) make theirs for the newest
# processors, and the program then refuses to start on anything older ("CPU
# ISA level is lower than required"). So the program is compiled inside
# Ubuntu 22.04, whose pieces are for every processor, and which also keeps
# it working on Linux versions from 2022 on.
set -e

here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/../.." && pwd)
name=idea-to-press
image=idea-to-press-build:ubuntu-22.04

if command -v docker >/dev/null; then
	box=docker
elif command -v podman >/dev/null; then
	box=podman
else
	echo "Docker or Podman is needed to build the Linux download." >&2
	exit 1
fi
wails=$(command -v wails || echo "$(go env GOPATH)/bin/wails")
goroot=$(go env GOROOT)
mods=$(go env GOMODCACHE)

# Here: the page and the bindings (and the Go modules are fetched).
cd "$root"
"$wails" build -tags webkit2_41 -trimpath

# The build tools, kept as an image so only the first time is slow.
"$box" build -t "$image" - <<'EOF'
FROM ubuntu:22.04
RUN apt-get update && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
	gcc g++ pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev ca-certificates && rm -rf /var/lib/apt/lists/*
EOF

# In Ubuntu: the program. The source goes in and the program comes out
# through pipes, so nothing in this folder is touched by the container.
out=$root/build/bin/$name
trap 'rm -f "$out.new"' EXIT
tar -C "$root" --exclude=./.git --exclude=./build/bin --exclude=node_modules -cf - . |
	"$box" run --rm -i --network none --security-opt label=disable \
		-v "$goroot:$goroot:ro" -v "$mods:/mods:ro" -v "$wails:/wails:ro" \
		-e "GOROOT=$goroot" -e GOMODCACHE=/mods -e GOCACHE=/tmp/cache -e HOME=/tmp \
		-e GOPROXY=off -e GOTOOLCHAIN=local -e GOFLAGS=-mod=mod -e GOAMD64=v1 \
		"$image" sh -c '
			set -e
			export PATH="$GOROOT/bin:$PATH"
			mkdir /src && cd /src && tar -xf -
			/wails build -s -skipbindings -nosyncgomod -m -tags webkit2_41 -trimpath >&2
			cat build/bin/idea-to-press' >"$out.new"
chmod 755 "$out.new"
mv -f "$out.new" "$out"

"$here/package.sh"
