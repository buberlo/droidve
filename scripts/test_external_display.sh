#!/usr/bin/env bash
# Desktop JVM checks for the experimental external-display policy.
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
out="${TMPDIR:-/tmp}/droidve-external-display-test"
rm -rf "$out"
mkdir -p "$out"
javac --release 17 -d "$out" \
  "$root/android/src/de/droidve/app/ExternalDisplays.java" \
  "$root/scripts/external-display/ExternalDisplaysTest.java"
java -cp "$out" de.droidve.app.ExternalDisplaysTest
