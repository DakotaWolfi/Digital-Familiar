# v0.4.1 verification

The release workflow requires native Windows x64 and Linux x64, native Linux ARM64, Android API 35 emulator interoperability, and package verification. The Windows and Linux fixtures open previously published v0.4.0 stores. The focused world tests exercise loose quotas, automatic cleanup, protected objects, house visits and inventory, carried gifts, fragment collection without duplication, head-first locomotion and German model instructions. Existing release tests cover migration, interrupted updates, offline operation, pickup and pen confinement.

## Known limits

- Windows wallpaper sampling reads PNG or JPEG data from the configured wallpaper file, or accepts a selected image in the dashboard. It does not use live desktop capture. Samples are bounded, stored locally, and are excluded from inference and unapproved portable inventory.
- House interiors use a lightweight inventory-backed view. Visitors and storing, eating and arranging objects are supported. Conversation and crafting retain the existing interaction and project screens. There is no separate interior crafting minigame. Bulk recycling removes objects without generating resources.
- Fetch is the coordinated object game with autonomous invitation support. Chase and tag share the existing pursuit behaviour. Puzzle and investigation are turn-based, without a separate simulated puzzle board.
- Automated inference checks use controlled compatible HTTP responses. They do not assess real model fluency. Inherited interface strings can still appear in English.
- Physical Windows mixed-DPI desktops, Android handsets, the Collar Pet board and the PT35 board remain field checks. CI exercises hosted desktops and an Android emulator.
- Android in-place installation depends on the signing key. Compare the certificate fingerprints before attempting an upgrade.

## Published package results

The public release tag points to `1dc82234e7e9d1407410c3b55c6d913ef9476a09`. Native Windows x64, Linux x64, native Linux ARM64, Android API 35 emulator and package publication jobs passed. The hosted Windows fixture exercised pickup, direct object drag, click-through and pen confinement. The native v0.4.0 Windows upgrade retained three local residents. Hosted Chromium verified actual house storage, exterior visibility, occupancy and retrieval at the PT35 and phone dashboard sizes, along with independent German speech and interface settings and sanitised inference diagnostics. Android completed three authenticated round trips into an empty phone host. [Release workflow](https://github.com/DakotaWolfi/Digital-Familiar/actions/runs/46293479711)

The three-resident runtime demonstration repeatedly brought a dug-up electronic component home, played fetch using one ball ID, transferred a carried gift, stored an autonomous fragment, protected a favourite during cleanup, and migrated portable inventory while keeping house storage local. A process restart preserved a house's occupants, inventory and history. The explicitly emulated Linux ARM64 Collar Pet and PT35 processes and Android ARM64 runtime passed the interrupted ownership-handover demo. No secret findings appeared in the release commits or source scan.

Independently downloaded all four [public assets](https://github.com/DakotaWolfi/Digital-Familiar/releases/tag/v0.4.1). Every package matched the published checksum manifest and GitHub's asset digest. Archive verification covered formats, ABI, permissions, documentation, license notices and package layout. The public Linux x64, Linux ARM64 and Android ARM64 executables reported v0.4.1, with QEMU used for the ARM64 checks.

The actual public v0.4.0 Linux updater downloaded and activated the public v0.4.1 package. It retained the host UUID, three complete familiar records including speech and species settings, a completed den and a buried component. The upgraded den accepted the original ball into storage using the same UUID. The full visual demonstration remains a walkthrough and a suite of runtime and browser fixtures. Physical multi-monitor input and a live LM Studio model remain unverified.

## Android signing

The public v0.4.1 APK certificate SHA-256 is `6f1a0652fde28388e1123e6c9ea089207973f3723cb692da12dd60feaa69bd4b`. The v0.4.0 certificate is `c5cf281593c303cc8646f56dbef706b78a7a0c62b306bb9542197848cd4cdc38`. Before replacing the differently signed app, migrate and verify every resident on a trusted paired host. Replace the empty phone installation and pair the new installation. [Android signing and migration](android-signing.md)
