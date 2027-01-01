#!/usr/bin/env bash
# Build the deliberately broken launcher only in a disposable copy.
set -euo pipefail
repo="$(cd "$(dirname "$0")/.." && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
cp -R "$repo/core" "$work/core"
cd "$work/core"
cp "$repo/scripts/failed_update.go.fixture" internal/runtime/failed_update_test.go
cat >internal/protocol/packages/gitea.sh <<'SH'
#!/bin/sh
set -eu
printf 'broken migration' > "$1"
exit 42
SH
if [[ $# == 0 ]]; then
 go test ./internal/runtime -run '^Test(FailedLauncherRecovery|RollbackPolicyWriteFailure|UpdateApprovalExpires|GiteaAndNextcloudUpdatePolicy|FailedLauncherSwapPreservesRollback)$' -count=1 -v
elif [[ $# == 2 && $1 == --android ]]; then
 GOOS=android GOARCH=arm64 CGO_ENABLED=0 go test -c -o "$work/test" ./internal/runtime
 remote="$(adb -s "$2" shell mktemp -d /data/local/tmp/dve-update.XXXXXXXX | tr -d '\r')"
 [[ "$remote" =~ ^/data/local/tmp/dve-update\.[A-Za-z0-9]{8}$ ]]
 trap 'adb -s "$2" shell rm -rf "$remote"; rm -rf "$work"' EXIT
 adb -s "$2" push "$work/test" "$remote/test" >/dev/null
 adb -s "$2" shell "TMPDIR=$remote $remote/test -test.run '^Test(FailedLauncherRecovery|RollbackPolicyWriteFailure|UpdateApprovalExpires|GiteaAndNextcloudUpdatePolicy|FailedLauncherSwapPreservesRollback)$' -test.v"
else
 echo 'Usage: test_update_recovery.sh [--android serial]' >&2
 exit 2
fi
