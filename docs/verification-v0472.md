# Android HTTPS and signing verification

## Diagnosis and tests

The arm64 APK shipped in v0.4.7.1 was built with `CGO_ENABLED=0`. That omitted Android's libc resolver and forced Go's Unix DNS path. The earlier x86-64 emulator fixture used cgo, and the fixture portal used a numeric address, so it did not cover the release build's hostname resolution. The new NDK build uses cgo and Go's `netcgo` preference for both Android ABIs. The Android supervisor also exports the active system certificates from `AndroidCAStore` into private app storage for the native runtime.

The credential-free check calls `GET /health.php`. TLS verifies the platform trust chain and hostname. The Android regression runs HTTPS from the installed APK to the real public hub, compares the native and forced pure-Go DNS paths, checks rejection of an untrusted TLS server, and enrolls a disposable Android host against a separate trusted test endpoint. Chromium covers the dashboard connection check and enrolment against a disposable PHP/MySQL hub. The public production check is read-only.

A public HTTP 429 confirms DNS and verified HTTPS reached the portal but leaves API health unverified for that run. Each emulator job makes one live health request. Enrollment and authenticated API checks run against the fixture.

Use the dashboard button or `familiar travel-hub-test --url https://df-travel-hub.famosindustries.ch` to reproduce the credential-free check. The Android CI job uses an installed x86-64 emulator APK for the network tests and an ARM64 build with the same NDK recipe. Results on a physical Android device must be reported separately.

## Recorded verification

| Environment | Result |
| --- | --- |
| Local Linux x64 | `go vet ./...` and `go test -race -count=1 ./...` passed. Upgrade and rollback from the published v0.4.7.1 Linux binary preserved three resident IDs, the host UUID, ownership, a house, inventory and configuration. |
| Chromium and disposable PHP/MySQL hub | The credential-free dashboard button, enrollment, guest visits, recall, and recovery passed. The test deliberately breaks the connection to check the error displayed by the dashboard. |
| Hosted Linux x64, Windows x64 and Linux ARM64 | The platform regression suites, durable migration and upgrade checks, and native Windows desktop tests passed. |
| Android API 35 x86-64 emulator | The installed app reached the real public hub over verified HTTPS. Forcing the Go DNS resolver with the same trust roots reproduced the DNS failure. Against the test hub, the app rejected the untrusted certificate and then completed enrollment, publish and poll with the explicit fixture trust anchor. Three Android/Windows round trips and side-by-side identity recovery passed. A version-code 14 to 15 update signed with the same disposable fixture key retained the original installation. |
| Physical Android ARM64 | The ARM64 runtime was cross-built. No physical phone test was performed. Production was used only for the public health check. |

[Hosted desktop and ARM64 results](https://github.com/DakotaWolfi/Digital-Familiar/actions/runs/46528859373) · [Android HTTPS, recovery and update results](https://github.com/DakotaWolfi/Digital-Familiar/actions/runs/46529762243/job/142240263716)

## Release signing gate

GitHub Actions must provide the owner keystore, password and alias. The preflight tests the private-key entry and checks an optional pinned public fingerprint. Release APKs must match that certificate. CI also checks rejection of missing credentials, and installs two emulator APKs with the same signer and consecutive version codes. With the owner secrets present, the upgrade pair uses the owner signer. Otherwise the upgrade pair uses an explicit disposable fixture key and publication is blocked. [Signing setup](android-signing.md)

At the candidate check, GitHub Actions reported the keystore, password and alias missing. Verification of the permanent signer and publication require those secrets. [Signing readiness result](https://github.com/DakotaWolfi/Digital-Familiar/actions/runs/46529762239)
