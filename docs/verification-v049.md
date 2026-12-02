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

![Side-by-side Classic and Illustrated portraits for all nine species](artwork/species.webp)

## Measured rendering cost

`go test ./internal/front -run '^$' -bench BenchmarkGraphicsHabitat -benchmem -count=2`

Linux x64, Go 1.27.4, AMD EPYC 9V74. Each sample represents six sprites, equivalent to four residents plus two visitors. It measures warm artwork selection and writes to a CPU buffer. It excludes browser image decoding, GPU composition, simulation, and network operations. The Classic measurement samples its 32 × 32 source. Eco and Full sample into an 80 × 80 output. Visitors and residents share the same rendering code.

| Mode | Idle per batch | Walking per batch | Warm allocations per batch |
| --- | ---: | ---: | ---: |
| Classic | 429–434 µs | 370–393 µs | approximately 48 KiB |
| Illustrated Eco | 190–205 µs | 169–182 µs | 0 B |
| Illustrated Full | 197–211 µs | 169–183 µs | 0 B |

These are workstation measurements. Power draw, sustained compositor frame rate, and device temperature on PT35, Collar Pet and Android require physical measurements.

## Compatibility and validation

- Go regressions exercise original identities and state, all nine species through a paired-host migration and return, permanent home preservation, Classic artwork, alpha masks and facing, palette and accessory overrides, authoritative activities, and staged construction.
- The Chromium graphics and dashboard fixtures cover English and German language switching, familiar names and speech, all nine live creation previews, reduced motion, colour editing, and 640 × 480 and phone layouts. The graphics fixture can regenerate the comparison images with `--output`.
- The Travel Hub still accepts its existing v1 schema. It receives a legacy species fallback with a compact display tag carried in the existing public appearance field. Current hosts restore the species and collar at the visitor destination. Older hosts display the legacy silhouette. TLS verification, checkpoint encryption, authenticated custody and ownership decisions follow the existing protocol.
- Windows x64 and Linux ARM64 cross-builds and the Linux upgrade smoke exercise build portability and upgrade compatibility separately. Physical Windows monitor transitions, Raspberry Pi and Orange Pi performance, and Android ARM64 display and touch remain owner acceptance checks.
- PR #8 was open when work started. This branch is based on stable `main` and does not include that unmerged change. Recheck the overlap in version metadata and the Travel Hub Go code after the two changes are combined.
- The JavaScript and native localization audit covers the main screens and new controls. Existing operating-system diagnostics and any messages without a German translation use English fallback. User-entered content and familiar speech remain independent of interface language.
