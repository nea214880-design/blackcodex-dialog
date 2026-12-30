#!/usr/bin/env bash
set -euo pipefail
# Tool-only unpack; never installs or updates global packages.
out="${1:?usage: fetch-nsis-debian.sh NEW_OUTPUT_DIR}"
[[ "$out" == /* && ! -e "$out" ]]
mkdir -p "$out"; cd "$out"
curl --fail --location --silent --show-error https://deb.debian.org/debian/pool/main/n/nsis/nsis_3.13-1_amd64.deb -o nsis.deb
curl --fail --location --silent --show-error https://deb.debian.org/debian/pool/main/n/nsis/nsis-common_3.13-1_all.deb -o nsis-common.deb
printf '%s\n' '12a93aea3d2ee7f54c6c6449cc0b72ed7fbf7de8f53b639974a0a983175c5f06  nsis.deb' '5d66cf54a09214dd7874a038a94af42894066d1fb136d662619528b0c7ed1c8c  nsis-common.deb' | sha256sum -c
dpkg-deb -x nsis.deb root
dpkg-deb -x nsis-common.deb root
NSISDIR="$out/root/usr/share/nsis" "$out/root/usr/bin/makensis" -VERSION
