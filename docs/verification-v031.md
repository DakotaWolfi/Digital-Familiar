# v0.3.1 verification

The [release workflow](https://github.com/DakotaWolfi/Digital-Familiar/actions/workflows/verify.yml) gates the Windows, Linux and Android packages on all platform jobs. The distribution verifier checks each package against SHA256SUMS and validates the Windows and Linux executable types, Android ABI, license files and archive layout.

The Windows fixture exercises direct object dragging with default preferences, transparent sprite geometry, click-through, pen bounds, familiar pickup and drop, and the difference between dragging and petting. Portable regression tests cover the drag threshold, anchored scaling, negative monitor coordinates, pen limits, landing, relocated objects, intact reservations and preserved carried inventory. An upgraded v0.3.0 host retains its familiar identities and world data.

The desktop drag gestures are a Windows overlay feature. Linux and Android retain their workspace map and familiar controls. Windows CI provides a native runner. Physical multi-monitor and mixed-DPI desktops still need field verification. Some noninteractive or remote Windows sessions limit mouse capture. An interrupted capture is cancelled cleanly, and the familiar resumes once the pickup hold ends.
