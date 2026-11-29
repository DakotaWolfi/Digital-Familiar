# v0.3.1 verification

The [release workflow](https://github.com/DakotaWolfi/Digital-Familiar/actions/workflows/verify.yml) gates the Windows, Linux and Android packages on all platform jobs. The distribution verifier checks each package against SHA256SUMS and validates the Windows and Linux executable types, Android ABI, license files and archive layout.

The Windows fixture exercises direct object dragging with default preferences, transparent sprite geometry, click-through, pen bounds, familiar pickup and drop, and the difference between dragging and petting. Portable regression tests cover the drag threshold, anchored scaling, negative monitor coordinates, pen limits, landing, relocated objects, intact reservations and preserved carried inventory. An upgraded v0.3.0 host retains its familiar identities and world data.

The desktop drag gestures are a Windows overlay feature. Linux and Android retain their workspace map and familiar controls. Windows CI provides a native runner. Physical multi-monitor and mixed-DPI desktops still need field verification. Some noninteractive or remote Windows sessions limit mouse capture. An interrupted capture is cancelled cleanly, and the familiar resumes once the pickup hold ends.

## Published package results

The [v0.3.1 release](https://github.com/DakotaWolfi/Digital-Familiar/releases/tag/v0.3.1) points to `43d5bf5f4d10ffb2c11351804ac9517b417b2542`. All platform jobs and the package publication job passed on that commit. [Release run](https://github.com/DakotaWolfi/Digital-Familiar/actions/runs/46273470539)

| Environment | Result |
| --- | --- |
| Native hosted Windows x64 | The native desktop fixture passed. It verified pickup and release, short-click petting, sprite transparency, direct virtual component dragging, pen bounds, and full click-through. The v0.3.0 GUI upgrade fixture passed with three residents. |
| Linux x64 and native Linux ARM64 | Race tests, migration recovery and upgrade tests passed. Linux x64 also passed isolated LAN discovery and the dashboard at 640×480 and 390×810. |
| Android API 35 x86-64 emulator | Three authenticated round trips from Android to Windows and back into an empty Android host passed. Tests covered Wi-Fi toggle, lock, rotation, backgrounding, process restart and offline interaction. The release ARM64 APK was built and verified separately. |

Independently downloaded all four public assets. The three packages matched both the release checksum manifest and GitHub's asset digests. The archive verifier checked the executable formats, package layouts, licenses and included documents against the tagged source. The downloaded Linux x64 binary, Linux ARM64 binary and Android ARM64 runtime reported v0.3.1 offline. The two ARM64 runtime checks used QEMU. No physical Windows mixed-DPI desktop or Android handset was used.

The actual v0.3.0 Linux updater downloaded and installed the published v0.3.1 package. The host UUID, three complete resident records, a board and a den survived. The board retained its new position and display across a second restart with one object UUID. Gitleaks reported no findings in the release commits or source tree.

## Android signing

The v0.3.1 public APK certificate SHA-256 is `210553b5a3d8188136cc23e9713534fb95f3884de4159106c08eb900e949910c`. The v0.3.0 certificate is `78edc0fa1e1adfb4499a8b0dcfa51453a32edccea5347bfa6c9d51542e3e13e9`. Android blocks a same-package update across these signers. Move all residents to a trusted paired host and confirm the old phone is empty before replacing the APK. Replacement creates a new phone host identity and requires pairing again. [Signing and migration instructions](android-signing.md)
