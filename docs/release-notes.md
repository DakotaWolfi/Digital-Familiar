# Digital Familiar v0.4.7.1 · Global Travel Hotfix

- Serve the Global Travel JavaScript in the application dashboard. This restores enrolment, the destination directory, visit controls and recall. The fix is included from commit `93ebbd1`.
- Support four-part maintenance versions in the application updater and the Windows upgrade helper. Existing v0.4.7 installations require one manual installation because that updater only recognises three-part versions.
- Update both Android package versions. An optional side-by-side Android APK lets you keep an existing differently signed installation while restoring an exported encrypted host identity to the hotfix.

Use the existing private data directory on Windows and Linux. Keep the original Android app stopped after activating a side-by-side copy of the same host. See the [v0.4.7.1 upgrade steps](https://github.com/DakotaWolfi/Digital-Familiar/blob/main/docs/upgrade.md#v0471) and [verification report](https://github.com/DakotaWolfi/Digital-Familiar/blob/main/docs/verification-v0471.md).

MIT licence. Windows x64, Linux x64/ARM64 and Android ARM64 downloads are listed alongside their SHA-256 manifest. The Travel Hub deployment branch is independent of this application release.
