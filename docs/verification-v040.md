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

## Published package results

The public release points to `73f8ef73a9728c2afcdc5b49df2ceb0790b0e239`. Native Windows x64, Linux x64, native Linux ARM64, Android API 35 emulator and package publication jobs passed. [Release workflow](https://github.com/DakotaWolfi/Digital-Familiar/actions/runs/46279926408)

The Windows test exercised sprite pickup, direct object movement, pen confinement and click-through. Its v0.3.1 GUI upgrade kept three resident records. The Linux browser fixtures exercised the 640×480 and 390×810 layouts, including a German interface, German offline dialogue, independent species selection and persistent conversation history. Android emulator interoperability included three authenticated return trips from Windows to an empty phone runtime. Separate QEMU runs exercised the Android ARM64 and Linux ARM64 binaries with interrupted migration, and verified that a familiar retained its species, language and conversation history on return from Android.

Independently downloaded all four public assets. Every package matched both the checksum manifest and GitHub's digest. Archive verification covered executable formats, ABI, documentation, license notices and the exact package layout. The public Linux x64, Linux ARM64 and Android ARM64 runtimes all reported v0.4.0. The two ARM64 executable checks used QEMU. Gitleaks found no secrets in the source or the release commits.

The installed public v0.3.1 Linux updater downloaded and activated the published v0.4.0 build. The host UUID, all three complete resident records and an existing circuit board survived the update. In a separate runtime restart test, a buried ball kept its location and UUID, and retrieval restored a single object. No physical Windows mixed-DPI desktop or Android handset was used.

Live model engines were represented by HTTP protocol fixtures in automation. Background text generation supports consequential discovery events. Conversation sessions use deterministic, bounded turns and never copy private memories between participants. Optional model-assisted social dialogue and memory summaries are available as separate actions.

## Android signing

The public APK certificate SHA-256 is `c5cf281593c303cc8646f56dbef706b78a7a0c62b306bb9542197848cd4cdc38`. The v0.3.1 public fingerprint was `210553b5a3d8188136cc23e9713534fb95f3884de4159106c08eb900e949910c`. Android blocks the same-package replacement across these signers. Move residents and verify them on a paired host before replacing an empty Android installation, then pair the new installation. [Signing and migration instructions](android-signing.md)
