#!/usr/bin/env bash
# Both APKs are CI fixtures. Their key matches the release key when available.
set -euo pipefail
app=ch.collarpet.familiar.living
adb install "$1"
before=$(adb shell dumpsys package "$app" | tr -d '\r')
grep -Eq 'versionCode=14( |$)' <<< "$before"
first=$(grep -m1 'firstInstallTime=' <<< "$before")
adb install -r "$2"
after=$(adb shell dumpsys package "$app" | tr -d '\r')
grep -Eq 'versionCode=15( |$)' <<< "$after"
test -n "$first" && grep -Fq "$first" <<< "$after"
echo 'Android accepted a newer APK signed by the same key and retained the installation.'
