# v0.4.6 verification

## Observed source causes

Fresh stores in v0.4.5 copied the OS hostname. A service could overwrite a configured role or label on each startup. Paired hosts could continue showing cached labels while the device was offline. v0.4.6 separates hardware diagnostics and habitat from the permanent fingerprint, and refreshes metadata after pinned authentication. Android now uses the stored role after the initial setup. The actual cause of the reported physical PT35 misidentification is awaiting the device check.

The previous native renderer drew communal facilities using the house silhouette. The new artwork has distinct silhouettes and stable variants. The building PNG, workspace and native renderers reuse the same source geometry.

## Reproduce software tests

```sh
go vet ./...
go test -race ./...
go test -v ./internal/familiar -run 'TestLittleArchitectsAndExplorersDemonstration|TestHostRetirementAndReplacement|TestHostLabelProfileAndDuplicateInstance|TestEncryptedIdentityCheckpoint|TestHomeAppearanceProgressionAndPrivatePermissions|TestAutonomousLeisureTravelAndReturn|TestNovelty'
python scripts/embedded-habitat-smoke.py --binary ./familiar
python scripts/printstation-novelty-smoke.py --station-root /path/to/RC_Print_Station
```

The test fixtures cover obsolete-address reconciliation, replacement trust, a simultaneous copied key, backup decryption and activation, home access, distinct artwork and tiers, and optional autonomous travel. The existing three-resident tests exercise offline maintenance, construction, community activity and authenticated migration. The printer smoke test imports the real v0.8.4 core at commit `870c2a42d8edee07879074adf335888f7861128c` and injects a mock sender. It verifies disabled defaults, strict templates, safety priority, guarded busy state and deduplication after restart.

## Local release candidate checks

A 90.1-second headless Linux x64 sample ran three residents with no inference provider. Resident memory was 19.9–26.6 MiB and average CPU use was 0.14% of one logical core. The sample observed building, carrying, collecting, exploring and object inspection. The separate unattended, accelerated simulation exercised house upgrades, communal construction and resource trips. These figures describe the hosted headless sample.

## Hosted and published release checks

| Test environment | Outcome |
| --- | --- |
| GitHub Actions Windows x64 | Race checks, native companion rendering and input, and durable upgrades passed. |
| GitHub Actions Linux x64 | Race checks, two-way mDNS on an isolated virtual LAN, upgrades, native headless Sway at 640 × 480, Chromium habitat, and Printstation priority with a mock sender passed. |
| GitHub Actions Linux ARM64 | Native race checks, upgrade and normal and interrupted migration journeys passed. |
| GitHub Actions Android API 35 x86-64 emulator | Three Android–Windows round trips through an uninhabited Android host passed, including rotation, Wi-Fi changes, backgrounding and process restart. Windows ran under Wine for these interoperability checks. |
| Public Windows ZIP, Linux ZIP and Android ARM64 APK | All three downloads matched SHA-256 checksums, expected architectures and packaged license notices. Public Linux x64 and the Linux and Android ARM64 runtime binaries reported v0.4.6, with the ARM64 binaries executed under QEMU. |

The public v0.4.5 and v0.4.6 Linux executables passed verified activation and failed-update rollback. The fixture preserved all three resident UUIDs, ownership epochs, pairing and the host identity.

The published Android APK uses a runner-generated fallback certificate. The protected permanent signing key was unavailable. The certificate SHA-256 is `c8e7a7d80520f9de81ac905397fb4de4993f3a4f9a0f042bad0daf6a59e4d985`. The v0.4.5 public certificate SHA-256 is `222d49b3ffa5b8f44a45d07a3c05de0f50869d7d8f5954bb38e3fb19ade2c26f`. Follow the upgrade guide before replacing a populated Android installation.

[Development CI](https://github.com/DakotaWolfi/Digital-Familiar/actions/runs/46393291361) · [Release CI](https://github.com/DakotaWolfi/Digital-Familiar/actions/runs/46394943698) · [Public packages](https://github.com/DakotaWolfi/Digital-Familiar/releases/tag/v0.4.6)

## Limits

- Physical PT35, Collar Pet, e-paper hardware, Printstation and Epson acceptance remain open. The Android document picker was compiled with the app, and encrypted restore was exercised by the Go tests. The physical Android document-picker round trip is on the hardware checklist. The Printstation extension is opt-in.
- Known-address checks detect two independently reachable active copies. Two isolated networks or competing instances that are indistinguishable through one endpoint still require the operator to locate and shut down a copy. The encrypted backup procedure covers evacuated checkpoints only.
- An offline retirement without a proof requires the owner to confirm that the installation was evacuated and permanently stopped. Known resident ownership or unsettled journals block removal. Current state on an unreachable device cannot be verified automatically.
- Native Windows, Wayland and the X11 fallback use the shared building silhouettes. The X11 building overlay uses the compositor’s Shape extension.
