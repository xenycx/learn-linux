#!/usr/bin/env bash
# Builds out/rocky9.erofs: the Rocky Linux 9 lab image for unkernel.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
out="$here/../../out"; mkdir -p "$out"
tag=learn-linux/rocky9:latest
docker build --platform linux/arm64 -t "$tag" "$here"
cid=$(docker create --platform linux/arm64 "$tag" /bin/true)
trap 'docker rm -f "$cid" >/dev/null' EXIT
docker export "$cid" > "$out/rocky9.tar"
# kw-image: changes whenever the tree changes.
id="rocky9-$(sha256sum "$out/rocky9.tar" | cut -c1-12)"
mkdir -p "$out/extra/usr/lib" && echo "$id" > "$out/extra/usr/lib/kw-image"
tar --append -f "$out/rocky9.tar" -C "$out/extra" usr/lib/kw-image
rm -f "$out/rocky9.erofs"
docker run --rm -v "$out:/out" docker.io/library/fedora:latest sh -c \
  'dnf -q -y install erofs-utils >/dev/null 2>&1 && mkfs.erofs -L kwroot -zzstd,level=15 -C131072 -Efragments --tar=f /out/rocky9.erofs /out/rocky9.tar && fsck.erofs /out/rocky9.erofs'
echo "$id" > "$out/rocky9.id"
ls -lh "$out/rocky9.erofs"
