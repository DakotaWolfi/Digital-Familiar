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

## Limits of the release

- PT35, Collar Pet and personal Windows/Android devices require a physical confirmation pass. The automated portable host models power and supplies for test purposes.
- Autonomous travel is for resource expeditions associated with lighting. Social and exploratory visits across hosts remain manual. There is one outstanding expedition per origin, and at least one resident stays behind. Pausing from the dashboard reaches online hosts only. Resource and admission policies are enforced by each host.
- Warehouse and workshop are the initial autonomous communal projects. A playground, café and gallery can be built manually and use the existing shared world interactions. Specialty lending contracts, negotiated exchanges and roles for public buildings are outside this release.
- Existing installed improvements gain part-level condition, quality, UUID-based maintenance and contributor records. The default action restores condition. Item-specific upgrade trees are limited to the existing house features and levels.
- Public Android packages can only upgrade an installed application in place if Android accepts the signing certificate. The published fingerprint is included in the GitHub release notes. [Safe Android upgrade](android-signing.md)
