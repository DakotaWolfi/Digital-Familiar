# A Place Called Home development handoff

Start from `feature/a-place-called-home-v0413`, based on `e364c29e19e0a27bdefd44706753cad4f20e9871` (merged v0.4.12). Track scope in [issue #22](https://github.com/DakotaWolfi/Digital-Familiar/issues/22). Keep production releases, PR #19, and Godot independent.

## Windows desktop and local shutdown

The Windows desktop previously waited for the entire trusted fleet before applying the local scene. A fleet error discarded the healthy local result. Its window map could also retain destroyed or hidden windows and suppress a replacement. Both paths could delay or suppress rendering. The exact cause on the reported HP remains unconfirmed. The desktop now refreshes the authoritative local scene independently, reconciles hidden or stale window handles and mismatched pen owners, and retries failed drawing. Repair visibility refreshes the desktop without changing hidden settings. The local renderer report lists expected and actual windows, reasons, display rectangles, and presentation faults.

Close desktop interface leaves the backend running. Restart desktop interface replaces the Windows frontend only. Stop application and runtime previews residents, guests and open transfers, then uses the existing evacuation and custody workflow. Failed transfers leave the runtime running and report why. External supervisors keep their own stop mechanism. Native acceptance should cover repeated house entry/exit, invalid displays, HWND loss, monitor changes, and frontend-only restart on a populated host.

## Windows update and shortcuts

A correctly named and checksummed ZIP could still contain the wrong release binaries. The updater previously discovered that mismatch only after stopping the host. The helper also treated GUI and CLI executable paths as different roots when they represented the same installation. The replacement verifies both packaged executable versions before checkpointed activation, preserves the root across staged upgrades, and records the backend and GUI hashes used for startup. Existing Windows packages can still perform their own earlier handoff. The exact source of the two staging copies on the HP needs the original installed paths, update result and downloaded package.

From the running Windows tray, choose **Install Start menu shortcut…** or **Install Start menu and desktop shortcuts…**. The CLI equivalent is `familiar-cli.exe install-launcher` with optional `--desktop` after the command. No elevation is required. Existing executables and the selected private state directory stay in place. The stable launcher refuses missing or altered activated files. Windows automatic startup uses the same fixed launcher after it has been installed. To recover a stale shortcut, start the verified matching package from its extracted folder and reinstall its shortcuts. Keep old packages until activation succeeds.

The native Windows verification still needs the two published 0.4.10.1 executables and a populated 0.4.12 fixture on an isolated interactive session. After installing, compare `Familiar.exe --version`, `familiar-cli.exe --version` and runtime `status`. Exercise a corrupted candidate and an unavailable show window. Confirm the shortcut still targets the fixed launcher, the evacuated host can restart, and residents, settled ownership, objects and reservations remain unchanged.

## Dashboard, settings, and device management

The existing dashboard controls now occupy Familiars, Buildings, World, Travel, Devices, Settings and Diagnostics. Individual familiar, house interior, workspace, monitor habitat, cleanup, About, and embedded building links retain their routes. Each building group keeps its own open state. In World, inspect and move stay close to the selection, and contextual object options start collapsed. Appearance reports which changes save immediately. Settings add personality presets, provider endpoint presets, and a private raw-configuration backup. Reload before saving raw settings if another window changed the configuration.

For local pairing, open **Devices → Pair on this local network**. Allow pairing for two minutes on the trusted device, and scan from the fresh device. Compare the eight digits shown independently on both devices, approve on the trusted device, and enter its code on the joining device. Advertisements only carry a public identity and listening port. Numeric addresses come from the discovery packet. The handshake uses the existing pinned TLS certificates and commits to requester entropy before the target supplies its own. Both owners confirm before the realm credential travels over the pinned connection. Requests expire and a lost acceptance response can be repeated only on the confirmed transcript with the same certificate. When multicast is filtered, use **Private invitation or direct address**. Device retirement and replacement continue to use the durable ID and existing reservation and custody rules.

Printstation controls are hidden for ordinary unconfigured hosts. Go to **Settings → Integrations** to show them, or run `familiar print-integration --value set --reserve`. This control changes visibility. Printing and autonomous novelty jobs still require their existing configuration and consent. Configured deployments keep their controls by default and the station still prioritizes electrical safety reports.

## Travel and diagnostics

Household expeditions, global visits and shutdown now have separate panels. The runtime treats a portal `409` carrying the defined `rate-limit` error as throttling, and retains ordinary ownership conflicts as conflicts. The local adapter replies with `429` and `Retry-After` for throttling. The client shares in-flight status and destination requests, preserves cached trip and admission data, and keeps drafts while background status changes. The diagnostics export includes counts, platform, update stage and health flags. It omits resident names, credentials, addresses, local paths and raw logs. The Logs panel currently displays the last updater outcome.

## Continue verification

- Reproduce the Go race suite and run `go test -race -count=8 -run 'Test(LocalLifecycle|LANPairing|LegacyHubRateLimit)' ./internal/familiar`.
- Build `familiar-demo` with `-tags familiar_demo` and run the dashboard, graphics, inventory, art-of-living, inventory-polish, architects, embedded-habitat and global-travel smoke scripts. The global-travel script needs a disposable PHP/MySQL portal and fixture TLS.
- Build the historical v0.4.12 fixture from the base SHA. Run `python scripts/inventory-upgrade-smoke.py OLD NEW 0.4.12`. The fixture covers 203 possessions, a mosaic, pinned gift, four residents and a reservation for a fifth travelling familiar.
- The existing Windows CI runs the native renderer test and the fixture update scripts. Complete the physical Windows checklist above and pair a real Android host with Windows across the local network. Use the existing invitation path for routable networks that filter multicast. Test Android on-screen and PT35 launcher behavior on their actual devices.
- Review the exact PR head and hosted results before considering integration. Production portal deployment, Android signing and release workflows stay with their existing owners.

## Local verification results

| Check | Result |
| --- | --- |
| Go vet and full race suite | Passed on Linux x86-64. |
| Focused shutdown, LAN pairing and rate-limit tests | Passed eight repetitions with the race detector. Pairing exercised real loopback TLS, wrong codes, rejection, expiry and replay with a different certificate. |
| Seven Chromium smoke scripts | Passed the dashboard, graphics, inventory, art-of-living, inventory-polish, architects and embedded habitat tests. The suite exercised 640 × 480 and phone-sized layouts, EN/DE, shared storage, graphics settings, all 64 fragment pixels, redacted export and integration visibility. |
| Historical and populated upgrades | The Linux v0.4.10.1 source-based fixture passed verified activation and corrupt-package rollback via the service-manager test double. The v0.4.12 fixture preserved 203 original possessions, the mosaic, gift and travel reservation. The four-host interrupted migration demo passed on simulated roles. |
| Platform builds | Go cross-built Windows x64, Linux ARM64 and Android ARM64. These are build checks. |

This environment did not run native Windows shortcuts or the historical Windows GUI/backend upgrade on the HP, physical Android/Windows LAN discovery, the Android installer, or PT35 hardware. The production portal was left untouched. Full PHP/MySQL portal integration remains part of hosted verification.

## Follow-up to hosted verification 47199660769

**Windows native drag.** The failed assertion followed a synthetic `WM_LBUTTONDOWN` with no physical button state while dragging a loose material in a running world. That fixture could exercise a different capture path from real input, and autonomous work could claim the same object. It also posted its display-change message without waiting for dispatch. The fixture now completes the display change synchronously, pauses autonomous work before placing the component, and sends a real primary-button gesture through `SendInput`. It verifies capture, the live preview, no early persistence, release, and movement of the same durable object on both axes. It logs the window, capture and object state if a stage fails. The original log lacks capture and reservation details, so the exact event behind that run is unconfirmed. Follow the new native check in the Windows verification job.

**Android roaming.** The API 35 landscape failure image shows the overlay and an active roaming label; the UI Automator dump from the same state omits every control inside the dashboard header. The app retained its overlay permission and the dashboard had focus. This was an accessibility failure during rotation, with no evidence of stale roaming status or stopped roaming. The Android activity now retains the existing WebView through orientation and screen-size changes, reapplies system insets, and republishes roaming status after the viewport changes. The command still goes through the same gesture-checked route and native consent UI. The emulator test requires a visible accessibility node in landscape, opens the native menu from it, and checks the active control again in portrait. The browser test covers the captured landscape viewport. API 35 native execution is required to confirm the accessibility fix.

Follow-up checks passed locally in Chromium, including the English roaming link at the captured Android landscape dimensions and its active-to-hidden status update. The Android Java sources compiled against the API 35 SDK, and the standalone roaming policy tests passed. The Windows test compiled for x64. The native Windows runner and API 35 emulator are the remaining execution checks.
