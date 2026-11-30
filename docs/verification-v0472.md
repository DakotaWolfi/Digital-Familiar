# Android HTTPS and signing verification

## Diagnosis and tests

The arm64 APK shipped in v0.4.7.1 was built with `CGO_ENABLED=0`. That omitted Android's libc resolver and forced Go's Unix DNS path. The earlier x86-64 emulator fixture used cgo, and the fixture portal used a numeric address, so it did not cover the release build's hostname resolution. The new NDK build uses cgo and Go's `netcgo` preference for both Android ABIs. The Android supervisor also exports the active system certificates from `AndroidCAStore` into private app storage for the native runtime.

The credential-free check calls `GET /health.php`. TLS verifies the platform trust chain and hostname. The Android regression runs HTTPS from the installed APK to the real public hub, compares the native and forced pure-Go DNS paths, checks rejection of an untrusted TLS server, and enrolls a disposable Android host against a separate trusted test endpoint. Chromium covers the dashboard connection check and enrolment against a disposable PHP/MySQL hub. The public production check is read-only.

Use the dashboard button or `familiar travel-hub-test --url https://df-travel-hub.famosindustries.ch` to reproduce the credential-free check. The Android CI job uses an installed x86-64 emulator APK for the network tests and an ARM64 build with the same NDK recipe. Results on a physical Android device must be reported separately.

## Release signing gate

GitHub Actions must provide the owner keystore, password and alias. The preflight tests the private-key entry and checks an optional pinned public fingerprint. Release APKs must match that certificate. CI also checks rejection of missing credentials, and installs two emulator APKs with the same signer and consecutive version codes. With the owner secrets present, the upgrade pair uses the owner signer. Otherwise the upgrade pair uses an explicit disposable fixture key and publication is blocked. [Signing setup](android-signing.md)
