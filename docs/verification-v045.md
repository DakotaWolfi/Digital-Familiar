# v0.4.5 verification

## Reproduced implementation defects

- The overview used a floated CSS background sourced from the full four-column animation atlas and relied on CSS dimensions to isolate a frame. The dashboard had one background element per resident, with an automatic refresh that destroyed and recreated each card. The revised page loads a dedicated 32 × 32 pose image and retains the card nodes through refresh. Combined status strings formerly bypassed translation of the individual phrases.
- The workspace helper source flattened all online residents, including residents on other devices. Construction validation accepts only local residents, and workshop projects require access. The house page reused the visitor selector for invitations and could select its own owner by default. The revised interface gets named local choices and explanations from the authoritative host. It keeps selected helpers while the active project refreshes.
- The old scheduler only started structural repairs below 76%, used a long shared inspection interval, and only planned repairs for locally owned houses. Supply discovery competed with ordinary random discovery, and delivery could stall when house storage was full. Installed objects had no separate maintenance queue. The new scheduler assesses each component, keeps persistent projects and schedules actual targeted search and delivery work.

## Hosted and simulated coverage

- The browser regression exercises one cropped portrait per resident, customised species/colour/collar pixels, German status, dark and light rendering, selection persistence, and multiple project invitations at 1000 × 680, 640 × 480, and 390 × 810 at device scale factors 1, 1.25 and 2. A separate PT35-sized browser scenario changes a paired host’s visitor policy, applies an electronics resource profile, pauses travel on both online hosts and saves a familiar’s destination list.
- The accelerated household test begins three houses at 50% and an installed bench at 48%. It checks real material search and progress, restoration of all components above 90%, preservation of the bench’s build quality, and ordinary rest, play or social activity.
- The combined offline demonstration runs the production scheduler on two paired loopback hosts. Three occupied houses and one vacant house are repaired, a house expands, several builders contribute to a shared building, a real LED comes home in transferable inventory and is used by the original lighting project, and both host stores are reopened to verify persistence.
- Additional transport tests cover denied visitors, low battery, a permission change after prepare, interrupted release recovery, an unreachable origin, and manual recall. Existing migration, home reservation, Windows/Android interoperability and rendering tests remain in the release workflow.

## Local release-candidate measurements

A 180.3 second real-time Linux x64 sample with three residents and inference disabled observed ten activities, 19.5–27.1 MiB resident memory and 0.21% average CPU measured against one logical core. This was a headless hosted process. It provides a reference for the simulation, with physical PT35 desktop and battery measurements still pending.

A live upgrade from the downloaded v0.4.4 Linux binary preserved the three fixture residents, their ownership epochs, full records and host UUID. The detached updater exercised both verified activation and rollback when the executable checksum was invalid.

## Published package verification

The [v0.4.5 release](https://github.com/DakotaWolfi/Digital-Familiar/releases/tag/v0.4.5) points to commit `b3da5a924391dc6492a34c8bd5bac938440bed3c`. The [release run](https://github.com/DakotaWolfi/Digital-Familiar/actions/runs/46313447931) passed on native Windows x64, Linux x64, native Linux ARM64, and Android API 35 on the x86-64 emulator. The Android workflow exercised three round trips with the Windows build under Wine, including empty-phone admission, network changes and process restart. The Linux run exercised native Sway at 640 × 480.

All three public downloads matched the manifest. The package verifier checked archive contents, executable architectures, Linux permissions, and the embedded MIT licence and third-party notices. The public Linux x64 and emulated Linux ARM64 and Android ARM64 executables reported v0.4.5. The detached updater activated the downloaded Linux package and preserved all three sample resident records, ownership epochs and the host UUID. A deliberately incorrect executable checksum triggered rollback. The local online updater discovery check was blocked by an HTTP 403 from GitHub’s public release API. A separate manual replacement with the published Linux executable preserved the original v0.4.4 house UUID, owner, condition, installed furnishing UUID, and interior placement alongside all three residents.

| Package | SHA-256 |
| --- | --- |
| Windows x64 ZIP | `4d59a606660e2e7e85327a69f631dedd78d02250465c13aba732089e0ecee70c` |
| Linux x64 and ARM64 ZIP | `2ab64102877cd654e72354aabbedd37b1f074e7dd0dc96757c4ab31750366a0b` |
| Android ARM64 APK | `499631c2c32409f803ed56de2ffa03e2cfbf3cd0538d5e64590b3381c19a322d` |

The downloaded Android APK signer is `222d49b3ffa5b8f44a45d07a3c05de0f50869d7d8f5954bb38e3fb19ade2c26f`. The public v0.4.4 signer was `06f7f8bedca0804fd8b5b74421b903e55b6e991690002c2d1ee885f0de34b0bb`. For this pair of packages, migrate all residents to a trusted host and verify arrival and completed transfers before replacing the empty v0.4.4 Android app. [Android replacement procedure](android-signing.md)

For a byte-for-byte package verification from source, use the release tag checkout with `python scripts/verify-release.py /path/to/downloads`.

## Limits of the release

- PT35, Collar Pet and personal Windows/Android devices require a physical confirmation pass. The automated portable host models power and supplies for test purposes.
- Autonomous travel is for resource expeditions associated with lighting. Social and exploratory visits across hosts remain manual. There is one outstanding expedition per origin, and at least one resident stays behind. Pausing from the dashboard reaches online hosts only. Resource and admission policies are enforced by each host.
- Warehouse and workshop are the initial autonomous communal projects. A playground, café and gallery can be built manually and use the existing shared world interactions. Specialty lending contracts, negotiated exchanges and roles for public buildings are outside this release.
- Existing installed improvements gain part-level condition, quality, UUID-based maintenance and contributor records. The default action restores condition. Item-specific upgrade trees are limited to the existing house features and levels.
- Public Android packages can only upgrade an installed application in place if Android accepts the signing certificate. The published fingerprint is included in the GitHub release notes. [Safe Android upgrade](android-signing.md)
