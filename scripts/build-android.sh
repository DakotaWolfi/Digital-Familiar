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
if [ -n "${FAMILIAR_KEYSTORE:-}" ]; then
  : "${FAMILIAR_KEYPASS:?Missing signing password}"
  : "${FAMILIAR_KEY_ALIAS:?Missing signing alias}"
  key="$FAMILIAR_KEYSTORE"
  if [ ! -f "$key" ]; then echo 'Signing keystore missing' >&2; exit 1; fi
elif [ "${FAMILIAR_TEST_APK:-0}" = 1 ]; then
  # The test signer only exists inside the temporary build directory.
  key="$work/test-signing.p12"
  FAMILIAR_KEYPASS=android
  FAMILIAR_KEY_ALIAS=androiddebugkey
  keytool -genkeypair -keystore "$key" -storepass android -keypass android -alias androiddebugkey -keyalg RSA -keysize 2048 -validity 2 -dname "CN=Disposable Digital Familiar test"
else
  echo 'Release APK requires a permanent keystore, password and alias.' >&2
  exit 1
fi
export FAMILIAR_KEYPASS
ndk=${ANDROID_NDK_HOME:-}
toolchain="$ndk/toolchains/llvm/prebuilt/linux-x86_64/bin"
if [ -z "$ndk" ] || [ ! -x "$toolchain/aarch64-linux-android26-clang" ]; then
  echo 'Set ANDROID_NDK_HOME to the Android NDK (r28c in CI).' >&2
  exit 1
fi
build_runtime() {
  arch=$1
  abi=$2
  compiler=$3
  mkdir -p "$work/lib/$abi"
  CGO_ENABLED=1 GOOS=android GOARCH="$arch" CC="$toolchain/$compiler"     "$go" build -buildvcs=false -trimpath -tags netcgo -ldflags="-s -w" -o "$work/lib/$abi/libfamiliar.so" ./cmd/familiar
}
build_runtime arm64 arm64-v8a aarch64-linux-android26-clang
if [ "${FAMILIAR_TEST_APK:-0}" = 1 ] || [ "${FAMILIAR_TEST_X86:-0}" = 1 ]; then
  build_runtime amd64 x86_64 x86_64-linux-android26-clang
fi

"$bt/aapt2" compile --dir android/src/main/res -o "$work/res.zip"
set --
if [ "${FAMILIAR_TEST_APK:-0}" = 1 ]; then set -- --debug-mode; fi
if [ "${FAMILIAR_TEST_X86:-0}" = 1 ] && [ -n "${FAMILIAR_TEST_VERSION_CODE:-}" ]; then
  case "$FAMILIAR_TEST_VERSION_CODE" in *[!0-9]*) exit 1 ;; esac
  set -- "$@" --replace-version --version-code "$FAMILIAR_TEST_VERSION_CODE"
fi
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
"$bt/apksigner" sign --ks "$key" --ks-pass env:FAMILIAR_KEYPASS --ks-key-alias "${FAMILIAR_KEY_ALIAS:-androiddebugkey}" --out "$out/Familiar-android.apk" "$work/aligned.apk"
"$bt/apksigner" verify --verbose --print-certs "$out/Familiar-android.apk"
