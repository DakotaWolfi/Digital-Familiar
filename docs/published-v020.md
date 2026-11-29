# Verification of the published v0.2.0 release

Digital Familiar v0.2.0 was published on 29 November 2026 from commit `2e94d84789d9f54d0067c496dd14e4923749fda4`. The four platform jobs and the packaging job passed before publication. [Release downloads](https://github.com/DakotaWolfi/Digital-Familiar/releases/tag/v0.2.0) · [Tagged source](https://github.com/DakotaWolfi/Digital-Familiar/tree/v0.2.0) · [Release workflow](https://github.com/DakotaWolfi/Digital-Familiar/actions/runs/46248959537)

## Public downloads

All four files were downloaded from the public release. Their SHA-256 values matched GitHub's asset digests. The three packages independently matched the downloaded `SHA256SUMS`.

| Published file | SHA-256 |
| --- | --- |
| `Digital-Familiar-0.2.0-Windows-x64.zip` | `f0259bbf7b265afac1706924480718ee43bd7a31843905035f67be21c337821d` |
| `Digital-Familiar-0.2.0-Linux.zip` | `69eea92d34ae3ea9b791e656503331683b50737e223dad3064732a53069826b4` |
| `Digital-Familiar-0.2.0-Android-arm64.apk` | `5126290061b75de7e78c52109f02b485c3fa0b758af0759c7ce4fe96857034db` |
| `SHA256SUMS` | `faa53e884328a996295d09171b5e9d09f50e14a69e265ccd64645b7524b755df` |

On the tag checkout, `python3 scripts/verify-release.py /path/to/downloads` verified the archive allowlists, ZIP integrity, MIT and third-party notice bytes, the x64 PE GUI and console subsystems, both Linux ELF architectures and execution permissions, and the APK's ARM64 native payload. The release Android build passed APK Signature Scheme v2 and v3 verification. The public certificate fingerprint was extracted independently from the downloaded signing block.

| Installation | Public signing certificate SHA-256 |
| --- | --- |
| Original v0.1.0 Android | `c017639fc5b08d09ac538098e958f1a237099127459c2278ec3c0c18ca6dba47` |
| Living v0.2.0 Android | `39a0187eace556e5dd54d20ba996ab7608f391f925db8e71f1f5f05d1917409a` |

The release ARM64 Android executable and both released Linux executables printed their embedded notices offline. The 12-step acceptance scenario also ran against the public binaries with native Linux x64 in the desktop role, Linux ARM64 under QEMU in both portable board roles, and Android ARM64 under QEMU with the Bionic loader in the phone role. Both familiars continued interacting and adding memories after the desktop stopped.

## Platform and upgrade evidence

- The native Windows job operated the Win32 application, posted a click to opaque sprite pixels, verified the resulting affection increase, exercised the transparent margin, and switched two companions to input passthrough. Windows PowerShell upgraded a live v0.1 host with three test residents and verified the complete resident records. [Windows job](https://github.com/DakotaWolfi/Digital-Familiar/actions/runs/46248959537/job/141302511637)
- The Android API 35 x86-64 emulator used its Wi-Fi gateway to pair with the Windows executable running under Wine. The same phone-born familiar made three round trips at consecutive ownership epochs. The empty phone remained selectable each time, two original residents stayed on Windows, and the phone retained its private marker after restart. There was no ADB peer-port forward. A differently signed, inhabited installation of the original Android source coexisted with Living and retained its own home, owner, epoch and memories. [Android job](https://github.com/DakotaWolfi/Digital-Familiar/actions/runs/46248959537/job/141302511568)
- The Linux x64 job verified signed DNS-SD traffic on two isolated network interfaces and exercised the dashboard at 640×480 and phone size. Native Linux ARM64 ran the race suite, the real v0.1 upgrade and both normal and interrupted journeys. Gitleaks found no credentials in the 17 implementation commits. The fixtures used temporary, synthetic households. [Linux x64 job](https://github.com/DakotaWolfi/Digital-Familiar/actions/runs/46248959537/job/141302511654) · [Native ARM64 job](https://github.com/DakotaWolfi/Digital-Familiar/actions/runs/46248959537/job/141302511408)

Physical confirmation remains open for the affected Windows 10/11 PC and Android handset, mixed-DPI monitors, Orange Pi Zero 3W and PT35. The owner's last field report placed all three personal residents on Windows. Verification used a separate household and did not access their devices. [Upgrade guide](upgrade.md) · [Test scenarios and remaining limitations](verification-v020.md) · [Network troubleshooting](troubleshooting.md)
