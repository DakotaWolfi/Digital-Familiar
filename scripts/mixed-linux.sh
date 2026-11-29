#!/bin/sh
# Linux development fixture: Windows PE under Wine and Android ARM64 PIE under QEMU/Bionic.
set -eu
root=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)
cd "$root"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
go=${GO:-go}
wine=${WINE64:-$(command -v wine || echo /usr/lib/wine/wine64)}
qemu=${QEMU_AARCH64:-qemu-aarch64}
debugfs=${DEBUGFS:-/usr/sbin/debugfs}
mkdir -p "$tmp/bionic/system/bin"
curl -fsSL 'https://android.googlesource.com/platform/prebuilts/runtime/+/android-12.0.0_r1/mainline/runtime/apex/com.android.runtime-arm64.apex?format=TEXT' -o "$tmp/apex.b64"
base64 -d "$tmp/apex.b64" > "$tmp/runtime.apex"
test "$(git hash-object "$tmp/runtime.apex")" = eec9cf76ef460f9a2c001ce57788d8814b7e1527
unzip -p "$tmp/runtime.apex" apex_payload.img > "$tmp/image"
"$debugfs" -R "dump bin/linker64 $tmp/bionic/system/bin/linker64" "$tmp/image"
chmod +x "$tmp/bionic/system/bin/linker64"
CGO_ENABLED=0 "$go" build -tags familiar_demo -o "$tmp/familiar" ./cmd/familiar
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 "$go" build -tags familiar_demo -o "$tmp/familiar.exe" ./cmd/familiar
CGO_ENABLED=0 GOOS=android GOARCH=arm64 "$go" build -tags familiar_demo -o "$tmp/android" ./cmd/familiar
python3 - "$tmp" "$wine" "$qemu" <<'PY'
import json,sys
from pathlib import Path
p=Path(sys.argv[1])
(p/'commands.json').write_text(json.dumps({'Windows':[sys.argv[2],str(p/'familiar.exe')],'Android':[sys.argv[3],'-L',str(p/'bionic'),str(p/'android')]}))
PY
export WINEPREFIX="$tmp/wine" WINEDEBUG=-all
"$wine" cmd.exe /c ver
python3 scripts/demo.py --binary "$tmp/familiar" --commands "$tmp/commands.json"
python3 scripts/demo.py --binary "$tmp/familiar" --commands "$tmp/commands.json" --faults
