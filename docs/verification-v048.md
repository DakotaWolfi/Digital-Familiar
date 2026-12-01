# v0.4.8 verification

## Coverage

- Local runtime tests exercise lease gating, atomic hosting settings, protected objects, resident invitation and revocation, and the existing migration and upgrade suite.
- The disposable PHP/MySQL and HTTPS fixture exercises two households, durable visitor item receipts and replay, admission, revoked permissions, lost responses, HTTP 429 backoff, abrupt process loss, offline-home custody and exclusive return. The Chromium fixture uses the actual dashboard and interactive habitat.
- Hosted checks cover Windows x64, Linux x64 and ARM64, and Android API 35 on an x86-64 emulator. Android release APKs are ARM64 and require the public certificate fingerprint pinned from v0.4.7.2.

## Recorded results

- Local Go vet and race tests passed. A Linux upgrade and rollback using the published v0.4.7.2 binary preserved the host UUID, three familiar IDs and ownership epochs, a house, inventory, and configuration.
- The staged portal passed PHP 8.4 and MySQL 8.4 integration. Unmigrated-schema registration, hosting, destination discovery and leased travel passed. The migrated-schema tests passed durable item receipt replay, revocation, and custody fencing against an older recovery host. Chromium passed enrollment, visitor habitat interactions, recall, and durable return.
- The [release workflow](https://github.com/DakotaWolfi/Digital-Familiar/actions/runs/46636375254) passed Windows x64, Linux x64 and Linux ARM64 regressions and Android API 35 x86-64 emulator checks. The [Android job](https://github.com/DakotaWolfi/Digital-Familiar/actions/runs/46636375254/job/142603825788) passed two-way cross-household visits with a Windows executable running under Wine, petting, pickup and placement, recall, exclusive return, and a v0.4.7.2 to v0.4.8 in-place update using the permanent signer.
- The [release packaging job](https://github.com/DakotaWolfi/Digital-Familiar/actions/runs/46636375254/job/142608108724) verified SHA-256 checksums, target architectures, license and document bytes, and package contents for all four release assets. Both Android ARM64 variants verified against the v0.4.7.2 certificate `edb5e01166a7d3245537b35094fab08a3eb9e76a1f072294f771d2a89e41d6f4`. [Public release](https://github.com/DakotaWolfi/Digital-Familiar/releases/tag/v0.4.8)
- The production portal returned `travel_ready: true` and `visitor_experiences: false` after deployment. Ordinary travel was healthy at the public health endpoint. Persistent visit items require the additive portal migration and a heartbeat from the upgraded designated home. [Portal deployment and migration](https://github.com/DakotaWolfi/Digital-Familiar/blob/travel-portal/docs/plesk.md#visitor-experiences-v048)

## Physical acceptance

1. On the HP or other Windows host and the Android phone, use two consenting households and enroll each designated home. Confirm the directory, saved acceptance, effective admission and capacity on both sides.
2. Start a trip each way. Check roaming and sprite petting on Windows and use the interactive habitat on Android. Carry and place the visitor, play with a resident, test a resident invitation and revoke it while the guest is inside. A private house, reserved object, and owned item without a confirmed gift must remain protected.
3. Transfer an eligible unowned object and exchange an accepted gift. After return, confirm the same object ID has exactly one owner and that the original familiar’s UUID, home, memories and possessions survived. Confirm the other resident’s private records stayed local.
4. Check recall with the designated home offline, then restore it. Repeat after stopping the destination, allowing the lease to expire. Confirm only one authoritative resident after recovery.

## Limits

Physical Windows and Android cross-household acceptance, PT35 and Collar Pet hardware verification require the target devices. Desktop companion behavior follows each renderer’s existing capabilities. Android visitors use the in-app habitat. Android system overlays are planned for a later release. The receipt-backed visitor features require the portal’s additive migration. Existing travel works with the previous portal protocol. The travel hub keeps the owner-encrypted familiar snapshot and applies validated public visit events; it does not expose a foreign visitor’s private memories or original travel inventory. Only supported items acquired during the visit can be offered back to the receiving household.

The Linux X11 fallback uses its existing basic sprite click and browser-inspection controls. Shared play is local movement and interaction using existing toy positions, and visitors cannot take over a resident construction project. The Android emulator fixture launches the native binary from the installed APK and uses a separate test-trust sandbox; Chromium independently exercises the shared in-app controls.
