# v0.4.1 verification

The release workflow requires native Windows x64 and Linux x64, native Linux ARM64, Android API 35 emulator interoperability, and package verification. The Windows and Linux fixtures open previously published v0.4.0 stores. The focused world tests exercise loose quotas, automatic cleanup, protected objects, house visits and inventory, carried gifts, fragment collection without duplication, head-first locomotion and German model instructions. Existing release tests cover migration, interrupted updates, offline operation, pickup and pen confinement.

## Known limits

- Windows wallpaper sampling reads PNG or JPEG data from the configured wallpaper file, or accepts a selected image in the dashboard. It does not use live desktop capture. Samples are bounded, stored locally, and are excluded from inference and unapproved portable inventory.
- House interiors use a lightweight inventory-backed view. Visitors and storing, eating and arranging objects are supported. Conversation and crafting retain the existing interaction and project screens. There is no separate interior crafting minigame. Bulk recycling removes objects without generating resources.
- Fetch is the coordinated object game with autonomous invitation support. Chase and tag share the existing pursuit behaviour. Puzzle and investigation are turn-based, without a separate simulated puzzle board.
- Automated inference checks use controlled compatible HTTP responses. They do not assess real model fluency. Inherited interface strings can still appear in English.
- Physical Windows mixed-DPI desktops, Android handsets, the Collar Pet board and the PT35 board remain field checks. CI exercises hosted desktops and an Android emulator.
- Android in-place installation depends on the signing key. Compare the certificate fingerprints before attempting an upgrade.
