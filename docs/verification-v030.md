# v0.3.0 verification

The [release workflow](https://github.com/DakotaWolfi/Digital-Familiar/actions/workflows/verify.yml) gates packaging on Windows x64, Linux x64, native Linux ARM64 and the Android API 35 emulator. The checks include the published v0.2.1 upgrade, checksum validation, interrupted updates, authenticated migration and offline continuity.

The world fixtures exercise stable corner arrival, moving targets, blocked movement, cooldowns, overlapping positions, display bounds, pen and visibility settings, object drag and locks, independent reservations, carrying and dropping, inventory persistence and migration, cooperative construction, pausing and resuming, resource consumption and discovery under a cap. Browser tests exercise the world at desktop and mobile viewport sizes. The hosted Windows fixture drives a real pen and a native virtual-object drag.

## Known limitations

- Native desktop editing and the resizable pen are Windows features. Android and Linux use the dashboard habitat and workspace. Headless hosts simulate the world without graphics. Physical Windows multi-monitor and mixed-DPI behaviour remains to be checked on the affected machine.
- Construction coordinates are relative to a host's world viewport. Windows uses the pen or the first listed monitor for objects. Animation is a visual projection of the authoritative simulation, which ticks every three seconds. Decorations can overlap and are non-solid.
- Portability is applied to stowed personal items. Carried, placed and stored host-world objects stay at the source. Mixed-version hosts can forward opaque inventory data via migration. An older program does not manage the new world fields. Use a current runtime on a world once you have started building there.
- Android APK continuity depends on the protected release signer. Compare the published fingerprints. Move active residents to a trusted host before replacing an installation with a different certificate. [Signing and recovery](android-signing.md)


## Published package results

The v0.3.0 release points to `2483ccac9f7819ac367a684900e421c8e002c2d7`. All four platform jobs and the packaging job passed. The native Windows fixture dragged a virtual component and confirmed its new saved position. It also checked pen bounds and quiet-mode restoration. The Ubuntu dashboard tests passed at 640×480 and 390×810. The Android emulator completed three return trips with Windows and retained its resident after Android was restarted. [Release workflow](https://github.com/DakotaWolfi/Digital-Familiar/actions/runs/46269577583)

All three public packages matched the downloaded `SHA256SUMS` and GitHub's asset digests. The downloaded Linux x64, Linux ARM64 and Android ARM64 runtimes reported their version offline. In a separate Linux fixture, the actual public v0.2.1 updater downloaded and installed v0.3.0. The same host UUID, three complete resident records and a pre-existing component's UUID and coordinates were verified after restart. [Public packages](https://github.com/DakotaWolfi/Digital-Familiar/releases/tag/v0.3.0)

The public v0.3.0 Android signing certificate SHA-256 is `78edc0fa1e1adfb4499a8b0dcfa51453a32edccea5347bfa6c9d51542e3e13e9`. It differs from the v0.2.1 certificate. Keep the old installation in place until every resident has been migrated and verified on a trusted host. [Android signing and migration](android-signing.md)
