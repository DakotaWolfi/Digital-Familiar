# A Place Called Home development handoff

Start from `feature/a-place-called-home-v0413`, based on `e364c29e19e0a27bdefd44706753cad4f20e9871` (merged v0.4.12). Track scope in [issue #22](https://github.com/DakotaWolfi/Digital-Familiar/issues/22). Keep production releases, PR #19, and Godot independent.

## Windows desktop and local shutdown

The Windows desktop previously waited for the entire trusted fleet before applying the local scene. A fleet error discarded the healthy local result. Its window map could also retain destroyed or hidden windows and suppress a replacement. Both paths could delay or suppress rendering. The exact cause on the reported HP remains unconfirmed. The desktop now refreshes the authoritative local scene independently, reconciles hidden or stale window handles and mismatched pen owners, and retries failed drawing. Repair visibility refreshes the desktop without changing hidden settings. The local renderer report lists expected and actual windows, reasons, display rectangles, and presentation faults.

Close desktop interface leaves the backend running. Restart desktop interface replaces the Windows frontend only. Stop application and runtime previews residents, guests and open transfers, then uses the existing evacuation and custody workflow. Failed transfers leave the runtime running and report why. External supervisors keep their own stop mechanism. Native acceptance should cover repeated house entry/exit, invalid displays, HWND loss, monitor changes, and frontend-only restart on a populated host.
