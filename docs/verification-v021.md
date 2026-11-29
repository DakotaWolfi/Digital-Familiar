# v0.2.1 verification and supported paths

Platform checks run in [Verify and package Familiar](https://github.com/DakotaWolfi/Digital-Familiar/actions/workflows/verify.yml). Publication depends on the Windows x64, Linux x64, native Linux ARM64 and Android emulator jobs. The packager verifies its allowed files, included license bytes, executable architectures and SHA-256 manifest before creating a release.

Regression coverage includes Unicode renaming on a remote authority, round-trip palette persistence, exact-name deletion confirmation, optional private backup, unresolved migrations, signed tombstones, other resident isolation, stale records, SemVer and release channels, platform selection, checksum errors, interrupted staging, upgrade locking and checkpoint persistence with three residents. The detached handoff fixture tests a rejected altered executable and a verified new build, each with three unchanged resident records. The published v0.2.0 Windows and Linux executables were used as upgrade fixtures. The existing fault, native Windows desktop, DNS-SD, offline and Android round-trip/lifecycle checks remain enabled.

The XML Android manifest declares Living's existing application ID at packaging time. The updater requires a compatible signer for an in-place install. The release notes record the public signer fingerprint. The [signing and side-by-side household recovery guide](android-signing.md) gives the safe path when keys differ.

## Limitations

- The current Windows and Android hardware were unavailable for direct verification. Desktop GUI tests run on native hosted Windows. Android's regression suite uses an API 35 x64 emulator with a separately built debug APK. The ARM64 release APK is checked as a signed distributable.
- An upgraded peer rejects a deleted familiar and removes stale copies when it learns the signed marker. Earlier peers cannot enforce deletion markers. Upgrade the household before deleting a familiar that may appear in old snapshots. Restoring every host from a pre-deletion backup loses the markers on those hosts. The app has no restore command that revives a retired UUID.
- The optional deletion backup is a private JSON record on the former authoritative host, under `deleted-backups` in its existing state directory. Update backups include private host credentials. Keep both kinds of backup private.
- The original artwork has no collar or accessory layer. The seven supported regions span all existing poses. The original named appearance remains the fallback and survives resetting an edited palette.
- Desktop updates require a writable per-user executable. The packaged Linux user service `familiar.service` can be restarted without changing its unit. Custom unit names, root-owned installations and hardware-specific wrappers use the verified staging files and the usual service manager.
- There is no automatic installation. Application updates do not restore old ownership snapshots. If a restart is interrupted, open About on the authoritative host and use **Resolve interrupted upgrade**. Leave the state directory in place.


## Published package results

The public tag `v0.2.1` points to `2093f585f58d96bdf9d38704711535c3ab5b1e6c`. Windows x64 and Linux x64 passed the suite, the published v0.2.0 upgrade, checksum rejection, and the three-resident application update and rollback fixtures. Native Linux ARM64 passed its runtime and fault fixtures. The Android API 35 emulator passed its three repeated return trips, restart and the separately signed original-app coexistence test. [Release workflow](https://github.com/DakotaWolfi/Digital-Familiar/actions/runs/46253876968)

The public Windows ZIP, Linux ZIP and Android APK matched the downloaded SHA256SUMS and GitHub's asset digests. The public Linux x64 and ARM64 and Android ARM64 executables reported their version and project URL offline. A separate desktop test downloaded the public Linux ZIP via the integrated updater, verified it, activated the new binary, and confirmed the same host, three complete resident records and loopback endpoint. [Release assets](https://github.com/DakotaWolfi/Digital-Familiar/releases/tag/v0.2.1)

The downloaded Android APK's signing certificate SHA-256 was `e0cfabf3e39d42be899ad94aba0296459d62ebb6336184ef190f7c78a3196789`. It differs from the v0.2.0 Living signer. The build retained the existing package name. Follow the [resident migration procedure](android-signing.md) before replacing that installed app. The five implementation commits and distribution file allowlists were checked for private material. No credentials or personal runtime files were detected.
