# Digital Familiar

**A Place Called Home (v0.4.13 development)** brings a dedicated dashboard for familiars, buildings, world, travel, devices, settings and diagnostics, with Windows lifecycle fixes and consent-based local pairing. [Development guide and physical acceptance checklist](docs/v0413-recovery.md)

**Everything in Its Place (v0.4.10.1)** adds mixed-owner material groups, shelf and chest inspection, optional stored-item floor plan views, direct building navigation and refined companion artwork. [Verification and screenshots](docs/inventory-polish/README.md)

**Making Friends (v0.4.8.2)** adds resident–visitor encounters, proximity-checked gifts, and independent loose-object and storage budgets. [Release notes](https://github.com/DakotaWolfi/Digital-Familiar/releases/tag/v0.4.8.2) · [Verification](docs/verification-v0482.md)

**A Little More Alive (v0.4.9)** adds nine illustrated species, three graphics modes, improved English and German coverage, and more reliable Travel Hub connectivity. [Artwork and verification](docs/verification-v049.md)

[Global Travel Hub](docs/global-travel.md) supports opt-in cross-household visits, encrypted transit custody, and return after a destination outage. The PHP website is maintained separately on the `travel-portal` branch.

A familiar can live on Collar Pet, PT35, a Windows PC, an Android phone or a headless sanctuary. Each host can run several residents. A familiar carries its identity, relationships, memories, appearance and schedule when it moves. Any paired owner device can call it home.

[Minds & Personalities in v0.4.0](docs/minds.md) covers inference setup, species, feeding, fetch, digging and image fragments.

[A Living Little World in v0.4.1](docs/living-world.md) covers bounded desktop clutter, house interiors, gifts, German inference and autonomous colour collection.

[Neighbours & Accessories in v0.4.2](docs/neighbours.md) covers monitor habitats, house visits, workshops, pixel diagnostics and collars.

[Home Improvement in v0.4.3](docs/home-improvement.md) covers the interior editor, home repairs and upgrades, and the dashboard theme.

[Life & Companionship in v0.4.4](docs/companionship.md) introduces native Wayland companions and more varied offline routines.

[Little Architects & Explorers in v0.4.5](docs/little-architects.md) adds component repairs, shared buildings, and opt-in resource expeditions.

[Host Management & Embedded Habitats in v0.4.6](docs/embedded-habitats.md) adds trusted-host controls, recognisable neighbourhood buildings, a PT35 habitat, and experimental Printstation integration.

## Download v0.4.10.1

[Windows x64 ZIP](https://github.com/DakotaWolfi/Digital-Familiar/releases/download/v0.4.10.1/Digital-Familiar-0.4.10.1-Windows-x64.zip) · [Linux ARM64 and x64 ZIP](https://github.com/DakotaWolfi/Digital-Familiar/releases/download/v0.4.10.1/Digital-Familiar-0.4.10.1-Linux.zip) · [Android ARM64 APK](https://github.com/DakotaWolfi/Digital-Familiar/releases/download/v0.4.10.1/Digital-Familiar-0.4.10.1-Android-arm64.apk) · [Android side-by-side APK](https://github.com/DakotaWolfi/Digital-Familiar/releases/download/v0.4.10.1/Digital-Familiar-0.4.10.1-Android-Side-by-Side-arm64.apk) · [SHA-256 checksums](https://github.com/DakotaWolfi/Digital-Familiar/releases/download/v0.4.10.1/SHA256SUMS)

**Android users.** Compare the published APK signer with your installed version. If it changed, evacuate and verify all residents before replacing the empty application. An encrypted empty-host checkpoint can preserve host identity in v0.4.8.2. [Android signing](docs/android-signing.md)

**Upgrading an existing installation?** Start on the computer that currently owns the residents. The Windows package can upgrade a running, inhabited host. Android Living can coexist with the original v0.1 app. If upgrading an existing Living installation with a different signer, move its residents to another trusted host first. [Upgrade and return a phone-born familiar](docs/upgrade.md)

## Run it

| Platform | Start the host | Open the interface |
| --- | --- | --- |
| Windows 10/11 x64 | Double-click **Familiar.exe**. The first launch starts a background process under your account. | Use **Open Digital Familiar** in the tray to open the dashboard. |
| Orange Pi Zero 3W or PT35 | Copy the Linux ARM64 binary, name it `familiar`, make it executable and run `familiar serve --role collar --name "Collar Pet"` or `familiar serve --role portable --name PT35`. | `familiar gui` opens the local dashboard. Use the CLI over SSH on a headless collar. |
| Linux desktop or server | Run the matching Linux binary with `familiar serve`. A sanctuary uses `--role sanctuary`. | `familiar gui` opens the dashboard. `familiar companion` opens native Wayland pets on Sway, or optional X11 pets with Python 3, Tk and X Shape. |
| Android ARM64, API 26+ | Install the downloaded **Android ARM64 APK** and open **Digital Familiar Living**. The app starts a foreground host service. | Open the app or tap its ongoing notification. |

Windows runs without a separate installation of Go, Python or an AI engine. The standalone GUI and the console executable share the same per-user host. Closing the native window folds it into the tray. **Close desktop interface** leaves the resident runtime running. **Companion options** controls input passthrough, monitor-aware animation, frame rate, topmost mode, distraction-free mode and current-user startup.

## Pair the first two hosts

On the v0.4.13 development branch, open **Devices → Pair on this local network**. Allow pairing on the trusted device, scan from the new device, and compare the eight-digit code on both screens. Approve on the trusted device and enter its code on the new device. Use **Private invitation or direct address** if the network filters multicast.

1. On the collar, start the host with the **collar** role. Create the original familiar there. It receives the collar's permanent host ID as its home and a reserved home slot.
2. On the collar dashboard open **Pair devices → Create invitation**. A headless host can run `familiar invite`.
3. Transfer the entire invitation privately to the new Windows host. Open **Dashboard → Pair devices**, paste the invitation and choose **Join owner’s devices**. In a terminal, use `familiar-cli.exe join --file invitation.json`. Enrol each additional fresh device before creating residents on it.
4. Select the familiar and choose **Interact** to set a destination or talk to it. **Return Home** is available from a paired device even if it has zero residents.

Invitations expire in ten minutes. Pairing uses the permanent host identity in the invitation. Enter an explicit reachable address with the invitation when multicast is unavailable. A paired device can learn a route from an existing authenticated connection. Use **Network diagnostics** to test both directions and copy a redacted report. The default migration port is TCP 47440; Android Living beside the original uses 47442. Discovery supports signed DNS-SD on UDP 5353 and compatible IPv4 beacons on UDP 47441. [Network troubleshooting](docs/troubleshooting.md)

## Customise and update

Open **Familiar settings** to rename, choose seven colour regions, or delete a familiar with typed confirmation. A private optional backup and a signed deletion marker are kept on the authoritative host.

Open **About Digital Familiar and updates** in the dashboard or **About** in the Windows application. Automatic checks are enabled by default. Downloads and installation have independent controls; installation always needs confirmation. [Signing and recovery](docs/android-signing.md) · [v0.2.1 verification](docs/verification-v021.md)

## Pick Up & Play

On Windows, click a familiar to pet it, drag to pick it up, and release to put it down. Drag exposed virtual objects directly, and use **Click through** when you want the overlays to pass mouse input to your other apps. [Verification](docs/verification-v031.md)

## Little Engineers

Familiars can collect supplies, carry them to a project and build virtual structures together. Use **Virtual workspace** for inventory, crafting or world controls. On Windows, open **Companion options** to choose a resizable pen, hide desktop overlays, pause simulation or enable click-through. [Little Engineers guide](docs/little-engineers.md) · [v0.3.0 verification](docs/verification-v030.md)

## Interact with a resident

Left-click a Windows wolf to pet it, double-click for its individual window, or right-click for its action menu. Transparent pixels pass through to the application below. The tray controls text visibility, frame rate, pace, topmost mode and complete input passthrough.

The individual habitat works with touch, mouse and keyboard. Pet, play, talk, offer an object, invite a friend, follow, recall a memory or rest. Open its inspection panel for current needs, the reason for its activity, home, relationships and recent journeys. A placed object belongs to that host. Social memories, personality and attachment travel with the resident. Optional inference can enhance dialogue; the offline engine handles every basic interaction.

## Departure and shutdown

**Prepare to Leave** accepts one or more selected familiars. Each card has its own travel destination. The default travel device is the collar. The workflow checks identity, protocol, battery and resource commitments, then verifies destination activation and source release for each transfer. A source may keep its other residents. The report lists alternative destinations when a requested move fails.

The collar’s fuel gauge may live behind the ESP32-S3 instead of Linux power-supply sysfs. Feed actual samples into `power.json` with the supplied adapter. The sample expires after 90 seconds. Android supplies its own BatteryManager measurements. Unknown portable-device power keeps **Prepare to Leave** pending.

```sh
python3 scripts/power-sample.py --dir ~/.config/DigitalFamiliar --percent 78 --charging no
familiar return-home --id FAMILIAR_ID
familiar prepare-to-leave --jobs FAMILIAR_A=COLLAR_ID,FAMILIAR_B=PHONE_ID
familiar home-availability --id FAMILIAR_ID
familiar set-home --id FAMILIAR_ID --to PT35_ID --reserve
familiar preferences --id FAMILIAR_ID --reason fallback --hosts SANCTUARY_ID,PT35_ID
familiar return-home --id FAMILIAR_ID --via PAIRED_HOST_ID
```

**Evacuate this host** supports local persistence, an owner decision, individual homes, fallback, portable, sanctuary and explicitly selected destinations. **SafeShutdown** requires a settled journal and the selected persistence or evacuation outcome. Failed transfers display their status and remain recoverable. **Resume admissions** opens a host after an abandoned evacuation. After a completed shutdown workflow, admissions resume on the next start.

Windows **Shut down PC** requests confirmation and runs the configured policy before invoking Windows shutdown. The default is **persist**. Set **ShutdownPolicy** to **home** to send residents home. Linux includes a user systemd unit and an explicit `familiar-shutdown` wrapper. The wrapper proceeds only after a successful report. External OS shutdown always has a bounded best-effort path.

## Administration and intelligence

```sh
familiar status
familiar fleet
familiar config > host-config.json
# Edit the returned settings, then apply them.
familiar configure --file host-config.json
familiar config --via SANCTUARY_ID
familiar get --id FAMILIAR_ID
familiar remember --id FAMILIAR_ID --text "Blue pebble at the demo dock"
familiar interact --id FAMILIAR_A --other FAMILIAR_B --value play
familiar summarise --id FAMILIAR_ID
familiar plan --id FAMILIAR_ID
```

The CLI accepts `--dir PATH` before the command. Windows console examples use `familiar-cli.exe`. Normal locations are `%LOCALAPPDATA%\DigitalFamiliar` on Windows, the XDG user configuration directory on Linux and private app storage on Android. A second daemon cannot open the same host directory. Run each active host from its own local filesystem.

All five performance profiles work on ARM64 and x86-64. Start with **Balanced**. **ReserveRAMMiB** leaves headroom for the existing Collar Pet or PT35 software. `AutoCapacity` applies a recommendation under the configured ceiling. Optional **ResidentLimits** entries override the default budgets by familiar ID, for example `{"<ID>":{"RAMMiB":160,"StateKiB":768}}`. Manual capacity still enforces memory, disk, temperature, CPU and battery admission limits. Host **Role** expresses where a resident can travel. Measurements determine intelligence and capacity.

Model use is optional. For a locally installed Ollama model, set **Model.Engine** to `ollama`, **URL** to `http://127.0.0.1:11434`, and **Model** to the installed model name. For an existing llama.cpp server, use `llama.cpp` and its loopback URL. Run `familiar benchmark` to measure generation speed. Enable **Provide** on a compute host and choose it under a resident's **Inference provider** to permit remote inference. Basic behaviour, migration and ownership work offline.

## Build and reproduce

Go 1.23 or newer is required. Builds for this delivery used Go 1.27.4 and the standard library. From the repository root:

```sh
go test -race -count=1 ./...
go vet ./...
go build -trimpath -o familiar ./cmd/familiar
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w -H windowsgui" -o Familiar.exe ./cmd/familiar
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o familiar-linux-arm64 ./cmd/familiar
go build -tags familiar_demo -o familiar-demo ./cmd/familiar
python3 scripts/demo.py --binary ./familiar-demo
python3 scripts/demo.py --binary ./familiar-demo --faults
```

The Android build uses JDK 17+, Android SDK platform 35, build-tools 35.0.0 and Android NDK r28c on Linux x64. Set `ANDROID_HOME` and `ANDROID_NDK_HOME`, then run `scripts/build-android.sh`. Release APKs include ARM64 and require `FAMILIAR_KEYSTORE`, `FAMILIAR_KEY_ALIAS` and `FAMILIAR_KEYPASS`. Set `FAMILIAR_TEST_APK=1` to build a disposable test APK with the x86-64 emulator ABI. [Release signing](docs/android-signing.md)

Read the [architecture and protocol](docs/architecture.md), [hardware notes](docs/hardware.md) and [v0.2 verification and limitations](docs/verification-v020.md).

## License

Digital Familiar, its original wolf artwork and its documentation are available under the [MIT License](LICENSE). The linked Go runtime and third-party contributions retain their own notices. Read the [dependency and asset inventory](docs/licensing.md) and the [full distribution notices](THIRD_PARTY_NOTICES.txt). The desktop dashboard includes **Licenses and credits**. Every executable also exposes `familiar licenses` offline.

The release workflow verifies the Windows and Linux runtimes and an Android emulator transfer before packaging a new version. [All releases](https://github.com/DakotaWolfi/Digital-Familiar/releases)
