# Upgrade an inhabited household

## Upgrading from v0.4.10 to v0.4.10.1

On Windows and Linux, use **About → Check for updates** or replace the binaries with the verified package while the runtime is stopped. Keep the existing private state directory and updater backup. Android users can install the APK over the existing installation using the same package ID and permanent signing key. The regular and side-by-side APKs keep their own package IDs.

Building and shelf counts may decrease as compatible items share storage. Every possession keeps its item ID, owner, container, deliberate split and provenance. The optional **Show automatically stored items** view changes how the floor plan displays existing objects. Travel Hub uses its existing protocol and storage. [Verification and screenshots](inventory-polish/README.md)

## Upgrading from v0.4.9 to v0.4.10

Keep the same private state directory and updater backup on Windows and Linux. Older building storage and artwork are migrated with their item IDs and owners intact. Android users can install the corresponding APK over the existing installation using the same package ID and permanent signing key. Travel Hub uses its existing protocol and storage.

On PT35, the first upgrade may require a manual executable replacement because v0.4.9 starts the update handoff and expects the default `familiar.service` unit. If the in-app update cannot use your custom systemd user service, verify the Linux ZIP against `SHA256SUMS`, stop the current runtime safely, make a private backup, replace its installed `familiar` binary with the ARM64 binary, and restart the same user service with its existing configuration and state path. The original symptom remains unconfirmed on physical PT35 hardware. [Verification and physical checks](inventory-verification/README.md)

## Upgrading from v0.4.8.2 to v0.4.9

Keep the existing private state directory when updating Windows or Linux. On Android install the matching package with the same permanent signer. The release reuses existing enrollment, settings, familiar state and travel journals with the current portal schema. Existing installations with no graphics preference start in Classic. Choose Illustrated Eco or Full in Display and language. [Travel Hub verification](global-travel.md#v049-travel-hub-verification)

## Upgrading from v0.4.8.1 to v0.4.8.2

On Windows and Linux use **About → Check for updates**, or stop the runtime before manually replacing its binaries and keep its existing private state directory. Keep the updater’s backup. Android users can install the v0.4.8.2 APK over v0.4.8.1 using the same package ID and permanent signing key. Keep the living and side-by-side APKs matched to their installed package IDs. The update requires no reset, recreation of familiar identities, or Travel Hub database change. Finish active approaches before restarting where practical. Existing travel custody and pending receipts remain durable. [Android signing](android-signing.md)

If construction is waiting, open **Virtual workspace → Object accounting** and inspect the project. Retain the current size settings for the first run. Stored possessions no longer reduce loose capacity. A disabled material category, paused world, disabled discovery or disabled carrying can block some autonomous work. [Verification and troubleshooting](verification-v0482.md)

## v0.4.8

Finish active journeys before updating the Travel Hub and participating hosts when practical. Keep existing private runtime directories. This release adds optional visitor fields to the existing state and protocol. Update Android in place with the matching permanent signer and package ID from v0.4.7.2. For an older installation with a different signer, use the encrypted checkpoint recovery steps below.

Portal administrators apply the additive visitor migration on the Travel Hub. Without its receipt store, ordinary travel and local visitor rendering work, and persistent visitor collections and gifts remain unavailable. For a trip with new visitor receipts, its home or recovery host must run v0.4.8 or later and publish a heartbeat first. The portal keeps those trips in custody until a compatible host retrieves them.

## v0.4.7.2

On Windows and Linux, use the v0.4.7.1 updater or install over the same state directory. Complete outstanding handovers first. A normal update preserves the host ID, familiar IDs, houses, inventories, memories and travel settings.

Android releases now use the permanent owner signer. Compare the installed and published fingerprints. APKs signed with the same permanent key can update in place. For a previous fallback-signed app, evacuate residents to a verified paired host, settle transfers and export an encrypted empty-host checkpoint. Keep the checkpoint and password separately. If the alternate package ID is free, install the permanent release under that ID beside the old app. If both IDs are occupied, replace only an empty installation after confirming its stored data is backed up. Force-stop the source app before importing the checkpoint, restart the receiver and activate with a reachable paired witness. Confirm the restored host ID before returning residents or resuming Travel Hub activity. Leave the old copy stopped after activation. Use the same APK package ID and permanent key for future in-place upgrades.

[Encrypted host identity recovery](embedded-habitats.md#back-up-or-recover-an-android-identity) · [Android signing](android-signing.md)

## v0.4.7.1

The updater shipped in v0.4.7 only recognises three-part versions. Install the hotfix once from the [release downloads](https://github.com/DakotaWolfi/Digital-Familiar/releases/tag/v0.4.7.1). Future checks on v0.4.7.1 recognise both three- and four-part versions.

- **Windows**. Extract the full Windows ZIP to a new folder and open its `Familiar.exe`. Accept the existing-host upgrade prompt. Keep your existing state directory.
- **Linux**. Settle transfers, evacuate using the persist policy, stop the old service and replace its executable with the correct architecture. Restart it with the same state directory and service parameters.
- **Android**. The public v0.4.7 and v0.4.7.1 signers differ. Keep the existing app installed by choosing the optional side-by-side APK and restoring the private identity. Use the steps below before activating the new copy. Privately signed installations can use the standard in-place procedure when the signer matches.

For Android side-by-side migration, send residents to a paired witness, settle transfers and release any home reservations required by the empty-host backup. Export the old phone's **Encrypted identity backup** and retain its password. Install **Digital Familiar (Hotfix)** without uninstalling the old app. Force-stop v0.4.7, import the checkpoint into the fresh Hotfix app before enrolling it, restart the Hotfix app and activate it with your paired witness online. Verify the restored host ID, houses and settings before returning residents. Keep the old app stopped while the restored copy is active. The alternate APK uses the separate `ch.collarpet.familiar.living.hotfix` package and future replacements for it use separate packages or another checkpoint.

[Hotfix verification](verification-v0471.md) · [Encrypted identity recovery](embedded-habitats.md#back-up-or-recover-an-android-identity)

## v0.4.7

Keep the existing state directory on Windows or Linux. Update the home and participating hosts before starting Global Travel. Ordinary local migration remains available on mixed v0.4.6 and v0.4.7 installations. Settle external trips and local journals before a downgrade or private host backup. The public Android signer changed from v0.4.6, so the public APK requires replacement. Evacuate all residents to a trusted host, settle transfers and export the v0.4.6 encrypted empty-host checkpoint before uninstalling. Restore it in the fresh app before enrollment to retain the original phone identity and local world. Keep the original app until the checkpoint and the required paired recovery witness are available. [Global Travel guide](global-travel.md)

## v0.4.6

Keep the existing private state directory when upgrading Windows or Linux. A protocol v1 peer running v0.4.5 can still transfer a familiar manually. Upgrade paired devices before relying on retirement checks, identity recovery or leisure travel. Existing names, identities, projects and explicitly saved permission values remain valid.

The public v0.4.6 Android certificate differs from v0.4.5. Before replacing v0.4.5, transfer every resident to a reachable trusted device, settle every transfer, and verify that the old Android runtime is empty. Reassign any home reservations on the old installation. Replace the empty app, pair the fresh host, and move residents back. Set the new Android identity as their home if you want that assignment. The encrypted checkpoint feature is available starting with v0.4.6. For future replacements, export the checkpoint after evacuation if you need to preserve the phone’s identity and local world. The recovery procedure describes how to reactivate it. [Recovery and hardware guide](embedded-habitats.md) · [Public signer verification](verification-v046.md#hosted-and-published-release-checks)

Houses, projects and other Android host-local data stay in the old app’s private storage when a resident migrates. Uninstalling removes that storage. If you need to retain the v0.4.5 phone’s local world or fingerprint, keep the old app installed and use v0.4.6 on another device.

## v0.4.5

Use **About → Check for updates** or replace the binary while retaining the same private runtime directory. Install on the host where the familiars reside, then upgrade other paired hosts before enabling autonomous expeditions. Manual authenticated migration uses protocol version 1 and remains available with v0.4.4 peers. Automatic trips require v0.4.5 at both ends. Existing objects keep their UUIDs and placement. Legacy interior improvements start with 75% build quality and their recorded condition, or 100% condition where no wear had been recorded. The upgrade adds optional fields to the existing private store. Keep the checkpoint taken by the updater or stop the runtime and copy the private directory before a manual replacement.

The public Android v0.4.5 APK has a different signing certificate from the public v0.4.4 APK. Before replacing a v0.4.4 public Android installation, migrate all residents to a verified paired host, settle every transfer, and verify the old app is empty. Pair the replacement app before bringing residents back. [Android signing and safe replacement](android-signing.md)

## v0.4.4

Use **About → Check for updates** or replace the binary while retaining the same private runtime directory. New learned preferences use the existing per-familiar state and leave its identity and possessions intact. On Sway, run `familiar companion --show --backend wayland` from the desktop session. The public Android v0.4.4 certificate differs from the v0.4.3 certificate. Move residents to a trusted paired host and settle pending migrations before replacing the empty phone app. Pair the fresh installation before moving residents back. [Android signing and safe replacement](android-signing.md)

## v0.4.3

Use **About → Check for updates** on the v0.4.2 host or replace the executable while keeping the same private runtime directory. Finish pending migrations before upgrading and keep the updater’s private checkpoint. Existing houses begin at level 1 in good condition. Existing installed objects keep their coordinates, and other stored possessions can be placed in the new interior editor. Structural condition and interior coordinates are host-local. The migration protocol remains unchanged.

The public v0.4.3 Android APK uses a different certificate from the public v0.4.2 APK. Keep the existing app until its residents are active on a trusted paired host and all transfers have settled. Replace the empty installation, pair the fresh phone and move the residents back. [Android signing and safe replacement](android-signing.md)

## v0.4.2

Open **About → Check for updates** on the v0.4.1 authoritative host before configuring the new features. Let existing ownership transfers settle, keep the same private state directory, and retain the verified updater’s private backup. Additive fields preserve existing familiar IDs, memories, houses, inventories and ownership records. Existing installations keep all-monitor roaming until you save a new Desktop Habitat. New installations start on the primary monitor. The peer protocol stays at version 1.

**Android Living.** The public v0.4.2 signer differs from the v0.4.1 signer. Keep the existing Android app until all residents are safely on a trusted paired host and transfers have settled. Replace the empty app and pair the fresh phone before returning the residents. [Android signing and safe replacement](android-signing.md)

## v0.4.1

Open **About → Check for updates** from v0.4.0 and keep the existing private runtime directory. Existing completed dens, shelters, nests, workshops and sleeping corners can open an interior immediately. Additive settings and house data require no format conversion. Use the existing verified updater for its private checkpoint, and keep a private data backup before manual replacement. A world over the new category limits keeps its existing objects. Review **Virtual workspace → Desktop cleanup** and adjust limits or confirm cleanup. The Android package ID remains the same. Compare APK signing fingerprints before replacing a populated Android installation.

## v0.4.0

Open **About → Check for updates** from v0.3.1. Keep the same private runtime directory. New minds use existing portable preferences, and there is no irreversible database conversion. For a household with mixed versions, upgrade the authoritative host before configuring a new feature. The previous runtime can preserve opaque familiar preferences through migration, but it cannot use new world features. Android users should compare the release APK certificates before attempting an in-place upgrade.

## v0.3.1

Select **About → Check for updates** from v0.3.0 and confirm the verified update. You can also start the new Windows executable from the full ZIP. Familiar identities, construction and inventories stay in your existing state directory. The Android APK's certificate fingerprint is shown on its release page. Before replacing a differently signed installation, [move residents to a trusted host](android-signing.md).

## v0.3.0

On v0.2.1, open **About → Check for updates**, download the verified package and confirm installation. If installing manually on Windows, extract the full ZIP and open Familiar.exe. The existing background host is detected and its state is backed up before the replacement takes over. Linux also supports the ordinary user service or a restart with the new executable at the original path. Keep your existing state directory.

The new world fields are additive. Existing object UUIDs and positions, wolf colours and migration records are unchanged. Keep the old backup private. Run the newer version on any host where you have built structures. Personal inventory uses the existing migration protocol, and older hosts can forward it.

If the Android signer differs, leave your existing app installed while you migrate each resident to a trusted host. See [Android signing](android-signing.md) before replacing it.

## v0.2.1

On Windows, extract the verified ZIP into a new folder and open the new Familiar.exe. It detects older v0.1 and v0.2.0 background hosts and offers the included upgrade automatically. The application runs its embedded helper under the normal PowerShell policy so a downloaded standalone script does not need to be launched manually. Managed PowerShell policy still applies. After stopping the old host, it saves a private backup of the exact state before opening it in the new version. Close the old tray interface first. The previous state directory is reused. On Linux stop the old daemon after a safe persistence report and replace its executable at the original path. For the next release use **About → Check for updates** to download and verify packages in the application.

For an existing v0.2.0 **Living** installation, follow [Android signing and migration](android-signing.md). Keep every resident authoritative on a reachable trusted device before replacing a differently signed app. The original v0.1 Android app can still remain installed beside Living.

Existing v0.2.0 named appearances continue to render. Custom colours travel through v0.2.0 peers and become visible when the familiar returns to v0.2.1. Use v0.2.1 on all hosts when deleting familiars. An older peer does not recognise signed deletion markers.

## v0.1 household recovery

Start with the computer that holds your familiars. Keep both devices powered and leave the old Android application installed. A new installation on a second device can join an existing household. Creating a new household or a new familiar is unnecessary for this upgrade.

## Windows with three current residents

1. In the old dashboard, record the three resident names and their current host. The local `status` command also gives their IDs and ownership epochs. Keep that information private. Let any in-progress transfer finish, or run **Recover transfers**.
2. Verify the release ZIP against `SHA256SUMS` and extract it to a new folder under your account. The Windows package includes `Familiar.exe`, `familiar-cli.exe` and `Upgrade-Familiar.ps1`. Keep the old program folder until you have verified your new dashboard.
3. Close the old desktop **interface** from its tray. The background host can keep running. In the new folder run the command below, or open the new `Familiar.exe` and accept its upgrade prompt. For a custom state directory add `-StateDir 'D:\path to your existing host'`. Windows may mark files downloaded from the Internet. If Windows blocks the script, verify the ZIP checksum first, unblock that ZIP in **Properties**, and extract it again.

```powershell
powershell.exe -NoProfile -ExecutionPolicy RemoteSigned -File .\Upgrade-Familiar.ps1
```

This command applies the script policy to the upgrade process only. A managed computer still follows its Group Policy. [PowerShell execution policy scopes](https://learn.microsoft.com/powershell/module/microsoft.powershell.core/about/about_execution_policies?view=powershell-5.1)

4. The helper contacts the private loopback endpoint, persists the residents, checks the shutdown journal, identifies the old listener process, then opens the same per-user directory with the new runtime. It compares the permanent host identity and every resident ID/epoch. A successful upgrade of a three-resident installation prints **Living host is running with 3 local residents**. If Windows startup was enabled from the old folder, select **Enable startup** in the new tray menu to point the entry at the new executable.
5. Open **Dashboard → Network diagnostics** and check the three residents before attempting the return trip. Stored desktop preferences survive. Clear **Companion options → Click through** to enable sprite input on an installation where full passthrough was previously saved.

The ordinary Windows host uses TCP 47440 and `%LOCALAPPDATA%\DigitalFamiliar`. Administrators running a custom service or nondefault bind port should use its existing service manager, arguments and state directory when replacing the executable. There is no need to run the application as an administrator.

## Bring the stranded phone-born familiar back

With the original Android application open on the same Wi-Fi, refresh its dashboard to initiate an authenticated connection to Windows. In the upgraded Windows dashboard select its paired host in **Network diagnostics**, enter the phone's Wi-Fi IP and original port, then **Test direct connection**. Open that familiar and use **Return Home**. Check that Android shows the original name and memories as a *local resident* and Windows still has the other two residents.

If Windows cannot reach the old listener, leave the familiar on Windows and install **Digital Familiar Living** alongside the original. Open it, allow its host notification and pair the **new, empty** app with Windows using a fresh invitation. The two v0.2 hosts can route familiar requests over the phone's authenticated outbound connection. Select **Migrate** to the new Android host. **Return Home** still targets the original home UUID. Set the new phone installation as home only if that is the home you want.

## Android signing and private storage

The v0.1.0 public APK was signed with a runner-generated key. Its private signing key was unavailable for this release. Android requires signer continuity for a same-package update. The v0.2 public package is `ch.collarpet.familiar.living`. The old app, its pairing, home identity and resident data stay in their original sandbox. The two apps can run together. Living listens on 47442 when it detects the original package, and 47440 on a clean install. Check **Network diagnostics** for the actual port. [Android app signing](https://developer.android.com/studio/publish/app-signing)

A new Android host gets its own UUID and is paired once. A resident moves between installations through authenticated migration carrying its existing identity, memories and history. Keep the original application installed as long as it owns residents, outstanding transfers or home reservations. An organization that owns the original signing key can build a same-package update with `FAMILIAR_APPLICATION_ID=ch.collarpet.familiar`, `FAMILIAR_KEYSTORE`, `FAMILIAR_KEY_ALIAS` and `FAMILIAR_KEYPASS`. Use the same Android account/profile for in-place updates.

Starting with v0.4.7.2, release CI requires the owner keystore, password and alias from the repository's Actions secrets. See [Android release signing](android-signing.md) for setup and fingerprint verification.

## Linux, PT35 and Collar Pet

Run `familiar evacuate --value persist` and confirm `SafeShutdown`. For a user service, stop `familiar.service`, replace the matching executable, and start that same service. For a foreground host, stop its process after persistence and run the new binary with the previous `--dir` and `serve` arguments. Inspect `familiar status` before returning a resident. Upgrade the remaining hosts in any order once Windows and the phone have a working route.

## Format and recovery

The peer protocol remains version 1. The first v0.2 open of an existing store validates the old file and makes a byte-for-byte private `host.pre-v020.json` backup before marking storage edition 2. It retains the host and household keys, reservations, peers, familiar records and transaction journals. The living state uses an opaque entry in the existing per-familiar preferences map. It travels intact through a v0.1 host. Virtual objects belong to the host where they are placed.

A v0.1 host supports the original transfer and Return Home APIs. Both ends need v0.2 for the authenticated return path. The new inspection and interaction actions work where the resident runs v0.2. Use the original active state directory for recovery. Restoring a historical snapshot to a second running host can resurrect an obsolete ownership decision. Keep private backups offline and inspect pending transfers on the current authority before any manual restoration.
