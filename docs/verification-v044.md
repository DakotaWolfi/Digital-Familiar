# Verification for v0.4.4

The release tests Linux and Windows x64, Linux ARM64, Android API 35 interoperability and the published v0.4.3 upgrade path. A private headless Sway session checks native Wayland at 640 × 480. The unattended fixture advances the ordinary resident scheduler for two simulated hours with no inference provider. These tests use synthetic households. [Release workflow](https://github.com/DakotaWolfi/Digital-Familiar/actions/workflows/verify.yml)

Physical testing on the PT35, Collar Pet, Android and Windows devices remains open. The native backend supports Sway and other compositors that implement wlr layer-shell. The separate X11 backend retains its Tk and X Shape requirements. Wayland selects the compositor's logical output at 0,0 by default, or the configured output. The overlay accepts pointer input on visible companion pixels and its action menu.

The APK remains ARM64. Same-package Android updates depend on compatible signing certificates. Review the public release certificate and [upgrade instructions](android-signing.md) before replacing an existing Android installation.

## Results for the public release

Tag `v0.4.4` points to `78805098b3872532342b2acdb17c089cb55063f1`. The [release workflow](https://github.com/DakotaWolfi/Digital-Familiar/actions/runs/46308390173) passed the Windows native overlay and installer checks, Linux x64 and ARM64 regressions, the v0.4.3 upgrade fixture, the 640 × 480 Sway test, the Android emulator's three Windows round trips, and publication. Local `go vet` and the Go race suite passed. The uninterrupted two-hour simulation fixture also passed twelve consecutive race-enabled runs.

The unattended hosted test observed 29 activity states and completed cooperative fetch, visits, gifts, pixel gathering, material-based repairs, workshop crafting and household organisation. A separate three-minute observation of the running x64 host with three synthetic residents and inference disabled recorded ten distinct activities. These included carrying, greeting, exploring, inspecting, resting and gathering pixels.

| Process and conditions | CPU, percentage of one logical core | Resident memory |
| --- | --- | --- |
| Headless x64 runtime, 180 seconds, three residents | 0.12% average | 18.8–26.0 MiB RSS |
| Hosted headless Sway x64 overlay, 640 × 480, 8 fps, one familiar and a house | Under 0.4% in two short samples | 21.0–21.1 MiB RSS |

The Sway numbers measure the companion process only. The hosted fixture exercised a real compositor and virtual pointer on a private display. Clicks in the blank region did not interact with the familiar, petting changed its state, and a drag persisted its location. The full opacity-mask unit test also covers overlapping objects and monitor restrictions.

All three [public packages](https://github.com/DakotaWolfi/Digital-Familiar/releases/tag/v0.4.4) matched `SHA256SUMS` and their GitHub asset digests. Archive contents, architectures and embedded notices were checked. Both shipped ARM64 runtimes printed v0.4.4 under QEMU. The live Linux updater kept its host identity and all three synthetic resident records during activation from the public v0.4.3 release. The source scan identified no credentials.

## Android signing

| Public APK | Certificate SHA-256 |
| --- | --- |
| v0.4.3 | `ac5b89a79aed869f699c7881a7a56a3dc051029c78a777ddf5e96c1b08cea700` |
| v0.4.4 | `06f7f8bedca0804fd8b5b74421b903e55b6e991690002c2d1ee885f0de34b0bb` |

No permanent release key was available to the workflow. The different fallback certificate prevents a direct Android update from the public v0.4.3 APK. Migrate current residents to a trusted paired host and settle pending transfers before replacing the empty phone app. Pair the new phone installation before returning residents. [Safe replacement and permanent key setup](android-signing.md)
