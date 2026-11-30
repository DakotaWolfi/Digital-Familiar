# Global Travel Hotfix verification

The published v0.4.7 frontend referenced `/global-travel.js` but its HTTP dispatcher could return 404 for that URL. The owner confirmed the one-line fix in a locally built Windows runtime and enrolled the HP laptop on the production Travel Hub without resetting the household.

- The HTTP regression parses both served HTML pages and checks that each referenced local script returns HTTP 200, a JavaScript content type and the embedded asset bytes.
- The Chromium workflow uses two local applications and a disposable PHP/MySQL hub over HTTPS. It clicks through enrolment, guest admission, discovery, departure, recall and return. It checks the original resident ID and private memory after return.
- The upgrade workflow exercises published v0.4.7 state and the new Windows upgrade helper. A separate fixture uses the new version parser with a v0.4.7 identity to exercise verified installer handoff and rollback. Published v0.4.7 does not recognise four-component release tags. Its first hotfix installation is manual.
- Android build verification checks both package IDs, version code and version name and records the public certificate. A separately signed emulator fixture checks installation beside v0.4.7 and encrypted identity restoration.

The production portal deployment and its database name fix are independent of the application. The local CI fixture is pinned to the deployed portal source.

## Release results

The published v0.4.7 Linux binary reproduced the JavaScript HTTP 404. The hotfix served the embedded script as JavaScript. Chromium repeated enrolment, hosting, destination discovery, departure, recall and return using the downloaded v0.4.7.1 Linux archive and a disposable PHP/MySQL portal. The portal fixture came from the deployed database-name hotfix commit `e3cf85b`.

Windows x64, Linux x64 and native ARM64, and Android API 35 emulator CI passed. The Windows job exercised the packaged PowerShell upgrade helper against public v0.4.7. The Android emulator restored a separately signed side-by-side installation from the v0.4.7 encrypted checkpoint, returned a resident with its memories and inventory, and kept the old Android app installed. These Android results are emulator results.

The four published packages matched the SHA-256 manifest. The independent archive check verified architectures, executable modes and the MIT and third-party notices. Linux x64 ran directly. Linux and both Android ARM64 binaries reported v0.4.7.1 in QEMU.

The new updater automatically selected, verified and staged the published Linux ZIP with fixture release metadata. GitHub returned HTTP 403 to the live discovery request from this test environment. Installer activation and failed-update rollback ran with the published hotfix binary and preserved three resident IDs, their ownership epochs, the host identity, a house, inventory and settings.

Both public Android APKs have the same v0.4.7.1 certificate, with SHA-256 `9f768b26f2b87fd3f9c2c475fc07a811b4e4a5eb5c87a67cf938a4ba1c4c3379`. The v0.4.7 certificate is `97fb97290a548fddb83ab4c4b1c7c23631b4a13f50e6082f32294da31d12372d`. The old runner's key was unavailable, so Android will reject the standard APK as an in-place update from that release. The alternate APK supports the documented migration without an uninstall.

[Release CI](https://github.com/DakotaWolfi/Digital-Familiar/actions/runs/46483784213) · [Public packages](https://github.com/DakotaWolfi/Digital-Familiar/releases/tag/v0.4.7.1)
