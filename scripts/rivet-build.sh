#!/bin/sh
# RivetPanel build step with caching. RivetPanel runs the build command on
# every start and restart, even when nothing changed. This script skips the
# work that is already done:
#   1. npm ci only when package-lock.json changed (stamp in node_modules/).
#   2. vite build only when the sources changed (stamp in build/).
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

echo "build step done in $(( $(date +%s) - start ))s"
