#!/usr/bin/env bash
# Both APKs are CI fixtures. Their key matches the release key when available.
set -euo pipefail
app=ch.collarpet.familiar.living
script_dir=$(cd -- "$(dirname -- "$0")" && pwd)
version_code=$(python3 "$script_dir/release_metadata.py" --android-version-code)
adb install --no-incremental "$1"
before=$(adb shell dumpsys package "$app" | tr -d '\r')
grep -Em1 'versionCode=22( |$)' <<< "$before"
first=$(awk -F= '/firstInstallTime=/{print $2; exit}' <<< "$before")
test -n "$first"
adb install --no-incremental -r "$2"
after=$(adb shell dumpsys package "$app" | tr -d '\r')
grep -Em1 "versionCode=$version_code( |$)" <<< "$after"
last=$(awk -F= '/firstInstallTime=/{print $2; exit}' <<< "$after")
test "$first" = "$last"
echo 'Android accepted a newer APK signed by the same key and retained the installation.'
