# v0.4.6 verification

## Observed source causes

Fresh stores in v0.4.5 copied the OS hostname. A service could overwrite a configured role or label on each startup. Paired hosts could continue showing cached labels while the device was offline. v0.4.6 separates hardware diagnostics and habitat from the permanent fingerprint, and refreshes metadata after pinned authentication. Android now uses the stored role after the initial setup. The actual cause of the reported physical PT35 misidentification is awaiting the device check.

The previous native renderer drew communal facilities using the house silhouette. The new artwork has distinct silhouettes and stable variants. The building PNG, workspace and native renderers reuse the same source geometry.

## Reproduce software tests

```sh
go vet ./...
go test -race ./...
go test -v ./internal/familiar -run 'TestLittleArchitectsAndExplorersDemonstration|TestHostRetirementAndReplacement|TestHostLabelProfileAndDuplicateInstance|TestEncryptedIdentityCheckpoint|TestHomeAppearanceProgressionAndPrivatePermissions|TestAutonomousLeisureTravelAndReturn|TestNoveltyPrinterFailureAndDeduplication'
python scripts/embedded-habitat-smoke.py --binary ./familiar
python scripts/printstation-novelty-smoke.py --station-root /path/to/RC_Print_Station
```

The test fixtures cover obsolete-address reconciliation, replacement trust, a simultaneous copied key, backup decryption and activation, home access, distinct artwork and tiers, and optional autonomous travel. The existing three-resident tests exercise offline maintenance, construction, community activity and authenticated migration. The printer smoke test imports the real v0.8.4 core at commit `870c2a42d8edee07879074adf335888f7861128c` and injects a mock sender. It verifies disabled defaults, strict templates, safety priority, guarded busy state and deduplication after restart.

## Local release candidate checks

A 90.1-second headless Linux x64 sample ran three residents with no inference provider. Resident memory was about 19.8–25.9 MiB and average CPU use was 0.33% of one logical core. These figures describe a hosted sample. They are independent of physical power and display performance.

The real released v0.4.5 Linux executable was used for migration and upgrade smoke tests. The local update fixture exercised activation, checksum rollback, and preservation of three resident UUIDs, ownership epochs, pairing and the host identity.

## Limits

- Physical PT35, Collar Pet, e-paper hardware, Printstation and Epson acceptance remain open. The HTML habitat and monochrome frame renderers can be tested without hardware. The Printstation extension is opt-in.
- Known-address checks detect two independently reachable active copies. Two isolated networks or competing instances that are indistinguishable through one endpoint still require the operator to locate and shut down a copy. The encrypted backup procedure covers evacuated checkpoints only.
- An offline retirement without a proof requires the owner to confirm that the installation was evacuated and permanently stopped. Known resident ownership or unsettled journals block removal. Current state on an unreachable device cannot be verified automatically.
- Native Windows, Wayland and the X11 fallback use the shared building silhouettes. The X11 building overlay uses the compositor’s Shape extension.
- The APK signing identity follows the protected workflow configuration. A fallback signer may change between releases. Check the public fingerprint before updating an installed copy.
