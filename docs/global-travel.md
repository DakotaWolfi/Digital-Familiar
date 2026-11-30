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

Check **Global Travel Hub** for enrollment, last connection, journal count, checkpoint revision and guest activity. Destination availability requires a recent heartbeat, capacity and the household’s permission. Recovery can fail safely if an alternate shares the same portal account but lacks the household’s private state. Pair hosts locally before enrolling. Credentials and checkpoint contents are excluded from exported host diagnostics.

[Protocol and deployment](https://github.com/DakotaWolfi/Digital-Familiar/tree/travel-portal/docs) · [Upgrade guide](upgrade.md)
