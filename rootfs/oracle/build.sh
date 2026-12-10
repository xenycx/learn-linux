#!/usr/bin/env bash
# Builds out/oracle.erofs: sqlplus for the Oracle SQL subject. A small
# read-only disk (label kworacle) that only Oracle lessons attach; the lab
# mounts it at /opt/oracle (see oracleScript in lab/personalize.mjs).
# Oracle Instant Client (Basic Light + SQL*Plus, Linux ARM64), unmodified,
# under Oracle's free use terms. Needs docker (for mkfs.erofs with zstd).
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
out="$here/../../out"; mkdir -p "$out"
work=$(mktemp -d); trap 'rm -rf -- "$work"' EXIT
base=https://download.oracle.com/otn_software/linux/instantclient
for z in instantclient-basiclite-linux-arm64.zip instantclient-sqlplus-linux-arm64.zip; do
  curl -fsSL -o "$work/$z" "$base/$z"
  (cd "$work" && unzip -qo "$z")
done
ic=$(cd "$work" && ls -d instantclient_* | head -1)
mkdir -p "$work/root/bin" "$work/root/network/admin"
mv "$work/$ic" "$work/root/"
cat > "$work/root/bin/sqlplus" <<EOF
#!/bin/sh
# Oracle Instant Client sqlplus with the lab's settings.
IC=/opt/oracle/$ic
export LD_LIBRARY_PATH="\$IC\${LD_LIBRARY_PATH:+:\$LD_LIBRARY_PATH}"
export TNS_ADMIN="\${TNS_ADMIN:-/etc/oracle}"
export NLS_LANG="\${NLS_LANG:-AMERICAN_AMERICA.AL32UTF8}"
exec "\$IC/sqlplus" "\$@"
EOF
chmod 755 "$work/root/bin/sqlplus"
tar --numeric-owner --owner=0 --group=0 -C "$work/root" -cf "$work/oracle.tar" .
docker run --rm -v "$work:/w" docker.io/library/fedora:latest sh -c \
  'dnf -q -y install erofs-utils >/dev/null 2>&1 && mkfs.erofs -L kworacle -zzstd,level=15 -C131072 -Efragments --tar=f /w/oracle.erofs /w/oracle.tar >/dev/null && fsck.erofs /w/oracle.erofs >/dev/null'
cp "$work/oracle.erofs" "$out/oracle.erofs"
sha256sum "$out/oracle.erofs"
ls -lh "$out/oracle.erofs"
