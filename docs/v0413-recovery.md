# A Place Called Home development handoff

Start from `feature/a-place-called-home-v0413`, based on `e364c29e19e0a27bdefd44706753cad4f20e9871` (merged v0.4.12). Track scope in [issue #22](https://github.com/DakotaWolfi/Digital-Familiar/issues/22). Keep production releases, PR #19, and Godot independent.

## Windows desktop and local shutdown

The Windows desktop previously waited for the entire trusted fleet before applying the local scene. A fleet error discarded the healthy local result. Its window map could also retain destroyed or hidden windows and suppress a replacement. Both paths could delay or suppress rendering. The exact cause on the reported HP remains unconfirmed. The desktop now refreshes the authoritative local scene independently, reconciles hidden or stale window handles and mismatched pen owners, and retries failed drawing. Repair visibility refreshes the desktop without changing hidden settings. The local renderer report lists expected and actual windows, reasons, display rectangles, and presentation faults.

Close desktop interface leaves the backend running. Restart desktop interface replaces the Windows frontend only. Stop application and runtime previews residents, guests and open transfers, then uses the existing evacuation and custody workflow. Failed transfers leave the runtime running and report why. External supervisors keep their own stop mechanism. Native acceptance should cover repeated house entry/exit, invalid displays, HWND loss, monitor changes, and frontend-only restart on a populated host.

## Windows update and shortcuts

A correctly named and checksummed ZIP could still contain the wrong release binaries. The updater previously discovered that mismatch only after stopping the host. The helper also treated GUI and CLI executable paths as different roots when they represented the same installation. The replacement verifies both packaged executable versions before checkpointed activation, preserves the root across staged upgrades, and records the backend and GUI hashes used for startup. Existing Windows packages can still perform their own earlier handoff. The exact source of the two staging copies on the HP needs the original installed paths, update result and downloaded package.

From the running Windows tray, choose **Install Start menu shortcut…** or **Install Start menu and desktop shortcuts…**. The CLI equivalent is `familiar-cli.exe install-launcher` with optional `--desktop` after the command. No elevation is required. Existing executables and the selected private state directory stay in place. The stable launcher refuses missing or altered activated files. Windows automatic startup uses the same fixed launcher after it has been installed. To recover a stale shortcut, start the verified matching package from its extracted folder and reinstall its shortcuts. Keep old packages until activation succeeds.

The native Windows verification still needs the two published 0.4.10.1 executables and a populated 0.4.12 fixture on an isolated interactive session. After installing, compare `Familiar.exe --version`, `familiar-cli.exe --version` and runtime `status`. Exercise a corrupted candidate and an unavailable show window. Confirm the shortcut still targets the fixed launcher, the evacuated host can restart, and residents, settled ownership, objects and reservations remain unchanged.
