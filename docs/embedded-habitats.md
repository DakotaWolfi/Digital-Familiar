# Host management and embedded habitats

## Correct a host’s display label

Open **Trusted host management** on the device itself. The first line shows its permanent fingerprint, platform, OS hostname, detected board, and advertised address. The name, hosting role, and habitat are editable separately. Save changes without re-pairing. Paired hosts refresh their cached labels after an authenticated connection. An offline device retains its last verified label.

For PT35, choose **PT35** as the habitat and **Portable** as the role. For Collar Pet, choose **Collar Pet** as the habitat and **Collar** as the role. On new Linux installations, identified boards and corresponding hostname hints can set an initial label. A common CPU architecture alone never changes a device’s role. Existing settings stay in place. Check the service unit for old explicit `serve --name` and `--role` overrides if a correction reverts on restart.

## Retire or replace a device

1. Bring the installation online and migrate its residents to a trusted device.
2. Complete the transfer acknowledgements. Reassign established home reservations and wait for any visitors to return.
3. In **Trusted host management**, use **Retire this host**. The target confirms it is empty and quiescent, stops admissions and signs a durable retirement proof. Updated paired hosts reconcile that proof on their next authenticated refresh.
4. Before uninstalling a device that will be offline, save its signed retirement proof on the device. Import the saved proof from another updated household host. A replacement can then be invited with its own fingerprint. Assign it as a home explicitly where needed.

For a legacy installation you already evacuated and permanently stopped, use **Remove retired offline host**. This requires explicit owner confirmation and checks saved resident and transfer evidence. Unresolved evidence blocks removal. A signed proof from the old installation is stronger because an unreachable host cannot confirm its own current state. The offline action revokes network trust and leaves the old installation’s files alone. Protocol v1 manual transfers remain available with v0.4.5 peers. Upgrade household members before relying on retirement propagation. A retirement denies the retired fingerprint on updated peers. A compromised household credential requires re-establishing trust with fresh credentials.

## Back up or recover an Android identity

Use a strong, separate password. Under **Encrypted identity backup**, export an empty-host checkpoint after evacuating residents, moving reservations and settling transfers. Houses, inventories, pairing and the cryptographic identity are included. Android opens the system document picker for the encrypted file. Keep the password separately.

Stop the original installation before restoring. In the fresh empty app, import the encrypted file and restart the Android foreground host. An Android Settings **Force stop**, followed by opening Digital Familiar again, restarts it. Restored identities start with admission held until the owner chooses **Activate identity after recovery**. A paired v0.4.6 witness must be reachable when the backup contains peers. The runtime checks known addresses for the original copy before release. A retired fingerprint cannot be restored into the paired household.

If two running installations present the same key on different reachable endpoints, the observer verifies the older endpoint before quarantining the identity. Keep the installation with the authoritative state, stop the duplicate, and settle any ownership records before recovering. The recovery control checks known endpoints again. Restart observing runtimes after stopping the other copy to clear their connection quarantine. The same-address checks and offline cases depend on the owner stopping the other installation. A backup is a quiescent checkpoint. An older copy of a populated host must never be used to recreate resident ownership.

## Open the PT35 habitat

Install the executable as `familiar` and add **Familiar Habitat** as an application entry in the custom launcher. Point the entry to the same state directory as your running background host.

```sh
familiar --dir /path/to/private/host habitat --mode pt35
```

The Linux ZIP includes a freedesktop entry under `packaging/launcher/`. For launchers with an explicit command instead, use the command above. The dedicated view opens in its own local browser page and uses keyboard-friendly resident and building selectors. It can coexist with a 640 × 480 launcher and requires no overlay. A custom browser can be supplied with `--browser`. The status-only service continues headlessly.

```sh
familiar --dir /path/to/private/host habitat --mode epaper
familiar --dir /path/to/private/host habitat --frame /path/to/habitat.png --interval 30s
```

The e-paper view refreshes snapshots once every 30 seconds. The frame command writes a monochrome PNG and updates it only when the rendered content changes. Omit the interval for a single frame. A device-specific display driver can consume the PNG. The physical panel, rotation, calibration and driver remain to be verified.

## Homes and leisure visits

Residential houses, workshops, warehouses, cafés, galleries and playgrounds have distinct silhouettes. Each type has three variants. A new house chooses a variant influenced by personality and local variety. Legacy houses use a stable fallback from the building UUID. The inspector shows the owner and type and preserves an explicit custom name. Building names made from the owner’s name follow familiar renames.

New homes allow friends to visit, and local residents can help maintain them. Visit and repair access leave storage rules in place. A saved owner-only visitor policy remains restrictive. Older runtime state sometimes persisted the implicit owner-only default into the same field as an explicit choice. These identical legacy values remain owner-only until the owner chooses **Friends can visit**. Explicit maintenance settings are preserved. A house using the default maintenance setting admits local repair help.

Tier progression uses existing materials, reservation and improvement workflows. Tiers increase storage and occupancy as before. They also add bounded rest recovery and decor capacity, with workshop access at tier three. Next-tier materials and benefits appear in the inspector. Virtual buildings leave hardware privileges and host migration capacity alone.

Social and exploratory trips are opt-in for both the departure host and familiar. A destination must allow visitors and leisure. A social visit requires a mutually trusted friend at the destination. Opportunities are checked in half-hour windows with personality-dependent odds. Arrived leisure visitors retain a timed return route and a minimum three-hour departure cooldown. Hosts retain at least one resident when a spontaneous visitor leaves.

## Experimental Printstation adapter

A Printstation can host familiars independently of printing. Run the ordinary Linux host, assign the **FMI Printstation** habitat, and pair it normally. Test migration and the e-paper status frame first.

Novelty printing defaults to disabled in Digital Familiar and in the optional station extension. The Linux ZIP ships `packaging/printstation/familiar_station.py`. It extends the local FMI Printstation v0.8.4 `StationCore`; the installed Printstation checkout supplies that runtime. Use the service's existing user and arguments so existing print and report service permissions are retained. After checking compatibility, replace only its Python entry point with the adapter wrapper and set `PYTHONPATH` to the installed Printstation directory. Set `FMI_ENABLE_FAMILIAR_NOVELTY=1` only for an approved acceptance test. Keep the existing Unix socket owner and permissions.

In **Experimental FMI Printstation**, set the socket path, quota and cooldown, choose a manual test, and check diagnostics. The **Allow autonomous novelty jobs** setting remains off until the owner explicitly enables it. Each resident also needs print permission. The adapter admits fixed postcard, certificate, note, portrait, and small monochrome mosaic templates. Private memories, captured screen content, raw printer commands, and safety-report payloads are outside this interface. A waiting souvenir is discarded for a report. A report received during an already-spooling souvenir goes first when the printer is available. Professional mode and active test drafts block souvenir admission. A durable ledger prevents repeat prints after retries or restart. An acknowledgement means the station accepted the job.

Arrivals and completed projects can trigger postcards and certificates. Receiving a gift can trigger a template note. Shared play, exploration and quiet company can trigger a symbolic group portrait when artwork and both residents have permission. Mosaics use eligible locally owned pixel fragments.

## Hardware acceptance checklist

- Confirm PT35 and Collar Pet show distinct fingerprints, boards and labels while both are online. Rename PT35, restart it and confirm every peer sees the correction without changes to residents or inventory.
- Open the PT35 launcher entry at 640 × 480 using the physical keyboard. Pet a resident, inspect a building, return to the launcher and check that its existing controls still work.
- Test two-way migration among portable hosts and the desktop with a disposable familiar. Repeat after Wi-Fi changes. Exercise a safe return and verify a single authoritative copy.
- On a spare Android installation, exercise export/import with the Android document picker, a wrong password, a stopped original, and a reachable witness. Check the installed and published signing certificates before upgrading the primary phone.
- Preview the monochrome PNG on a simulated or spare e-paper display. Verify readability, orientation, refresh interval and recovery after a power cycle.
- Keep novelty off during live electrical safety work. On an idle Printstation and spare paper, check the adapter's ready state and request one marked test receipt. Queue a simulated safety report ahead of a waiting novelty job. Verify print priority, paper quota, restart deduplication, a disconnected Epson, and professional mode before enabling autonomous novelty.

[Android signing and upgrade instructions](android-signing.md) · [Verification and limitations](verification-v046.md)
