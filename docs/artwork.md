# Collecting colours and making artwork

In **Settings → Autonomous pixel collection**, choose **Live screen (8×8)**, select **Allow local screen sampling near familiars**, and save. On Android, also grant **Allow screen capture in Android** and enable Pocket companion roaming. Switch to another app for the familiar to collect colours. Android’s capture notification and the operating system’s capture indicator can stop the session. Grant a new session after the old one stops. You can switch to procedural textures at any time.

Windows samples within the familiar’s allowed monitor at the current physical screen resolution. Capture looks around visible roaming companions and avoids the familiar, its overlays, and dashboard windows. Confined pen mode and a hidden companion fall back to procedural discovery. Linux and other hosts without a capture implementation still support procedural textures and owner-selected images. Android uses the default display and falls back to procedural textures when the projection service or permission is unavailable.

The runtime only receives candidate 8×8 RGB patches and retains the chosen fragment. Android’s system capture frame is closed after sampling. Screen fragments stay out of portable inventory until you enable **Allow this fragment in portable inventory** in the fragment inspector. A local gift stays within the household by default. Once approved and packed, the fragment can accompany the familiar during migration or travel. Direct Global Travel visitor gifts use the existing type-only souvenir protocol and do not support image gifts. No screenshot or screen RGB raster is sent to the model.

## Paintings and mosaics

Familiars can reconsider personal artwork after at least six hours, guided by their taste, available pigments, storage pressure, and memories. After a decision changes an artwork or fragment, that familiar waits at least six hours before changing another. A mosaic is disassembled into its original pieces. Pigment recycling permanently consumes an eligible fragment or painting. Gifts, pinned items, favourites, reservations, and other protected possessions are kept. Familiar-led reconsideration leaves work with other participating artists intact.

A familiar can paint at home or in an enabled community gallery. A painting uses one cloth and can be 16×16, 32×32, 48×32, or 64×48. The gallery shows progress and can cancel the project to return its material reservations. Painting proceeds during available simulation turns and resumes from its saved passes. The pigment ledger uses exact eighths of each old RGB channel unit. Recycling returns the recorded investment. Paintings from v0.4.13 recover their onefold investment under the original accounting.

For model-assisted art, configure LM Studio or a compatible inference provider in **Settings**, enable background inference, and keep it enabled for that familiar. A non-loopback configured provider receives private memories only if private context sharing is enabled. The model supplies a bounded drawing plan, title, and description in the familiar’s language. Digital Familiar validates and paints the plan locally. If the provider is unavailable or its output is unusable, the familiar uses a local drawing plan.

## Application controls

Use **Settings → Application controls** for an ordinary restart or local stop. These controls keep residents, possessions, and projects in place. Outstanding transfers can block shutdown until they settle. The Windows desktop frontend also has a separate restart. On Android and on supervised Linux installations, use the application or service supervisor for process lifecycle.

If a permanent persistence error seals the runtime, check the failing storage stage displayed under Application controls. Use **Restart from disk after a persistence failure** after fixing storage. The runtime will open the last atomically saved state.
