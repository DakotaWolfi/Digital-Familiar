# v0.2.0 verification and known limitations

## Field evidence

The owner's physical Android application could observe Windows and successfully migrated one familiar to it. Windows then held that resident alongside two existing wolves. The empty phone was absent from Windows' destination list, so the reverse trip could not start. Those observations apply to v0.1.0. The affected household's private stores were never used as test fixtures.

The old host selected the first Go-enumerated IPv4 adapter and could advertise loopback if enumeration failed. Authenticated incoming observer connections did not teach the receiver a usable reverse route. Multicast setup could exit for the lifetime of the process after a single interface error. These behaviours reproduced the asymmetric symptom with controlled fixtures. The earlier emulator scenario supplied incoming port forwarding, which hid an unreachable phone listener. A physical network capture or a retest on the affected devices is still needed to establish which condition occurred there.

## Executed checks

| Environment | Result and scope |
| --- | --- |
| Native Linux x64, Linux ARM64 and Windows x64 runners | Race-enabled runtime tests and normal/interrupted 12-step demos on all three platforms. Windows x64 and Linux x64 also ran vet. The ARM64 runner executed the published v0.1 ARM64 fixture on its native CPU. Multiple independent handovers, capacity races, home reservations, abrupt process death, private memories, failed inference, tier transitions and unavailable sanctuaries are covered. |
| Real v0.1.0 executables | Created two desktop fixtures; migrated a third from a paired v0.1 phone-role host; upgraded the active state directory. All three complete records, ownership epochs, home assignments, host ID and peers matched. The automatic private backup equalled the last v0.1 file byte for byte. A subsequent new→old→new journey preserved affection and memories. |
| Windows native UI | The isolated Windows runner opened the actual Win32 window, recalled a remote familiar, checked transparent and opaque sprite hit regions and posted a left-click. The authoritative affection score increased. Two independent windows, complete passthrough and closing to tray were verified. The packaged PowerShell helper retained a running host's three private test records. [Native desktop job](https://github.com/DakotaWolfi/Digital-Familiar/actions/runs/46247568241/job/141298072615) |
| Android API 35 x86-64 emulator and Windows x64 PE under Wine | An installed foreground app created a resident with a private marker. It migrated to Windows, which held three residents, and returned to the empty Android host. Three rounds ended at epoch 7 with the same ID, home and original memories. The two other IDs stayed on Windows. The app survived HOME, lock/unlock, rotation, Wi-Fi toggling, force-stop and owner relaunch, and answered locally after Windows stopped. The phone opened a direct connection over the emulator Wi-Fi gateway. The authenticated return path also succeeded after Wi-Fi reconnected. ADB was used for owner/test control only. [Passing Android job](https://github.com/DakotaWolfi/Digital-Familiar/actions/runs/46248089874/job/141299736251) |
| Isolated kernel LAN | Two empty hosts on separate Linux interfaces paired over direct IP. After forgetting only their synthetic roster addresses, both learned signed DNS-SD advertisements and showed free slots. Both passed direct authenticated connection tests with legacy beacon traffic blocked inside the test namespaces. [LAN test log](https://github.com/DakotaWolfi/Digital-Familiar/actions/runs/46247568241/job/141298072674) |
| Controlled one-way route | Closed the destination's actual TLS listening socket, retained the phone-originated return path and transferred a resident through the normal durable journal. Invalid/stale advertisements, mismatched identities, pre-decision rollback and post-decision retry have separate tests. |
| Chromium at 640×480 and 390×810 | The real dashboard changed authoritative activity, placed and offered a puzzle, wrapped the layout, exported redacted diagnostics, selected a destination and migrated the resident. Sprite tests also measured wrapping on English text and German compound words and checked negative monitor origins, per-resident motion and mirrored hit masks. |

All four feature-branch platform jobs passed together. [Complete platform run](https://github.com/DakotaWolfi/Digital-Familiar/actions/runs/46247568241)

The Android release gate also builds the unmodified v0.1 Android source with a separate disposable test signer. It creates a resident before installing Living, checks the two listeners and verifies the original host, home, epoch and private memories after Living completes its three round trips.

The main workflow attaches binaries and creates a release only after the runtime, ARM64 and Android jobs pass. Each release ZIP includes this report, its license inventory and the upgrade procedure. [Workflow and release gates](https://github.com/DakotaWolfi/Digital-Familiar/actions/workflows/verify.yml)

## Reproduce

```sh
go test -race -count=1 ./...
go vet ./...
go build -tags familiar_demo -o familiar-demo ./cmd/familiar
python3 scripts/legacy-fixture.py legacy-fixture
python3 scripts/upgrade-smoke.py ./legacy-fixture ./familiar-demo
python3 scripts/demo.py --binary ./familiar-demo
python3 scripts/demo.py --binary ./familiar-demo --faults
python3 scripts/dashboard-smoke.py --binary ./familiar-demo --chromium /path/to/chromium
```

The dashboard fixture uses Python Playwright. The Linux-only DNS-SD fixture creates disposable network namespaces with `sudo python3 scripts/discovery-smoke.py ./familiar-demo`. The CI configuration includes the Android SDK/NDK, emulator and Wine commands. On Windows the native UI test uses `FAMILIAR_GUI_TEST_EXE` on an isolated desktop. The fault-injection hooks exist only in a `familiar_demo` build.

## Physical acceptance still open

- On the affected Windows 10/11 PC, follow the in-place upgrade, verify the three residents and inspect the empty phone's direct and return paths. The acceptance condition is a confirmed arrival on the phone with the same memories, followed by exactly two local residents on Windows. Repeat under that household's Wi-Fi conditions. Emulator NAT and Linux kernel multicast tests cover different paths.
- The release Android APK targets ARM64. The automated Android runtime is a separately built debuggable x86-64 APK using the same sources. OEM long-term idle policies, Wi-Fi roaming between real access points, physical touch and days-long battery usage need device testing. A force-stopped app resumes when the owner launches it.
- Native Windows desktop coverage used Windows Server on a hosted x64 runner. Tests cover monitor geometry and text measurement. Mixed-DPI physical monitors, actual pointer use across taskbars, shell replacement and individual Windows 10/11 editions still need field checks.
- The original A733/4 GB collar and Raspberry Pi 5/8 GB PT35 were unavailable. Low-power profiles use telemetry and CPU fallback. No physical NPU throughput, battery endurance or coexistence with the owner's existing peripheral services is claimed.
- The optional Linux overlay requires X11 Shape and Tk. A Wayland-only compositor can use the dashboard. Native Windows renders separate desktop objects; the Linux overlay offers the same objects via the individual habitat. The interface is in English; it preserves and wraps German names, dialogue input and memories.
- Resource inspection shows stored state bytes, per-resident memory budget and measured host performance. It cannot attribute OS-wide GPU or memory use to one familiar sharing the process. Optional inference was exercised with provider failure fixtures; no large model is bundled.
- See the Android signing instructions before updating an installed package. The v0.1 historical signing key was unavailable. [Signing and upgrade paths](upgrade.md)
