# Digital Familiar v0.4.9 · A Little More Alive

## Appearance and quality

**Display and language** sets the local host's graphics quality and reduced motion preference. Existing state directories with no saved graphics choice retain Classic. A new state directory starts in Illustrated Eco. Familiar appearance still belongs to the familiar. A host's quality setting applies to its residents and visitors equally.

| Mode | Companion artwork | Animation |
| --- | --- | --- |
| Classic | Existing 32 × 32 pixel art for wolf, fox, cat and small dragon. Five new species have their own 32 × 32 Classic sprites. | Existing animation cadence and host power settings. |
| Illustrated Eco | Antialiased 64 × 64 frames with the same anatomy, colours and collars. | Four frames per movement cycle, with an eight-FPS presentation cap where supported. |
| Illustrated Full | Antialiased 128 × 128 frames with additional details and a higher-resolution embedded canvas on high-DPI displays. | Ten frames per movement cycle, up to 24 FPS and subject to the host's limits. |

The browser honors the operating system's reduced-motion preference. The saved setting freezes Illustrated animation frames while preserving the underlying simulation and travel. The e-paper and status renderers keep their limited refresh rates.

The shared Go renderer supplies browser images and Windows/Linux artwork. Each design starts with its own proportions, default colours and anatomy. The palette editor retains all seven colour regions. The secondary region controls details such as snow leopard rosettes, cheetah spots and cat stripes. The existing collar styles, finishes and tags remain available. Browse species in **New familiar** and open the **Appearance editor** to preview colours and collars while editing.

Figures, textures, and vector paths for this release are original Digital Familiar artwork and are distributed under the project MIT license. The `golang.org/x/image/vector` rasterizer is covered by the existing Go Authors notice.

## Chromium screenshots

All screenshots use the application renderer. The two habitats use the same local state and a 640 × 480 viewport.

| Classic | Illustrated Full |
| --- | --- |
| ![Classic habitat at 640 by 480](artwork/classic.webp) | ![Illustrated Full habitat at 640 by 480](artwork/full.webp) |

![Classic and Illustrated Full for all nine species at 80 pixels](artwork/species.webp)

[Open the enlarged 160 × 160 comparison for all nine species](artwork/species-enlarged.webp). The 80-pixel cells match the Windows companion window at 100% display scaling. Both sheets are Chromium captures of the shared renderer.

The habitat fixture shows a private house, community workshop, community warehouse, a shelter under construction, loose resources, and an original 8 × 8 fragment. Building labels use measured width where available. In the embedded habitat the complete building name is also available on hover or in the building selector. The Windows inspector displays the complete name.

## Measured rendering cost

`go test ./internal/front -run '^$' -bench BenchmarkGraphicsHabitat -benchmem -count=2`

Linux x64, Go 1.27.4, AMD EPYC 9V74. Each sample represents six sprites, equivalent to four residents plus two visitors. It measures warm artwork selection and writes to a CPU buffer. It excludes browser image decoding, GPU composition, simulation, and network operations. The Classic measurement samples its 32 × 32 source. Eco and Full sample into an 80 × 80 output. Visitors and residents share the same rendering code.

| Mode | Idle per batch | Walking per batch | Warm allocations per batch |
| --- | ---: | ---: | ---: |
| Classic | 429–434 µs | 370–393 µs | approximately 48 KiB |
| Illustrated Eco | 190–205 µs | 169–182 µs | 0 B |
| Illustrated Full | 197–211 µs | 169–183 µs | 0 B |

These workstation baseline measurements were taken before the final artwork pass. The final pass retained the same warm Illustrated frame path and zero allocations in the sprite benchmark. Power draw, sustained compositor frame rate, and device temperature on PT35, Collar Pet and Android require physical measurements.

## Compatibility and validation

- Go regressions exercise original identities and state, all nine species through a paired-host migration and return, permanent home preservation, Classic artwork, alpha masks and facing, palette and accessory overrides, authoritative activities, and staged construction.
- The Chromium graphics and dashboard fixtures cover English and German language switching, familiar names and speech, all nine live creation previews, reduced motion, colour editing, and 640 × 480 and phone layouts. The graphics fixture can regenerate the comparison images with `--output`.
- The Travel Hub still accepts its existing v1 schema. It receives a legacy species fallback with a compact display tag carried in the existing public appearance field. Current hosts restore the species and collar at the visitor destination. Older hosts display the legacy silhouette. TLS verification, checkpoint encryption, authenticated custody and ownership decisions follow the existing protocol.
- The owner verified Illustrated Full, roaming companions, buildings and objects on physical Windows before the final artwork pass. The polished branch was checked with Windows x64 and Linux ARM64 cross-builds. The final artwork and wider native plates still await another physical Windows check. [Owner feedback](https://github.com/DakotaWolfi/Digital-Familiar/pull/11#issuecomment-7342100529)
- The original Ubuntu touch and owner-controls job failed in the architects fixture. It expected a 32 × 32 Classic image even though a fresh host correctly loaded a 64 × 64 Illustrated Eco image. The updated test checks 32, 64 and 128-pixel source sizes for Classic, Eco and Full, along with the same 64-pixel CSS size, palette, collar and expected image sampling at all three viewport sizes. The habitat regression samples all 64 source colours of an imported fragment at 640 × 480 in each mode. [Original Ubuntu job](https://github.com/DakotaWolfi/Digital-Familiar/actions/runs/46856422945/job/143374060653)
- The combined release keeps Keeping in Touch from PR #8 and all the artwork and localization from PR #11. The integration tests verify a same-tab runtime restart, temporary HTTPS failure and recovery, and a collared snow leopard that visits and returns. The dashboard checks that Recall pending clears after one successful return sync even while an input retains focus. The custody fixture interrupts both the commit reply and the acknowledgement reply.
- The JavaScript and native localization audit covers the main screens and new controls. Existing operating-system diagnostics and any messages without a German translation use English fallback. User-entered content and familiar speech remain independent of interface language.

## Combined release results

- The [integration run](https://github.com/DakotaWolfi/Digital-Familiar/actions/runs/46863834620) passed Windows x64, Linux x64 and ARM64, Android API 35 emulator and the disposable PHP/MySQL Travel Hub before `main` advanced. The contributor commits were retained in the merge history.
- The [release run](https://github.com/DakotaWolfi/Digital-Familiar/actions/runs/46865215559) repeated those checks. Hosted Chromium verified the Linux embedded interface, Classic/Eco/Full sizes, English/German controls, and all 64 colours of an 8 × 8 fragment. Native Sway ran at 640 × 480. The Travel Hub test covered same-tab recovery, a collared snow leopard visit and return, an immediate recall status update, and recovery after a dropped return acknowledgement. The Android emulator accepted the v0.4.8.2 to v0.4.9 update in place and passed two-way Windows and Android visits, play and recall.
- All four public packages matched `SHA256SUMS`. Their architectures, packaged artwork, licenses and archive contents matched the release checkout. The public Linux x64 and ARM64 binaries reported v0.4.9, with the ARM64 binary executed locally under QEMU. Upgrade and rollback from the public v0.4.8.2 Linux binary preserved the host UUID, three familiar UUIDs and ownership epochs, house, inventory and configuration. Both APKs matched the permanent Android certificate `edb5e01166a7d3245537b35094fab08a3eb9e76a1f072294f771d2a89e41d6f4`. [Public packages](https://github.com/DakotaWolfi/Digital-Familiar/releases/tag/v0.4.9)

## Physical-device acceptance checklist

- On the Windows HP host, open the Travel Hub and restart the runtime while leaving the dashboard tab open. Check reconnect, briefly interrupt internet service, then check the historical heartbeat, the retry time, and recovery. Complete a recall and watch the status change to **Returned**.
- On physical Windows, compare all three graphics modes on the desktop and in the pen. Check refined silhouettes, collars, hit testing, nameplates, and independent DPI scaling and placement when moving between monitors.
- On Android, upgrade the installed package in place. Open the in-app habitat, switch graphics modes and language, and check touch interaction, pickup, a visit and return, and a screen rotation or activity recreation.
- On PT35 and Collar Pet, check the launcher and headless or low-refresh habitats, inspect a fragment’s 64 colours where the display supports colour, and measure sustained frame rate, CPU, power draw and temperature with multiple companions while the usual apps are running.
