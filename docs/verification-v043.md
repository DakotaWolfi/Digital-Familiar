# Verification for v0.4.3

The focused runtime fixtures cover a three-familiar repair and expansion, component wear, its configured floor, disabled wear, restart, protected furniture, shelf contents and cancellation. Fixtures exercise actual saved simulation state in temporary households. The browser fixture covers the inspector, movement through mouse input and the action menu, hover and selection, occupancy, system theme detection, dark mode persistence and cross-tab changes.

The release runs the full Go race suite on Windows and Linux x64, the runtime on a native Linux ARM64 runner, and Android API 35 under emulation with the Windows runtime under Wine. It also tests upgrades from the published v0.4.2 runtime and packages both Linux architectures, Windows x64 and an Android ARM64 APK. [Workflow and results](https://github.com/DakotaWolfi/Digital-Familiar/actions/workflows/verify.yml)

## Scope and limits

Physical Windows, Android, Collar Pet and PT35 hardware was unavailable. The optional Linux X11 companion window continues using its existing system widgets. The theme applies throughout the local dashboard. Indoor rooms use a single bounded floor plan with sections and persistent local coordinates. Familiar walking poses describe their current activity and room, while exterior navigation remains under the desktop movement system. Cooperative games such as fetch continue in the exterior habitat. Android in-place replacement requires a matching signing certificate. Compare the fingerprints before installing to an inhabited phone.
