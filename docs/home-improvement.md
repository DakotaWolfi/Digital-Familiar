# Home Improvement

## Inspect and arrange a house

Double-click a house on the Windows desktop, or select it in **Virtual workspace → Look inside**. The page shows its owner, condition, level, comfort, current occupants and storage. Desktop coordinates and the house ID are in **Manage house → Technical details**.

Hover over a possession for a quick description. Click or tap it to pin its details beside the floor plan. The inventory selector provides keyboard access to every stored item, including items in a chest. Selected details survive dashboard refreshes.

Drag a possession to any room to move it. Turn on **Snap to grid** to align placements. Use **Layout size → Large** for more room. Open **Item actions** with a right click, Shift+F10 or its button. The same menu supports moving an item without dragging, placing it in a shelf or chest, labelling it, marking it as a favourite, locking its position and retrieving it. Use **Give to familiar** with a recipient selected under **Current occupants**. This puts the possession in personal inventory, subject to ownership, privacy and inventory limits. Empty a chest before retrieving or recycling it.

Familiars occasionally arrange their own unplaced items. A position you choose or lock is protected. A portrait only appears in a house when the host records that familiar as an occupant. The room and pose reflect its current activity.

## Maintain and expand

At normal speed, the exterior wears over active simulation time. Entry and use contribute to wear on the entrance, floor and equipment. Reinforced houses wear more slowly. Houses remain usable at the configured minimum. Condition has no effect on resident identity, memories or safety, and household possessions are preserved.

In **Maintenance and improvements**, review the condition of each part and its requirements. The setting applies to houses on the current host. Degradation can be disabled, and may start at good condition for an existing house. A familiar can notice wear and start a repair by itself. Use **Request project** to start one manually, or invite a local neighbour to help if the household permits them.

Familiars carry actual materials to the project. Deposited objects are reserved until the work finishes. A cancelled project releases the objects for retrieval. Supplies must be accessible to the familiar. A house can have one ongoing improvement at a time.

A house can grow from level 1 to level 4. Expansions increase storage and occupancy capacity and improve durability. Furnishing improvements add shelves, bedding, a workshop area or lighting and may create a usable item when storage is available. An installed workshop or level 3 residence can use existing electronics blueprints. The house keeps its existing UUID, ownership, furniture, occupants and history. The existing placement action can be used to hang approved image fragments in the gallery.

## Theme

Choose **Follow system**, **Light** or **Dark** from the dashboard header. The setting applies across the dashboard, familiar editor, virtual workspace and house pages. It is saved in the dashboard's browser storage and shared by tabs on that host.

## Reproduce the demonstration

1. Create three synthetic familiars named Aster, Bramble and Cedar. Build a den for Aster, place a cushion and a ball in it, and permit local visitors. Keep Aster and Cedar inside the den.
2. Put a piece of wood in Aster's house. Leave a stone belonging to Bramble ready to contribute. Set **Accelerated testing** and select **Advance test wear** three times to take the roof to 70%. Use **Normal** after testing.
3. Allow Aster to start a repair and invite Bramble. Check the progress and the two contributions in the activity log. The roof returns to full condition after the materials are used.
4. Supply two pieces of wood and one cloth and request **Expand house**. Verify the house reaches level 2 with both original possessions intact.
5. Turn on Dark. Hover over the cushion, select it, drag it to a new bedroom position, and move the ball into the play area. Compare interior portraits with the occupant list. Restart the runtime and inspect the same house.

The completed-house setup and real scheduler transitions are reproducible with `go test -v -run 'TestHomeImprovementDemonstration|TestActiveWearAndHouseOrganisation|TestShelfPlacementAndCancellationKeepObjectIDs' ./internal/familiar`. The local browser fixture exercises the visible editor from the same HTTP owner interface. Run `python3 scripts/dashboard-smoke.py --binary ./familiar-demo` with Playwright and Chromium.
