# Everything in Its Place verification

[Issue #13](https://github.com/DakotaWolfi/Digital-Familiar/issues/13) describes the physical v0.4.10 observations. All screenshots here use a synthetic household in Chromium. They contain generated fixture residents and possessions.

## Before and after

| v0.4.10 | v0.4.10.1 |
| --- | --- |
| [Inventory at 640 × 480](inventory-before.png) | [Inventory at 640 × 480](inventory-after.png) |
| [Wolf and cat poses](companions-before.png) | [Wolf and cat poses](companions-after.png) |

[Installed shelf contents and member inspection](shelf-after.png) · [German Buildings dashboard at phone size](buildings-after.png)

The seven crystals in the inventory fixture appear on seven cards in v0.4.10. The new view shows three cards for five ordinary crystals, one uncommon crystal and one gift. The ordinary group spans two physical stacks. Four pieces occupy one of the shelf's eight slots and one is on the room's storage floor. The manually placed stone stays in its original position. Its automatically stored counterpart appears when room trays are enabled.

## Compatibility

Display grouping uses item kind, display name, material, rarity, condition and any deliberate split. Physical capacity also uses the building and container and holds at most twelve per stack. Two owners can share physical space while each object retains its own access checks. Moves and crafting still operate on explicit item IDs. Reservations, gifts, protected items and pixel fragments keep their existing restrictions. A temporary loan reserves its home storage space and prevents editing the affected stack until the object returns. The new accounting is derived on read with no changes to the saved schema.

The Buildings list uses the existing authenticated owner dashboard and house route. Guest invitation and access enforcement still runs through the visitor controls. Existing Android package IDs are unchanged. The release workflow checks version code 21 against the permanent signer and tests an in-place update from code 20.

## Reproduce the checks

- Use `python scripts/inventory-polish-smoke.py --binary PATH --output OUTPUT_DIR` with Chromium and Playwright installed. Pass `--baseline` when running against v0.4.10.
- Run `go vet ./...` and `go test -race -count=1 ./...`.
- Use `python scripts/legacy-fixture.py PREVIOUS 0.4.10` to download the checksum-pinned published binary. Run `python scripts/inventory-upgrade-smoke.py PREVIOUS CURRENT 0.4.10` to exercise a synthetic four-resident household with six buildings and 203 stored items.
- Use `scripts/inventory-smoke.py`, `scripts/dashboard-smoke.py`, `scripts/graphics-smoke.py` and `scripts/embedded-habitat-smoke.py` for the established dashboard and artwork checks.

## Local results

The race-enabled Go suite and static checks passed on Linux x64. Chromium passed the inventory, dashboard, graphics and embedded smoke tests, including English and German, touch and keyboard use, all nine species and all 64 colors of the 8 × 8 artwork fixture. The checksum-pinned published v0.4.10 binary upgraded the 203-possession fixture. The mixed-version migration loop and simulated transfer interruptions preserved ownership, and simulated systemd handoff verified both rollback and activation. Windows x64 and Linux ARM64 builds compiled locally. Native Windows and Android execution remain part of the hosted checks.

## Physical-device acceptance still open

- On the inhabited Windows host, inspect the real warehouse and shelf counts after an in-place upgrade. Open a vacant private house from **Buildings** while its owner is on another host, then verify tray and desktop interactions.
- On PT35 at 640 × 480, tap or use keyboard navigation to open a shelf and switch storage locations. Inspect nearby nameplates in native Sway. If starting from v0.4.9, follow the custom systemd upgrade note.
- On Android, install the matching variant over its existing v0.4.10 installation. Confirm original host identity, belongings, traveller state and touch handling.
