# Verification for v0.4.3

The focused runtime fixtures cover a three-familiar repair and expansion, component wear, its configured floor, disabled wear, restart, protected furniture, shelf contents and cancellation. Fixtures exercise actual saved simulation state in temporary households. The browser fixture covers the inspector, movement through mouse input and the action menu, hover and selection, occupancy, system theme detection, dark mode persistence and cross-tab changes.

The release runs the full Go race suite on Windows and Linux x64, the runtime on a native Linux ARM64 runner, and Android API 35 under emulation with the Windows runtime under Wine. It also tests upgrades from the published v0.4.2 runtime and packages both Linux architectures, Windows x64 and an Android ARM64 APK. [Workflow and results](https://github.com/DakotaWolfi/Digital-Familiar/actions/workflows/verify.yml)

## Scope and limits

Physical Windows, Android, Collar Pet and PT35 hardware was unavailable. The optional Linux X11 companion window continues using its existing system widgets. The theme applies throughout the local dashboard. Indoor rooms use a single bounded floor plan with sections and persistent local coordinates. Familiar walking poses describe their current activity and room, while exterior navigation remains under the desktop movement system. Cooperative games such as fetch continue in the exterior habitat. Android in-place replacement requires a matching signing certificate. Compare the fingerprints before installing to an inhabited phone.

## Published release results

The published tag points to `fd42048a8f0addbde66a90c701e145cc733d8b2e`. Hosted Windows x64 and Linux x64 regression suites, native Linux ARM64, Android API 35 interoperability and packaging passed. Chromium exercised the editor with keyboard-accessible controls, mouse dragging, touch input and two open tabs. The Android fixture completed three round trips to Windows and back on an emulator, including the case where Android hosted zero residents. [GitHub Actions run](https://github.com/DakotaWolfi/Digital-Familiar/actions/runs/46302485862)

All three public packages matched the release manifest and asset digests. The package verifier checked executable architectures, Windows subsystems, executable permissions, license bytes and archive contents. The shipped Linux and Android ARM64 runtimes reported v0.4.3 under QEMU. The public Linux updater activated v0.4.3 from v0.4.2 and preserved all three synthetic residents and the host identity. A separate occupied-house upgrade preserved the house, ownership, inventory UUID, occupant and exact legacy installation coordinates. The source scan found no credentials. [Release assets](https://github.com/DakotaWolfi/Digital-Familiar/releases/tag/v0.4.3)

## Android signer

| Public APK | Signing certificate SHA-256 |
| --- | --- |
| v0.4.2 | `589a579276b56db8ec33c6755b753056476efa0480edb6944d00ad079ef33990` |
| v0.4.3 | `ac5b89a79aed869f699c7881a7a56a3dc051029c78a777ddf5e96c1b08cea700` |

The public APK uses the workflow’s fallback signer. Android blocks a direct in-place update from the public v0.4.2 APK. Transfer the residents to a trusted paired host and settle pending migrations before replacing the empty phone app. The new phone installation has a new host identity. [Safe replacement and permanent signer setup](android-signing.md)
