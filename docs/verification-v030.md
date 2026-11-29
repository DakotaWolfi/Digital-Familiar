# v0.3.0 verification

The [release workflow](https://github.com/DakotaWolfi/Digital-Familiar/actions/workflows/verify.yml) gates packaging on Windows x64, Linux x64, native Linux ARM64 and the Android API 35 emulator. The checks include the published v0.2.1 upgrade, checksum validation, interrupted updates, authenticated migration and offline continuity.

The world fixtures exercise stable corner arrival, moving targets, blocked movement, cooldowns, overlapping positions, display bounds, pen and visibility settings, object drag and locks, independent reservations, carrying and dropping, inventory persistence and migration, cooperative construction, pausing and resuming, resource consumption and discovery under a cap. Browser tests exercise the world at desktop and mobile viewport sizes. The hosted Windows fixture drives a real pen and a native virtual-object drag.

## Known limitations

- Native desktop editing and the resizable pen are Windows features. Android and Linux use the dashboard habitat and workspace. Headless hosts simulate the world without graphics. Physical Windows multi-monitor and mixed-DPI behaviour remains to be checked on the affected machine.
- Construction coordinates are relative to a host's world viewport. Windows uses the pen or the first listed monitor for objects. Animation is a visual projection of the authoritative simulation, which ticks every three seconds. Decorations can overlap and are non-solid.
- Portability is applied to stowed personal items. Carried, placed and stored host-world objects stay at the source. Mixed-version hosts can forward opaque inventory data via migration. An older program does not manage the new world fields. Use a current runtime on a world once you have started building there.
- Android APK continuity depends on the protected release signer. Compare the published fingerprints. Move active residents to a trusted host before replacing an installation with a different certificate. [Signing and recovery](android-signing.md)
