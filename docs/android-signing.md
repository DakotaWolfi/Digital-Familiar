# Android release signing

The package name is `ch.collarpet.familiar.living`. Android requires the installed package and an in-place update to have a compatible signer. The update screen checks the package and current signer before opening Android's package installer. Android makes the final signature and permission decision.

## Keep the original resident and host history first

The v0.2.1 Living APK signer is recorded in the [v0.2.1 verification report](verification-v021.md). The public v0.2.0 Living APK was signed by a disposable runner key. The published certificate SHA-256 is `39a0187eace556e5dd54d20ba996ab7608f391f925db8e71f1f5f05d1917409a`. A private copy of that key was unavailable. Compare the certificate in the new release's verification to the installed version before attempting an in-place update.

If the keys differ, leave the installed app running. Move every local resident to a trusted paired Windows or Linux host. Verify its UUID, memories, home and journeys on the receiving host, and verify that the old Android app has zero residents and no pending transfers. Skip replacement if you cannot verify these conditions. Only once the familiar is safely settled, replace the empty Android installation with the new release. Android requires uninstalling the empty, differently signed installation before installing the new copy of the same package. That loses the old phone's local configuration and host UUID. Pair the fresh phone before migrating familiar residents back. If it should be their home, assign and reserve the new phone identity. The transferred familiar data and its migration history stay with the authoritative resident.

## Set a permanent owner-controlled signer

Create a private Android release key in an owner-controlled directory. Enter the password interactively and record it in your password manager.

```sh
keytool -genkeypair -keystore familiar-android-release.p12 -storetype PKCS12 \
  -alias digital-familiar -keyalg RSA -keysize 3072 -validity 10000 \
  -dname "CN=Digital Familiar Release"
keytool -list -v -keystore familiar-android-release.p12 -alias digital-familiar
```

Keep encrypted offline copies of the keystore and a separately recoverable password. Test the backup against its public SHA-256 certificate fingerprint. GitHub masks configured Actions secrets. Set `FAMILIAR_ANDROID_KEYSTORE_B64` to the unwrapped base64 representation of the file, `FAMILIAR_ANDROID_SIGNING_PASSWORD` to its password, and `FAMILIAR_ANDROID_SIGNING_ALIAS` to the key alias. Restrict who can change the release workflow or access protected signing secrets. From v0.4.7.2 onward, signing credentials are required for every published release. Set the optional repository variable `FAMILIAR_ANDROID_SIGNER_SHA256` to the lowercase public fingerprint without separators to pin the owner certificate.

Local signing uses `FAMILIAR_KEYSTORE`, `FAMILIAR_KEYPASS` and `FAMILIAR_KEY_ALIAS`. Inspect the resulting public certificate with `apksigner verify --print-certs APK`. The workflow verifies the package and records its signer in the release notes. The repository and published archives contain only public evidence. Release publication stops if the private-key entry is missing or invalid. Disposable test keys are used only for emulator builds. Keep the same owner key for future updates and retain its encrypted backup. [Android signing documentation](https://developer.android.com/studio/publish/app-signing)
