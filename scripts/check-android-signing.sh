#!/bin/sh
# Verify the release key without printing any of its input credentials.
set -eu
missing=0
for name in FAMILIAR_ANDROID_KEYSTORE_B64 FAMILIAR_ANDROID_SIGNING_PASSWORD FAMILIAR_ANDROID_SIGNING_ALIAS; do
    case "$name" in
      FAMILIAR_ANDROID_KEYSTORE_B64) value=${FAMILIAR_ANDROID_KEYSTORE_B64:-} ;;
      FAMILIAR_ANDROID_SIGNING_PASSWORD) value=${FAMILIAR_ANDROID_SIGNING_PASSWORD:-} ;;
      FAMILIAR_ANDROID_SIGNING_ALIAS) value=${FAMILIAR_ANDROID_SIGNING_ALIAS:-} ;;
    esac
    if [ -z "$value" ]; then
        printf 'Missing Android signing secret %s\n' "$name" >&2
        missing=1
    fi
done
[ "$missing" -eq 0 ] || exit 1
[ "$#" -eq 1 ] || { echo 'Specify the private destination for the keystore.' >&2; exit 1; }
umask 077
keystore=$1
if ! printf '%s' "$FAMILIAR_ANDROID_KEYSTORE_B64" | base64 -d > "$keystore" 2>/dev/null; then
    rm -f "$keystore"
    echo 'Android signing keystore is not valid base64.' >&2
    exit 1
fi
if ! entry=$(keytool -J-Duser.language=en -J-Duser.country=US -list -v -keystore "$keystore"    -storepass:env FAMILIAR_ANDROID_SIGNING_PASSWORD -alias "$FAMILIAR_ANDROID_SIGNING_ALIAS" 2>/dev/null) ||
   ! printf '%s\n' "$entry" | grep -q '^Entry type: PrivateKeyEntry'; then
    rm -f "$keystore"
    echo 'Could not open the configured Android signing private-key entry.' >&2
    exit 1
fi
if ! keytool -exportcert -keystore "$keystore" -storepass:env FAMILIAR_ANDROID_SIGNING_PASSWORD    -alias "$FAMILIAR_ANDROID_SIGNING_ALIAS" -file "$keystore.cer" >/dev/null 2>&1; then
    rm -f "$keystore" "$keystore.cer"
    echo 'Could not read the public Android signing certificate.' >&2
    exit 1
fi
fingerprint=$(sha256sum "$keystore.cer" | cut -d ' ' -f1)
rm -f "$keystore.cer"
if [ -n "${FAMILIAR_ANDROID_SIGNER_SHA256:-}" ] && [ "$FAMILIAR_ANDROID_SIGNER_SHA256" != "$fingerprint" ]; then
    rm -f "$keystore"
    echo 'Configured Android signing certificate does not match the pinned public fingerprint.' >&2
    exit 1
fi
printf '%s\n' "$fingerprint"
