# Neighbours & Accessories

## Set up a desktop habitat

On Windows, open **Companion options → Desktop monitor habitat**. Primary monitor is the default on a new installation. Earlier installations keep all-monitor roaming until you choose a different mode. Choose one monitor, several monitors, all monitors, or the pen. You can also restrict each familiar within that host-wide selection. **Identify monitors** briefly displays the numbers from the dashboard on the physical displays.

The native overlay uses physical desktop coordinates and each monitor's usable work area. Adjacent monitors need enough shared edge for the sprite to cross. A destination across an unusable gap waits on the current monitor. When a monitor is removed or excluded, the overlay projects the familiar or object into an allowed work area and preserves the saved preferred display where possible. A display interface ID is used where Windows supplies it. The older display name is accepted as an alias for saved placements.

## Visit a neighbour

Open the resident's den from **Virtual workspace → Look inside**, or double-click its exterior on Windows. Set **Visitor permissions** to **Local visitors**. Select a familiar and click **Walk over for a visit** to watch it approach. Choose an optional possession to carry on the visit. It remains the visitor’s property and returns to its original storage or is put down outside when the visitor leaves. In a house where the visitor has storage access, **Store carried item here** puts that same object away. Familiars also sometimes initiate a visit on their own when an eligible resident is inside. Admission checks occupancy and permission again upon arrival.

To deliver a cookie, place it and store it in the giver’s house. In the giver’s workspace, select the cookie and the other resident, then choose **Offer gift**. The giver retrieves and carries that object. The recipient can accept the gift while both familiars are inside. Acceptance preserves the object’s UUID and transfers just that item. If storage is available, the gift goes into the recipient’s house. Use the house inventory to select it and choose **Eat selected object** with the recipient selected. Ordinary local visitors can eat explicitly shared food while inside. Private goods remain protected.

Hover or tap an icon inside the house to show its details, or choose the item with the keyboard in **Stored possessions**. **Call outside** uses the house’s current coordinates and finds space around the entrance. Moving the house while it is occupied changes the eventual exit point.

## Craft together

Build a workbench. In the finished workshop, choose a familiar and allow access from the workshop controls. Select a blueprint and start it at that workbench. Use **Invite helper** on the project to nominate a collaborator who has workbench access. Supply the required materials. When each familiar owns one of the required components, each can carry and contribute its own. The workshop history records each material used and the crafter. The finished object uses that project’s UUID and goes into workshop storage when room is available. With full storage, it can be finished outside only if the loose-object limits allow it.

## Collect permitted image fragments

In **Virtual workspace → Autonomous pixel collection**, select image or wallpaper as the source. Choose a file, grant sampling permission, save the settings and check **Refresh collection diagnostics**. Windows also offers **Use current wallpaper** for supported image files. The selected size must match the approved patches. Physical wallpaper retrieval supports readable PNG and JPEG files. Use the chooser for other browser-supported image formats or unsupported wallpaper providers.

The diagnostics show source availability, unused matching patches, last sampling attempt, last success and the current status. **Request pixel collection** uses the same approach, inspection, collection and carry workflow as the autonomous scheduler. A fragment remains host-local unless explicitly authorised for portable personal inventory. Procedural textures are a separate source. Live application sampling stays disabled.

## Outfit a familiar

In **Familiar settings → Appearance editor**, choose a collar style, tag, and colours with the colour pickers or hexadecimal fields. The preview cycles through walking, interaction and sleeping. Save the appearance. Collars move with the familiar and are optional for all four species.

## Reproduce the scenario

Run `go test -v -run 'TestNeighboursDemonstration|TestCollarSurvivesAuthenticatedMigration' ./internal/familiar` and `go test -v -run 'TestHabitatPrimary|TestSocialMotion|TestHouseExitAndCollar' ./internal/front`. The fixtures create synthetic residents and a sample colour fragment. They verify visitor admission, retrieval, gift identity, food consumption, exiting after relocation, two workshop contributors, image collection into a house, restart persistence and authenticated migration. For the rendered controls, run `scripts/dashboard-smoke.py` with a local demo build and Chromium.
