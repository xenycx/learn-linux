#!/bin/sh
# RivetPanel build step with caching. RivetPanel runs the build command on
# every start and restart, even when nothing changed. This script skips the
# work that is already done:
#   1. npm ci only when package-lock.json changed (stamp in node_modules/).
#   2. vite build only when the sources changed (stamp in build/).
#   3. go build only when the Go sources changed (stamp in bin/).
# The lab image in static/vm/ stays in the workspace and is re-downloaded
# only when vm.lock.json points to a new one (scripts/fetch-vm.mjs).
set -eu
start=$(date +%s)

lock=$(sha256sum package-lock.json | cut -c1-16)
if [ -f node_modules/.lockhash ] && [ "$(cat node_modules/.lockhash)" = "$lock" ]; then
	echo "deps: unchanged, skipping npm ci"
else
	npm ci --include=dev --no-audit --no-fund
	echo "$lock" > node_modules/.lockhash
fi

src=$(find src static scripts drizzle package.json package-lock.json svelte.config.js vite.config.ts tsconfig.json vm.lock.json \
	-type f ! -path 'static/vm/*' 2>/dev/null | LC_ALL=C sort | xargs sha256sum | sha256sum | cut -c1-16)
if [ -f build/.srchash ] && [ "$(cat build/.srchash)" = "$src" ] && [ -f build/index.js ]; then
	echo "build: sources unchanged, skipping vite build"
else
	npm run build
	echo "$src" > build/.srchash
fi

# 3. The Go server (bin/learnlinux), only when Go sources changed. Go itself is
#    downloaded once into .cache/go (checked against Google's sha256), and the
#    build cache lives in .cache/go-build, so a small change builds in seconds.
#    The old app above stays built, so switching back is only a start command.
gover=$(sed -n 's/^go \([0-9.]*\)$/\1/p' go.mod)
case "$(uname -m)" in
	x86_64) goarch=amd64 ;;
	aarch64 | arm64) goarch=arm64 ;;
	*) echo "go: unknown machine $(uname -m)" >&2; exit 1 ;;
esac
goroot="$PWD/.cache/go"
if [ ! -x "$goroot/bin/go" ] || [ "$("$goroot/bin/go" env GOVERSION)" != "go$gover" ]; then
	echo "go: installing go$gover ($goarch)"
	tgz="go$gover.linux-$goarch.tar.gz"
	mkdir -p .cache
	wget -q -O ".cache/$tgz" "https://dl.google.com/go/$tgz"
	want=$(wget -q -O - "https://dl.google.com/go/$tgz.sha256")
	got=$(sha256sum ".cache/$tgz" | cut -c1-64)
	if [ "$want" != "$got" ]; then
		echo "go: sha256 mismatch for $tgz" >&2
		rm -f ".cache/$tgz"
		exit 1
	fi
	rm -rf "$goroot" && tar -C .cache -xzf ".cache/$tgz" && rm -f ".cache/$tgz"
fi
gosrc=$(find cmd internal go.mod go.sum -type f 2>/dev/null | LC_ALL=C sort | xargs sha256sum | sha256sum | cut -c1-16)
if [ -f bin/.srchash ] && [ "$(cat bin/.srchash)" = "$gosrc" ] && [ -x bin/learnlinux ]; then
	echo "go: sources unchanged, skipping go build"
else
	GOCACHE="$PWD/.cache/go-build" GOMODCACHE="$PWD/.cache/go-mod" GOPATH="$PWD/.cache/gopath" CGO_ENABLED=0 GOFLAGS=-trimpath \
		"$goroot/bin/go" build -ldflags "-s -w" -o bin/learnlinux ./cmd/learnlinux
	echo "$gosrc" > bin/.srchash
fi

echo "build step done in $(( $(date +%s) - start ))s"
