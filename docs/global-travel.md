# Global Travel Hub

Global Travel is optional. Local residents, private memories, houses, pairings and existing local migration continue without an account or internet access. The peer-to-peer protocol stays at version 1. Use v0.4.7 on the source, designated home and all participating hosts. Start with the [hosted portal installation guide](https://github.com/DakotaWolfi/Digital-Familiar/blob/travel-portal/docs/plesk.md).

## Set up a household

1. Pair your hosts using the existing local invitation first. A new household can use a single host. Keep the private host state backups in your own storage.
2. Register at the portal with an administrator-issued code and save the displayed household key. Share the key only with the household owner.
3. On each participating host, open **Global Travel Hub** in its familiar dashboard. Enter the portal HTTPS URL and household key, then enroll the host. Its designated home must be enrolled before a familiar can travel. UI and CLI use the same authenticated loopback commands.
4. To accept guests, opt in both in the portal’s household settings and on the chosen host. Set visitor capacity, maximum visit time and public, friends, invitation or private admission. Greetings and virtual keepsakes have separate permissions. Your normal household slots and hardware capacity still apply.
5. From the host where the familiar lives, choose **Find destinations**, select an eligible destination and start a visit. The gateway needs only outbound HTTPS. The directory hides private destinations and filters by eligibility.

A foreign guest appears in the destination dashboard with the projected animation, its public appearance and checkpoint revision. It uses a limited activity routine, and a resident can greet it or offer one virtual keepsake when permitted. The visiting runtime cannot read its private memories or access either household’s local objects, printers, files or equipment. A keepsake is generated from an approved event on receipt at home. Full storage keeps the associated memory. A guest never becomes a normal local resident of the foreign household.

## Return, recall and shutdown

Open **Travellers and recovery** on an enrolled owner host or sign in to the website. **Recall** asks the guest runtime to checkpoint and release authority. If the home is online and has capacity, it retrieves automatically. When home is offline, the traveller waits in hub custody. You may choose **Approve retrieval here** on another paired, enrolled owner host, or approve it in the portal. A retrieval at an alternate keeps the original home assignment. Set a new home explicitly from the familiar window after it returns. A retired home is marked in the familiar inspector and must be changed or replaced explicitly.

Use **Prepare shutdown** before powering off. Local residents can persist or be transferred to a chosen trusted host. Set a per-familiar preference in the hub panel to override the saved host default, or choose an explicit shutdown policy for this run. A foreign visitor relinquishes its lease and waits safely in the hub if home is offline. **Safe to shut down** requires confirmation of outstanding local guest handoffs. If the hub is unreachable with a guest pending, the report stays unsafe. Restore connectivity and retry, or allow the lease to expire after an unexpected shutdown. Ordinary residents can remain safely persisted during a hub outage. The workflow prepares the application and does not switch off the device.

Guests stop progressing when checkpoints cannot be acknowledged or their lease can no longer be renewed. Recovery after a crash uses the last acknowledged revision. The most recent unacknowledged activity may be lost. A trip can be marked waiting while the checkpoint is intact and home is still offline. An assigned return is complete only after the receiving host records durable activation and confirms it. Treat a lost receiving disk after the final grant as a recovery incident. Restore that host’s private journal or reconcile with the hub administrator before taking any action that could create a duplicate.

## CLI

Commands are executed on the local host. Use `familiar request` with private JSON on standard input for enrollment so the owner key stays out of shell history. The JSON object uses `Action: "global-enroll"`, the HTTPS address in `Target`, and the portal key in `Text`.

```sh
familiar travel-hub-test --url https://df-travel-hub.famosindustries.ch
familiar global-status
familiar global-directory
familiar global-depart --id FAMILIAR_UUID --to DESTINATION_HOST_ID --value 30
familiar global-recall --id TRIP_ID
familiar global-retrieve --id TRIP_ID
familiar global-sync
familiar evacuate --value preferences
```

The portal identifies a trip separately from a familiar. If a start request loses its reply, the client retries its durable journal with the same ID. A frozen, unpublished departure can be cancelled through `global-cancel --id JOURNAL_ID` after the hub confirms the cancellation. Automatic departures are off by default. Enable them for the host and particular familiars to allow rare personality-driven visits, with two-hour opportunity windows and consent at the destination.

## Upgrade and diagnostics

Keep the same private Windows or Linux state directory. For Android compare the published APK signing certificate against the installed one before replacing the app. An Android app uninstall removes its local world and identity. Use the v0.4.6 encrypted empty-host checkpoint procedure when a signer change requires replacement. Finish travel and local transfers before a downgrade or identity backup. Recover local encrypted state through the normal host backup procedure.

Check **Global Travel Hub** for enrollment, the last confirmed trip status, the last successful travel sync, and the next automatic sync. **Travel Hub diagnostics** shows the last attempt and last success for each operation. The last published heartbeat records what the host reported at that time, including the number of slots. It can remain visible during a connection failure. Cached trip and destination results are marked when they are stale.

If the dashboard cannot reach the local Familiar runtime, start the application. An open dashboard normally reconnects when the runtime restarts. Reopen the dashboard from the application if the previous local port is unavailable or the dashboard needs authorization. **Test HTTPS connection** runs from the local runtime and checks portal DNS, TLS, and API readiness without a household credential. If HTTPS works but the authenticated sync fails, check **Travel Hub diagnostics** for the failing operation. For authentication failures, have the household owner check that the host is still authorized. Destination availability also requires a recent heartbeat, capacity, and permission from the destination household.

The runtime retries temporary portal failures automatically and observes the rate-limit retry time. Pending departures and returns are reconciled using their existing journals. Valid visitor leases remain in effect until their deadline, and the portal can fence an expired lease. Credentials and checkpoint contents are excluded from exported host diagnostics.

[Protocol and deployment](https://github.com/DakotaWolfi/Digital-Familiar/tree/travel-portal/docs) · [Upgrade guide](upgrade.md)

## Verification

| Environment | Checks |
| --- | --- |
| Local PHP 8.4.27 and MySQL Community Server 8.4.13 | Registration and scoped directory, HTTP authorization and CSRF, private-file access, concurrent recall and return receipt replay, expiry fencing, graceful surrender, offline return custody, restoration of an active backup into a disposable schema, recovery hold, retention and revocation. |
| Local Go hosts using HTTPS and the same PHP/MySQL portal | Two households, source restart after a lost departure response, guest privacy and a permitted keepsake, acknowledged checkpoints, guest shutdown while home was offline, hub outage with a local resident, forced destination stop, fenced expiry, lost return decision and exactly one recovered resident. |
| Hosted Windows x64, Linux x64, native Linux ARM64 and Android API 35 emulator | Go race and platform regression suites, native Windows and simulated Sway companions, local migration and Android/Windows round trips, plus the standalone portal integration job. |
| Public packages | Windows, Linux and Android archives matched the published SHA-256 manifest. The published Linux x64 upgrade and rollback preserved three familiar UUIDs, their ownership epochs, the host ID and durable records. ARM64 Linux and Android runtime binaries reported v0.4.7 under QEMU. |

Chromium verified the portal login and administration controls at 390 × 810 and 640 × 480. The Plesk installation and physical devices await acceptance. The Git deployment change only updates the website branch. The tests used disposable databases and synthetic household state.

[Application CI](https://github.com/DakotaWolfi/Digital-Familiar/actions/runs/46417032855) · [Portal CI](https://github.com/DakotaWolfi/Digital-Familiar/actions/runs/46416828606) · [Release packages](https://github.com/DakotaWolfi/Digital-Familiar/releases/tag/v0.4.7)

The published Android APK uses a fallback certificate different from the v0.4.6 public release. The v0.4.7 certificate SHA-256 is `97fb97290a548fddb83ab4c4b1c7c23631b4a13f50e6082f32294da31d12372d`. Preserve the v0.4.6 host’s encrypted checkpoint before replacing its APK.

## Visiting habitat and hospitality

A lease-backed visitor can appear beside residents in the Windows desktop companion, supported Linux companions and the shared in-app or launcher habitat. Open **Interact in habitat** from the guest list. In the habitat, select the visitor, then select a local familiar, building or eligible toy to act on. Guest controls expose public appearance, activity and permitted possessions. The owner’s private familiar state stays encrypted and unavailable to the receiving household.

The local owner sets hospitality as a household policy. A resident owner can choose to invite a visitor based on its personality and relationship. Explicit house privacy and capacity take precedence. Revoking a grant ends access. Guests can use permitted shared toys, but only unowned, unreserved portable objects can be collected. Exchanges require an offer and acceptance. A confirmed transfer keeps the same virtual object ID. The destination journals pending items, and the owner host applies the visit checkpoint when it retrieves its resident. Retention and quotas limit what a visit carries. If an ownership receipt is uncertain, the item remains pending until it can be reconciled.

HTTP 429 records the next retry time and does not create a replacement trip. A visit with an uncertain departure reply appears in local travel journals. The dashboard reports confirmation separately from subsequent refreshes. If no eligible hosts appear, check the destination’s heartbeat, hosting setting, capacity and household permissions. The directory cannot reveal private destinations. The familiar’s designated home must be enrolled with its own household before departure.


## Familiar home

Open a resident’s inspector and expand **Familiar home** to see its permanent home, current host, and Travel Hub enrollment. Select a reachable trusted host and explicitly confirm **Set and reserve home** to change the permanent assignment. If the previous host is offline, its old reservation is retained and can be released when it reconnects.

For a single visit from an enrolled current host, choose **Use this host as the temporary return home for this visit**. The trip uses that already-enrolled host for return and recall, including waiting in hub custody if it goes offline. The familiar’s permanent home stays in its encrypted checkpoint. Upgrade the receiving or recovery host to v0.4.8.1 before retrieving a temporary-home trip. Earlier builds reject a mismatch between the permanent home in the checkpoint and the trip’s return address.

## v0.4.9 Travel Hub verification

The published v0.4.8.2 tag reproduced both “Failed to fetch” messages in Chromium. After an enrolled runtime restarted, its loopback port changed while the dashboard tab retained the old origin and the previous heartbeat display. Both failures came from dashboard requests to the old local address. The public portal returned HTTP 200 and protocol 1 readiness over verified HTTPS during the investigation. That probe checked connectivity from the test environment.

The automated checks exercise a local runtime restart with the same browser tab, a disposable HTTPS portal outage, automatic recovery, historical heartbeat display, HTTP 429, atomic settings, and normal departure and return. A TLS fixture also checks that malformed poll responses preserve guest custody and that a pending departure cannot block an unrelated guest lease renewal.

Successful returns clear Recall pending as soon as the receiving host has confirmed the applicable custody receipt. If the hub commits the return while acknowledgement is in flight, the interface shows Return pending host confirmation until that last receipt is confirmed. The fix keeps the existing durable return journal and retry rules.

Physical verification on the reported Windows HP installation is pending. With the Travel Hub panel open, restart the runtime and confirm the same tab recovers. Then briefly interrupt internet connectivity while leaving the runtime up. Confirm that the panel keeps the historical heartbeat, reports the portal failure and next automatic sync, and recovers after the network returns.
