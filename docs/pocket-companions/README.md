# Digital Familiar v0.4.11 — Pocket Companions

Based on published [v0.4.10.1](https://github.com/DakotaWolfi/Digital-Familiar/releases/tag/v0.4.10.1), commit `dd5f1955a63cc2370de81129e14686ddb04c8c6f). The specification is [issue #15](https://github.com/DakotaWolfi/Digital-Familiar/issues/15).

## Storage and placement

Each stored item uses a building slot. A shelf or chest records each contained item against its own capacity as well. The same item still occupies just one building slot. Installed furniture has its own footprint, and the existing bounded bonuses still apply. The inventory can group compatible gifts and ordinary materials. Inspect each member for its UUID, owner, provenance, sharing and gift protection. A visual group grants no permissions and has no capacity effect.

Opening an overfull save leaves the contents and active carry jobs in place. Retrieve or reorganize existing possessions to make room. The host rejects net additions while no slot is available. Legacy placement still displays the object on the room plan. An item without a pin is eligible for autonomous sorting when its existing protections and ownership allow it. **Pin in place** keeps the display position. **Unpin** permits autonomous sorting again. Locking, favouriting and gift protections remain independent.

## Android roaming

Open **Pocket companions** in the Android app. Open Android’s overlay settings, allow display over other apps, then return and choose **Start roaming**. Use the same control or the foreground notification to hide, show or stop companions. Tap a companion to pet it. Drag a local resident to reposition it. A visitor retains the existing travel permissions and can be petted, with movement managed by the host. The service uses the existing Android residence, pose sheets, customization, collars and authenticated interaction commands. It displays up to four outdoor companions and reserves one place for a visitor when the display is otherwise full.

Roaming is supported on Android 8 (API 26) and above. It uses separate small windows and follows the safe display area. Android controls when overlays may appear above sensitive apps. Screen-off and lock suspend display and animation. Battery Saver lowers refresh cadence, and process death and app updates end the roaming session. Companion size persists. Start a new session explicitly after an interruption. If a device or managed profile disallows overlays, the in-app habitat remains available. Android or the OEM may hide overlays on additional surfaces, limit notifications or stop background services. The current overlay uses the primary display.

## Verification

| Check | Result |
| --- | --- |
| Go race suite | Passed on retry, including Travel Hub tests, populated storage migration, reserved carry/return slots, mixed-owner gifts and pinning. An earlier run hit the existing simulated lighting-expedition flake. |
| Chromium | Inventory, mixed-provenance gift inspection, pin/unpin, shelf counters, German navigation, owner-away access and all nine species and graphics modes passed. |
| Desktop builds | Windows x64 and ARM64 plus Linux x64 and ARM64 built. |
| Android build | API 35 test APK packaged ARM64 and x86_64, passed signature verification with a disposable signer, and retained the Living app ID. Version code is 22. The build remains on the existing permanent signing path. |
| Android lifecycle | The local JVM policy test passed. The repository emulator workflow exercises system consent, native touch, movement, hide/show, rotation, screen-off, revocation and custody. The local software emulator attempt did not provide a usable Android device. The workflow uploads Android screenshots when the smoke test reaches capture. |
| Update handoff | Linux checksum failure recovery and upgrade passed using a custom user-service fixture. A Windows-user-agent dashboard check sent one install request on the first confirmed click. The intermittent physical Windows symptom remains unconfirmed. |

Issue #15 records the successful physical PT35 upgrade using `digital-familiar.service`. Physical verification of this branch on Android and Collar Pet remains outstanding.

## Desktop screenshots

| Published v0.4.10.1 | v0.4.11 |
| --- | --- |
| [Inventory and counters](inventory-before.png) | [Inventory and counters](inventory-after.png) |
| [Wolf and cat pose comparison](companions-before.png) | [Wolf and cat pose comparison](companions-after.png) |

[Inspect a storage shelf in v0.4.11](shelf-after.png).
