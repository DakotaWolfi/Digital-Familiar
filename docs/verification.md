# Verification record

Verification ran on 29 November 2026. Initial local acceptance used Go 1.25.5. The release used Go 1.27.4, Android SDK 35, build-tools 35.0.0 and JDK 21.

## Published release

All four release workflow jobs passed for commit `fc7e8ba86f9bd4269fdcf0dfd65d0b26a5994aac`. The native Windows Server 2025 x64 runner and Ubuntu 26.04 runner passed vet, the race-enabled runtime tests and both 12-step demonstrations. The Windows runner also opened the Win32 application and invoked Return Home through its native control. [Release workflow and job logs](https://github.com/DakotaWolfi/Digital-Familiar/actions/runs/46208024306)

An API 35 x86-64 Android emulator installed and launched the debuggable app. Its foreground service paired with Linux and a Windows PE running under Wine, requested Return Home, received a resident from Windows and answered locally after the Windows process stopped. The public APK is ARM64 with debugging disabled. [Android interoperability job](https://github.com/DakotaWolfi/Digital-Familiar/actions/runs/46208024306/job/141175095554)

All four assets were downloaded from the public release and matched GitHub's SHA-256 digests. The three packages also matched the published checksum manifest. Inspection verified the archive contents, MIT license, third-party notices, Windows GUI and console subsystems, executable permissions and architecture on Linux, and v2/v3 APK signatures. The downloaded Linux binary printed its embedded notices offline. Gitleaks found no credentials in the published Git history, and the file inventory contained no personal configuration or runtime data. [Release packages and SHA256SUMS](https://github.com/DakotaWolfi/Digital-Familiar/releases/tag/v0.1.0)

The same 12-step acceptance fixture also ran against executables extracted from the public release. Two Linux ARM64 processes simulated Collar Pet and PT35, the Windows x64 console ran under Wine 10, and the Android ARM64 process came directly from the APK. After the desktop process stopped, both remaining residents answered locally and recorded a new memory. The separate native-window test also passed against the downloaded Windows GUI.

A separate test used the downloaded Linux binary for both the resident host and an explicitly trusted inference provider. On an AMD EPYC x86-64 CPU with two inference threads, llama.cpp b7603 reported 4,690 tokens/s for the benchmark and 3,955 tokens/s for a remote generation using the 1,185,376-byte stories260K fixture. The host selected tier 2. Stopping the provider returned dialogue to local behaviour, where the familiar recalled its original private memory. The timings apply to this tiny test model. [Provider build](https://github.com/ggml-org/llama.cpp/releases/tag/b7603) · [Pinned model fixture](https://huggingface.co/ggml-org/models/blob/499bc8821c6b12b4e53c5bffcb21ec206f212d81/tinyllamas/stories260K.gguf)

## Observed results

| Check | Environment and result |
| --- | --- |
| Race detector and vet | Linux amd64 runtime suite passed with `go test -race -count=1 ./...`. `go vet ./...` passed for Linux amd64 and Windows amd64. |
| Contention | Ten repetitions of simultaneous transfers, two attempts to move the same identity, and two residents racing for one slot passed under the race detector. |
| Persistence and abrupt termination | An actual child process exited after destination preparation, after the source release decision and after destination commit. Reopening the original directory and replaying the journal produced one active copy at the expected host in all three cases. An exclusive-store test rejected a second writer. |
| Windows file and process APIs | The x64 Windows test executable ran under Wine 10 in a QEMU Linux VM. Its persistence, exclusive locking, concurrent handover, capacity and abrupt process-termination checks passed. |
| Native Windows UI | The standalone PE opened its Win32 window. An interactive test selected a remote resident, activated **Return Home** on an empty host, observed the companion window, verified its layered / click-through / topmost / nonactivating styles, then closed the window to the tray while the resident remained active. |
| Mixed Windows, Linux and Android protocol | Four independent processes used real TCP and mutually authenticated TLS. The desktop was a Windows amd64 PE under Wine 10. Android was the Android ARM64 executable under QEMU user mode with AOSP's Bionic linker. Two Linux hosts played the collar and PT35. All 12 steps passed in normal and fault runs. |
| Portability on ARM | A separate four-process run used two Linux ARM64 binaries and the Android ARM64 binary under QEMU, with a Linux amd64 desktop simulation. Both the normal and fault runs passed. |
| Browser dashboard | Chromium headless at 640×480 exercised creation, selection, Return Home, an individual interaction window and local dialogue. |
| Linux companions | Tk/X11 on an 800×480 Xvfb display opened a conventional control window and a separate 72×72 wolf overlay for a real resident. |
| Packaging | The x64 Windows GUI and console executables, Linux ARM64/amd64 executables and Android ARM64 APK were built. Android's apksigner verified v2 and v3 signatures. |
| AI, privacy and resource failure | A controlled Ollama-compatible endpoint exercised the provider interface, measured throughput, authenticated requests and subsequent failure. Loss of the provider preserved the identity and private memories. Private and explicitly shared discoveries were tested separately. |

The automated runtime cases additionally cover home reservations, an uninhabited controller using a remote owner workflow, low portable battery, multi-destination travel, a missing sanctuary, failed evacuation, per-ID budgets, replayed messages, tier changes and already-settled departures with the previous host offline.

## Acceptance checkpoints

1. Aster starts on the collar and records a private discovery. Bramble starts on Windows.
2. Aster travels to Windows. A structured play event updates both relationships and memories. Bramble cannot see Aster's private discovery.
3. Aster travels to PT35. Bramble remains the sole Windows resident.
4. The empty collar requests Return Home. Aster returns at epoch four with the original memory prefix, the play relationship and three migration records.
5. Bramble travels to Android. Windows reports zero residents and a safe shutdown. The fixture terminates the Windows host process.
6. Both remaining hosts answer a local interaction and append a private memory while the Windows process is offline.

The fault variant takes the destination offline, loses a PREPARE acknowledgement, terminates the source immediately after durable release, then loses a COMMIT acknowledgement on Return Home. It checks the source never declares success on the failed attempt and activates only once after recovery. Fault injection is compiled exclusively into `-tags familiar_demo` binaries.

## Reproduce the mixed run

On Linux with Go, Python 3, Wine 10 or later, qemu-aarch64, debugfs, curl, Git and unzip available, run `scripts/mixed-linux.sh`. The fixture uses a fresh Wine prefix and downloads the pinned AOSP runtime APEX solely for its ARM64 dynamic linker. All resident state is temporary. The normal four-process fixture in the main README requires only Go and Python. Each temporary host uses a manual four-resident ceiling to keep an emulated system’s transient startup load from changing the demonstration topology. The runtime continues to enforce its resource limits. Dedicated tests separately exercise automatic recommendations and exhausted destinations.

For an interactive Windows test, build `Familiar.exe` and use PowerShell in an isolated desktop session:

```powershell
$env:FAMILIAR_GUI_TEST_EXE = (Resolve-Path .\Familiar.exe).Path
go test -v -count=1 -run TestNativeDesktop ./internal/front
```

The Android emulator fixture uses ADB forwarding to the app’s private loopback endpoint. Its debug build is produced separately from the ARM64 distribution.

## Platform and release limits

- Physical Windows 10/11, a physical Android handset, the 4 GB Collar Pet and the PT35 were unavailable for this run. Native Windows Server, the Android emulator and the mixed Wine/Bionic fixture cover the execution paths listed above. Native handset lifecycle, OEM power management, Windows session end, toast policy, startup persistence, DPI and physical monitor layouts still need device validation.
- The Windows executable is unsigned. The Android APK is development-signed. Stable code signing and a store release require the owner's release identities. A replacement Android signing key requires moving residents off the phone before reinstalling.
- Linux companions use Tk/X11 or XWayland. Native Wayland compositor support for unrestricted desktop overlays varies. The local dashboard and headless runtime work independently.
- Dialogue quality with production models, device-specific GPU/NPU throughput and live thermal/battery readings still require target-device validation. There is no bundled model. Ollama can verify GPU offload from model VRAM. llama.cpp currently supplies measured throughput for tier 2. A733 VIPLite model execution is outside this release.
- Per-familiar RAM and state limits are application-level commitments. There are no separate operating-system sandboxes for individual familiars or independently launched inference engines. Pair only devices controlled by the same owner. There are no separate tenant accounts, malicious-peer consensus or automatic replacement of a permanently lost authority disk.
- All records share one transactional host file. The writer rewrites it per durable change; this implementation targets household-scale fleets. Receipts and migration history accumulate. Source or destination failure after commitment may require the same durable host to reconnect. Changing a home while its former home is unreachable explicitly reports a retained slot. The owner can reclaim it with `unreserve --id ID --to OLD_HOME` once reachable.
- The desktop artwork is an original shared wolf sprite, with a small palette of appearance variants on Windows and in the dashboard. Advanced species rigs and animation artwork are future work.
