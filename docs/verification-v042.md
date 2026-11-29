# Verification for v0.4.2

The focused Go fixtures exercise the monitor policy with left, right, upper and lower screens, negative virtual coordinates, mixed DPI sizes and a disconnected work area. A separate regression starts two companions in the observed opposite corners and checks their shared activity cannot swap their positions. These are simulated display geometries.

The neighbourhood fixture follows two local residents through permission checks, a visit, an actual cookie accepted and consumed, an exit after moving the den, two separately owned materials consumed at a shared bench, one permitted image patch carried into a house, collar configuration and a durable reopen. Collar pixels are checked across every frame and species. A paired-host fixture checks collar persistence across an authenticated ownership transfer.

The release workflow runs the Windows and Linux regression suites, a native ARM64 runtime, the Android emulator with a Windows build under Wine, the browser dashboard at 640×480 and 390×810, simulated interrupted journeys, the Windows upgrade helper and the verified updater. It tests a pinned published v0.4.1 package as a compatibility fixture before packaging. See the [verification workflow](https://github.com/DakotaWolfi/Digital-Familiar/actions/workflows/verify.yml) for individual run results.

## Verification limits

Physical multi-monitor Windows hardware, a physical Android phone, the Collar Pet Orange Pi and PT35 were unavailable for this verification. The desktop monitor habitat controls configure the native Windows overlays. Linux and Android retain the local dashboard and compatible world state. Live screen sampling remains disabled. A selected file or the Windows wallpaper file provides a source the runtime can constrain without continuously inspecting unrelated applications or risking protected or secure surfaces. Ordinary induced display changes and optional monitor labels should still be exercised on the owner's docking topology.

## Results for the published build

The public v0.4.2 tag is `0e64025df46808a0842d6d6ae0b47d8c94470bbd`. Windows and Linux x64 regression runs, the native Linux ARM64 job, the Android emulator job and publication passed. Native Windows smoke tests exercised existing overlay mouse handling and the packaged PowerShell upgrade. Chromium exercised the dashboard at 640×480 and 390×810, including collar controls and inventory inspection. [GitHub Actions verification](https://github.com/DakotaWolfi/Digital-Familiar/actions/runs/46299018946)

The Windows race runner exposed an interaction between the end of a game and autonomous tidying. Tidying now waits while residents rest, and the game regression verifies the actual end of the session. A separate Android attempt reported an unreachable emulator network before pairing. The rerun passed three Android-to-Windows round trips back to an empty Android host, lifecycle recovery and offline interactions. Windows ran under Wine for the emulator interoperability test.

The live Linux updater discovered, downloaded and activated the public v0.4.2 release from v0.4.1. It retained one authoritative host ID and three complete synthetic resident records. A separate upgrade comparison retained the existing house position, occupant, inventory UUID, history and all-monitor policy. The public Windows, Linux and Android archives matched the published checksums. Architecture, Windows executable types, license bytes and package contents were checked. The shipped Linux and Android ARM64 runtimes both printed the correct version under QEMU. The source secret scan passed. [Packages and checksums](https://github.com/DakotaWolfi/Digital-Familiar/releases/tag/v0.4.2)

## Android signing and upgrade

| Public APK | Signing certificate SHA-256 |
| --- | --- |
| v0.4.1 | `6f1a0652fde28388e1123e6c9ea089207973f3723cb692da12dd60feaa69bd4b` |
| v0.4.2 | `589a579276b56db8ec33c6755b753056476efa0480edb6944d00ad079ef33990` |

The v0.4.2 workflow used its temporary debug signer because the protected release signing credential was unavailable. Android blocks direct in-place replacement of the public v0.4.1 APK. Move all residents to a trusted paired host, verify they are active there and settle pending transfers before replacing the empty app. Pair the new installation and migrate the residents back. The reinstall creates a new phone host identity. [Safe upgrade and permanent signer setup](android-signing.md)

## Remaining limits

Cooperative fetch uses the exterior habitat. House interiors support occupants, carried possessions, gifts and storage. Windows application capture stays disabled because the project has no validated way to enforce application exclusions on an ongoing display capture. Windows' system picker selects a window or display, and display affinity applies to windows owned by the calling process. [Windows screen capture](https://learn.microsoft.com/en-us/windows/uwp/audio-video-camera/screen-capture) · [Window display affinity](https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-setwindowdisplayaffinity)
