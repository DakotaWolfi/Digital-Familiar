# A Living Little World

## Keep the desktop clear

Open **Virtual workspace → Desktop cleanup** or **Desktop cleanup** from the Windows tray. Pick the category, preview the eligible and protected counts, and confirm the action. The backend checks that the candidate list still matches the preview. Region cleanup covers a 250-by-250 area in the normalized world starting at the workspace coordinates. Store useful objects to send eligible loose items to a nearby compatible house with room.

Hiding keeps everything in its current state. Storing moves an object into bounded storage. Recycling retires an ordinary loose object without material output, which avoids a generation loop. Permanent deletion requires confirmation. Locked objects, valuables, favourite items, personal possessions, active construction inputs and reserved objects are omitted from bulk deletion. Automatic age-based cleanup is optional. Existing worlds keep their contents when a limit is reduced.

Defaults allow 25 loose objects, 8 food objects, 6 toys and 12 loose fragments. Each house starts with 40 storage slots. Existing total world and personal inventory limits also apply.

## Live in a house

Double-click a completed house sprite on Windows, or select it from the workspace and choose **Look inside**. The same link works while its desktop sprite is hidden. The interior shows the authoritative inventory, occupants and recent activities. Items in storage are excluded from the external desktop. Install an item at chosen interior coordinates to use it as furniture or decoration. A visitor needs local visitor permission or shared ownership. Use **Call outside** to return an occupant to the desktop.

A familiar with a finished house can reserve a loose object, walk to it, carry it home and store it. Only portable personal inventory travels during migration. The virtual house and its inventory belong to the physical host and have their own UUID independently of the familiar's designated home host. Before removing a populated house, confirm moving contents to another compatible house, moving them to personal inventory, or deleting them. A separate private download is available from the interior.

## Trade, play and discover

With a local recipient selected in the workspace, select a loose or household item the familiar can use and choose **Carry gift to helper**. The giver reserves and carries the object, and the recipient can accept or decline. An interrupted or declined offer releases the reservation and returns the item to its original house if it came from one. Accepting transfers the same object ID and can put the item in the recipient's house. Bounded autonomous invitations can initiate fetch or gifts when residents have enough energy and the right objects are available.

v0.4.0 allowed manual image imports and had a procedural discovery branch that was normally reachable only when existing construction needed pixel material. v0.4.1 has a dedicated collection activity. A familiar walks to an eligible patch, inspects it, and creates a small persistent object. If a house has room it carries the fragment home. Choose procedural textures, explicitly select an image, or select a wallpaper file. On Windows, **Use current wallpaper** asks for consent and reads a few small patches from the wallpaper image file currently identified by Windows. Live application content remains outside this workflow. Windows Graphics Capture can use a system picker and capture indicator, but a picked window can still change to sensitive content over time. Live capture is disabled because this version cannot continuously enforce the requested application exclusions. [Windows capture API](https://learn.microsoft.com/en-us/windows/apps/develop/media-authoring-processing/screen-capture)

## Dialogue

The familiar's speech language is sent as a high-priority instruction in every conversational provider, independently of the dashboard language. **Mind and personality → Inference diagnostics** tests English or German through the familiar's actual provider path. It shows the selected route, model, latency, last success or failure, offline fallback and the language instruction alone. Enable **Retry a language mismatch once** in Inference settings to apply the lightweight language check and retry within the existing request deadline. Model quality depends on the installed model. This feature leaves LM Studio's global configuration alone.

## Reproduce the world

Run the focused runtime tests with `go test -v ./internal/familiar -run 'Test(ThreeResidentLivingWorld|LooseCategoryLimits|HouseTidying|CarriedGift|AutonomousSourcePixel|GermanPriority)'`. The fixture runs real persisted world operations. For a native GUI walkthrough, open a Windows dashboard with three test familiars, build a den, choose **Dig here** or wait for an exploring resident, and follow its carry path. Double-click the house, retrieve a stored ball, invite another resident to fetch, and accept a carried gift from the recipient's workspace. From the tray load a wallpaper with permission, use the language test with a configured model, drag a familiar, a component and a house, and apply a cleanup preview. Reopen the runtime and inspect the same house. The hosted GUI fixture covers the native pickup, drag, pen and click-through paths. Individual house access and gift controls use the dashboard on all platforms.
