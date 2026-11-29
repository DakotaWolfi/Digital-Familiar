# Verification record

Local acceptance run, 29 November 2026. Initial acceptance used Go 1.25.5. The public release uses Go 1.27.4. The Android application used SDK 35, build-tools 35.0.0 and JDK 21. The source includes tests, repeatable process fixtures and a native-platform CI workflow. [Hosted run 46207616458](https://github.com/DakotaWolfi/Digital-Familiar/actions/runs/46207616458) passed both the Linux and native Windows jobs, including the native Win32 UI and both departure demonstrations. Its Android job identified an SDK tools path issue before starting the emulator.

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

The CI workflow includes a Windows runner and a real Android emulator test. The latter uses a separate debuggable APK to reach the private loopback endpoint through ADB and exercises live Linux/Windows/Android transfers. The distributable APK has debugging disabled.

## Platform and release limits

- Physical Windows 10/11, a physical Android handset, the 4 GB Collar Pet and the PT35 were unavailable for this run. Wine/Bionic results cover executable behaviour and protocol interoperability. Native handset lifecycle, OEM power management, Windows session end, toast policy, startup persistence, DPI and physical monitor layouts still need device validation.
- The Windows executable is unsigned. The Android APK is development-signed. Stable code signing and a store release require the owner's release identities. A replacement Android signing key requires moving residents off the phone before reinstalling.
- Linux companions use Tk/X11 or XWayland. Native Wayland compositor support for unrestricted desktop overlays varies. The local dashboard and headless runtime work independently.
- Real model quality, device-specific GPU/NPU throughput and live thermal/battery sensors require the target hardware and an installed model. There is no bundled model. Ollama can verify GPU offload from model VRAM. llama.cpp currently supplies measured throughput for tier 2. A733 VIPLite model execution is outside this release.
- Per-familiar RAM and state limits are application-level commitments. There are no separate operating-system sandboxes for individual familiars or independently launched inference engines. Pair only devices controlled by the same owner. There are no separate tenant accounts, malicious-peer consensus or automatic replacement of a permanently lost authority disk.
- All records share one transactional host file. The writer rewrites it per durable change; this implementation targets household-scale fleets. Receipts and migration history accumulate. Source or destination failure after commitment may require the same durable host to reconnect. Changing a home while its former home is unreachable explicitly reports a retained slot. The owner can reclaim it with `unreserve --id ID --to OLD_HOME` once reachable.
- The desktop artwork is an original shared wolf sprite, with a small palette of appearance variants on Windows and in the dashboard. Advanced species rigs and animation artwork are future work.
