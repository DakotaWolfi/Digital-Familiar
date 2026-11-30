#!/bin/sh
set -eu
root=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)
cd "$root"
sdk=${ANDROID_HOME:-${ANDROID_SDK_ROOT:-}}
bt=${BUILD_TOOLS:-"$sdk/build-tools/35.0.0"}
jar=${ANDROID_JAR:-"$sdk/platforms/android-35/android.jar"}
go=${GO:-go}
out=${OUT:-"$root/dist"}
mkdir -p "$out"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
mkdir -p "$work/classes" "$work/lib/arm64-v8a" "$work/assets"
cp LICENSE THIRD_PARTY_NOTICES.txt "$work/assets/"
CGO_ENABLED=0 GOOS=android GOARCH=arm64 "$go" build -buildvcs=false -trimpath -ldflags="-s -w" -o "$work/lib/arm64-v8a/libfamiliar.so" ./cmd/familiar
if [ -n "${ANDROID_NDK_HOME:-}" ]; then
  mkdir -p "$work/lib/x86_64"
  CGO_ENABLED=1 GOOS=android GOARCH=amd64 CC="$ANDROID_NDK_HOME/toolchains/llvm/prebuilt/linux-x86_64/bin/x86_64-linux-android26-clang" "$go" build -buildvcs=false -trimpath -ldflags="-s -w" -o "$work/lib/x86_64/libfamiliar.so" ./cmd/familiar
fi
"$bt/aapt2" compile --dir android/src/main/res -o "$work/res.zip"
set --
if [ "${FAMILIAR_TEST_APK:-0}" = 1 ]; then set -- --debug-mode; fi
app_id=${FAMILIAR_APPLICATION_ID:-ch.collarpet.familiar.living}
case "$app_id" in
  *[!a-zA-Z0-9_.]*) echo 'Invalid Android package name' >&2; exit 1 ;;
esac
sed "s/ch[.]collarpet[.]familiar[.]living[.]updates/$app_id.updates/" android/src/main/AndroidManifest.xml > "$work/AndroidManifest.xml"
if [ "$app_id" = ch.collarpet.familiar.living.hotfix ]; then
  sed 's/android:label="Digital Familiar Living"/android:label="Digital Familiar (Hotfix)"/' "$work/AndroidManifest.xml" > "$work/side-by-side.xml"
  mv "$work/side-by-side.xml" "$work/AndroidManifest.xml"
fi
"$bt/aapt2" link "$@" --rename-manifest-package "$app_id" -A "$work/assets" --manifest "$work/AndroidManifest.xml" -I "$jar" -o "$work/base.apk" "$work/res.zip"
java -m jdk.compiler/com.sun.tools.javac.Main -source 8 -target 8 -bootclasspath "$jar:$bt/core-lambda-stubs.jar" -d "$work/classes" android/src/main/java/ch/collarpet/familiar/*.java
(cd "$work/classes" && zip -qr "$work/classes.jar" .)
"$bt/d8" --lib "$jar" --min-api 26 --output "$work" "$work/classes.jar"
(cd "$work" && zip -q base.apk classes.dex && zip -qr -0 base.apk lib)
"$bt/zipalign" -p -f 4 "$work/base.apk" "$work/aligned.apk"
key=${FAMILIAR_KEYSTORE:-"$HOME/.android/debug.keystore"}
if [ ! -f "$key" ]; then
 [ -z "${FAMILIAR_KEYSTORE:-}" ] || { echo 'Signing keystore missing' >&2; exit 1; }
 mkdir -p "$(dirname "$key")"
 keytool -genkeypair -keystore "$key" -storepass android -keypass android -alias androiddebugkey -keyalg RSA -keysize 2048 -validity 10000 -dname "CN=Android Debug"
fi
export FAMILIAR_KEYPASS=${FAMILIAR_KEYPASS:-android}
"$bt/apksigner" sign --ks "$key" --ks-pass env:FAMILIAR_KEYPASS --ks-key-alias "${FAMILIAR_KEY_ALIAS:-androiddebugkey}" --out "$out/Familiar-android.apk" "$work/aligned.apk"
"$bt/apksigner" verify --verbose --print-certs "$out/Familiar-android.apk"
