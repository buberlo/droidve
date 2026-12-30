#!/usr/bin/env bash
set -euo pipefail

repo=$(cd "$(dirname "$0")/../.." && pwd)
work=${DROIDVE_WORK_DIR:-$repo/.droidve-work}
extract=$work/out/host/droidve-extract
mkdir -p "$work/tmp"
testdir=$(mktemp -d "$work/tmp/extract.XXXXXXXX")
trap 'rm -rf "$testdir"' EXIT
cd "$testdir"

mkdir -p src/usr/bin src/tmp
chmod 1777 src/tmp
ln -s usr/bin src/bin
printf '#!/bin/sh\nexit 0\n' > src/usr/bin/start
chmod 755 src/usr/bin/start
ln src/usr/bin/start src/usr/bin/alias
long=usr/bin/$(printf '%0120d' 1)
cp src/usr/bin/start "src/$long"
ln -s "/$long" src/link
for format in gnu pax ustar; do
    # ustar cannot encode a link target over 100 bytes.
    if [[ $format == ustar ]]; then
        mv "src/$long" src/usr/bin/short
        ln -sfn /usr/bin/short src/link
    fi
    tar --format="$format" -czf image.tar.gz -C src .
    sum=$(sha256sum image.tar.gz)
    "$extract" --extract - --dest "$format" --sha256 "${sum%% *}" < image.tar.gz
    [[ $(stat -c %a "$format/tmp") == 1777 ]]
    [[ $(stat -c %a "$format/bin/start") == 755 ]]
    [[ "$format/bin/start" -ef "$format/usr/bin/alias" ]]
    [[ $(readlink "$format/link") == "$(readlink src/link)" ]]
    diff -r --no-dereference src "$format"
done

head -c -5 image.tar.gz > truncated.tar.gz
if "$extract" --extract truncated.tar.gz --dest truncated; then
    echo "Accepted truncated gzip trailer" >&2
    exit 1
fi
