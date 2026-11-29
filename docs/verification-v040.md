# v0.4.0 verification

The release workflow gates packaging on native Windows, Linux x64, native Linux ARM64 and an Android API 35 emulator. It checks the published v0.3.1 upgrade fixture, migration, interrupted updates, desktop input and package checksums. The conversation fixtures use synthetic models on loopback HTTP. They cover model listing, context isolation, user-selected language, cancelled generation during migration and offline fallback. World fixtures cover feeding, digging, moving the reserved fetch ball, three-player rotation, pillow construction, relocation, owner labels and pixel permissions.

## Known limitations

- Physical Windows mixed-DPI hardware, physical Android handsets and the Orange Pi and Raspberry Pi boards still need field verification for this release.
- German covers runtime dialogue, the major dashboard controls and desktop menus. Some inherited diagnostic text, error strings and free-form construction or history entries still appear in English.
- The automated inference fixtures exercise API contracts and fallback. Model quality and resource consumption depend on the installed model, hardware and prompt.
- Chase and tag use the same two-player pursuit movement. Joint puzzle and inspection rotate a real object through participants without simulating a separate puzzle board.
- Pixel mosaics preserve their source tiles and use a bounded reduced-resolution preview. Desktop pixel sampling is disabled. Wallpaper fragments can be imported by selecting the wallpaper file.
- Configured owner labels appear on the workspace map. Windows desktop objects show owner names in their inspection window.
- Android in-place updates depend on the release signer. Compare public fingerprints and follow the signing guide if the APK uses a different key.
