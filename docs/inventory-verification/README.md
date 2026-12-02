# Digital Familiar v0.4.10 inventory verification

Development started from the published `v0.4.9` tag at `941aed2d310b0140d2dd4b39965771fcf4f1426a`. The report and its Windows and Android device observations are in [issue #10](https://github.com/DakotaWolfi/Digital-Familiar/issues/10).

On the physical Windows household still running v0.4.9, raising the old stored-item limit from 120 to 240 restored collection. The household then reported 6 of 25 loose slots in use and 203 of 240 stored or installed objects across six structures.

## Storage and household behavior

Households count material stacks and loose possessions in building storage slots. Installed furniture spends separate room and building space. Shelves and chests add storage while occupying that space, and their storage contribution depends on condition and upgrade level. If storage drops below current use, the host keeps the items and allows their retrieval. The old host-wide stored setting now applies only to objects stored outside a building.

A stack holds up to twelve compatible materials while retaining every item UUID. Different owners, shared status, quality, provenance classes, containers and reservations keep items apart. Gifts, furnishings, toys and pixel fragments remain individually selectable. Matching decoration cards group for browsing, and individual records still list their condition and quality. Project recipes continue to count and consume the actual material units delivered. Ambient discoveries replenish small household reserves. Active projects have one separately bounded supply slot when the desktop is full.

The gallery displays unscaled source pixels through integer nearest-neighbor rendering. An artwork keeps two to four original fragment references and preserves their source imagery and owners. Disassembly releases the references. Private mosaics also appear in the interior, and communal buildings display mosaics there while they are exhibited. Previously completed exterior mosaics keep their saved appearance.

## Automated checks

`go test -race -count=1 ./...` passed. The dashboard, graphics, embedded-habitat and inventory Chromium smoke scripts passed.

| Scenario | Coverage |
| --- | --- |
| Populated Windows household | Reopened a durable fixture with four residents, six buildings, 120 stored/installed items and 25 loose items. Migrated the legacy shelf capacity, carried an object into a building with room and completed a roof repair. |
| Inventory and artwork | Verified twelve-unit stacks, exact split/merge quantities, distinct gift and ownership records, furniture footprint and overflow, original 8×8 RGB data, manual disassembly and autonomous carrying. |
| Touch and language | Exercised 640 × 480 and 390 × 810 touch viewports in Chromium. Verified building access, filters, list and grid, room editing controls, all 64 stored pixels in thumbnails and previews, dark theme and German controls. |
| Update handoff | Exercised ordinary Linux activation and checksum failure with a three-resident state and a custom systemd user unit fixture. The fixture ran the real handoff and two real runtimes with a stand-in for the service manager. |
| Supported desktop builds | Built Linux x64 and ARM64 plus the Windows x64 GUI. |

- [Inventory grid at a 640 × 480 viewport](inventory-640.png)
- [Artwork gallery at a 390 × 810 viewport](gallery-phone.png)

## Physical verification still needed

The Windows and Android counts came from the owner's v0.4.9 physical-device observations. This branch was verified in Linux and browser fixtures. In-place upgrade and touch checks on physical Windows, Android, PT35 and Collar Pet remain outstanding. In particular, the v0.4.9 updater assumed the unit name `familiar.service`. That assumption is now removed, but the original PT35 symptom remains unconfirmed on hardware. An installation already running v0.4.9 under a differently named unit can still use the existing management procedure for its first upgrade, since its old executable starts that handoff. Keep the existing unit configuration and use only a verified package when doing so.

Community building and gallery access are governed by the existing household rules. Completed v0.4.9 exterior mosaics store an image composite, so that legacy display stays intact without reconstructing item ownership from a composite. New gallery mosaics are reversible.

## Integration checks

The five hosted jobs at [Kira’s verified contributor commit](https://github.com/DakotaWolfi/Digital-Familiar/actions/runs/46921124093) passed Windows, Linux x64 and ARM64, the Android emulator and the disposable Travel Hub integration. Those results are separate from CI for the final release commit.

The integration adds a published v0.4.9 binary upgrade fixture with four synthetic residents, six buildings and 203 stored possessions. It compares all persisted item IDs, owners and fragment bytes, the legacy shelf’s improvement, host and resident records, and post-upgrade storage after restart. A separate regression exercises a familiar physically carrying material to a compatible shelf and rejects stack editing while a unit is on loan.

The unattended lighting expedition passed 40 consecutive local race-enabled runs. The isolated earlier failure did not recur. The regression continues to require one active authority, a round trip, and consumption of the actual portable LED at the original home.

After the release workflow publishes, verify all four downloads against `SHA256SUMS` and both APKs against the permanent certificate SHA-256 `edb5e01166a7d3245537b35094fab08a3eb9e76a1f072294f771d2a89e41d6f4`. The release workflow checks architectures, package contents, license bytes and the signer before publishing. [Release downloads](https://github.com/DakotaWolfi/Digital-Familiar/releases/tag/v0.4.10)
