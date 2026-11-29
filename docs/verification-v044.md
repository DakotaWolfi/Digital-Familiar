# Verification for v0.4.4

The release tests Linux and Windows x64, Linux ARM64, Android API 35 interoperability and the published v0.4.3 upgrade path. A private headless Sway session checks native Wayland at 640 × 480. The unattended fixture advances the ordinary resident scheduler for two simulated hours with no inference provider. These tests use synthetic households. [Release workflow](https://github.com/DakotaWolfi/Digital-Familiar/actions/workflows/verify.yml)

Physical testing on the PT35, Collar Pet, Android and Windows devices remains open. The native backend supports Sway and other compositors that implement wlr layer-shell. The separate X11 backend retains its Tk and X Shape requirements. Wayland selects the compositor's logical output at 0,0 by default, or the configured output. The overlay accepts pointer input on visible companion pixels and its action menu.

The APK remains ARM64. Same-package Android updates depend on compatible signing certificates. Review the public release certificate and [upgrade instructions](android-signing.md) before replacing an existing Android installation.
