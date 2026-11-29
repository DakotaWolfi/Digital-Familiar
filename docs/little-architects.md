# Little Architects & Explorers

## Read the overview and invite builders

The overview shows one pose per familiar. The familiar’s name, residence, current activity and indoor status appear beside it. The portrait retains its species, colours and collar as the dashboard refreshes. On small screens the cards flow into one column. Light, dark and system themes use the same layout.

Open an individual familiar’s **Virtual workspace**, choose one of its active projects, and select local companions under **Construction helpers**. A companion without access to the selected workshop is shown with an explanation. Select several companions and press **Invite helper**. Companions finish their current activity or rest before joining. For repair and expansion work, open the house and use **Improvement helpers**. A repair invitation permits participation at the work site. Private storage stays subject to its normal ownership and access rules.

## Understand maintenance

Open a house or workshop and inspect **Maintenance and improvements**. The assessment shows the lowest part or installed item, the target, urgency, required and missing materials, contributions, and actual work completed. Structural condition, individual item condition, build quality and project progress have separate indicators.

The default target is 90%. The urgency thresholds are 80%, 65% and 50%. A resident remembers a repair between activities and looks for suitable supplies. Recovered components return to 100%. Build quality and original item identity are preserved. Resting, working at a bench and active simulated time contribute to wear. The application applies no elapsed-time catch-up after reopening.

A resident may bring supplies from its own storage, claim unowned supplies or use communal materials. If ordinary storage is full, work can stage required material by the building. The scheduler can recycle an unowned, unreserved generated find when it is safe to free space for a needed material. It leaves favourite objects, personal property, user-placed objects and other projects’ reserved stock alone.

In **Manage house**, set **Maintenance permissions** to existing house members, owners, trusted friends, or all local residents. Permission covers repairs when a building is vacant. Guest maintenance does not let a helper rearrange the owner’s personal possessions. A returning resident may notice a neighbour’s recorded work.

## Build a shared neighbourhood

Open **Community buildings** to view occupied and vacant houses, community inventories, repair progress and recent work. Enable autonomous shared construction and choose the local building limit. The residents can propose a warehouse when there are surplus materials or an existing workbench, or a communal workshop where there is demand for access.

The workspace also offers manual blueprints for a playground, café and gallery. They use the same local ownership, visitor, interior, storage and maintenance systems. A shared building is accessible to local residents. Move surplus material into the community warehouse to make it available for projects. Autonomous residents may also carry unowned surplus to the warehouse. Reservations keep a donated object from being used by multiple projects. Current project builders and the amounts they delivered appear in project details.

## Enable a resource expedition

Travel is initially disabled. Pair the hosts through the ordinary local-network workflow and finish any in-flight migrations before upgrading. Upgrade both hosts to v0.4.5.

1. In **Household travel and habitats**, select the destination, enable visitor admission, and apply the **Electronics** virtual resource preset. Configure PT35 as a portable host. If it has a reliable power supply and no battery sensor, explicitly allow visitors with unavailable readings.
2. Select the origin, enable autonomous departures and resource expeditions, and choose the allowed destination if desired. Keep at least two residents on the origin.
3. Open the intended familiar, then **Familiar travel permissions**. Enable autonomous travel and resource expeditions. Give the familiar a technical or engineering personality.
4. On the origin, use the **Computing** profile. Provide a sound house, a local crystal, a basic workshop area and a free portable inventory slot. Leave the lighting feature unbuilt. The familiar can choose lighting independently and seek an LED at the destination.
5. Watch **Residents and expeditions**. The familiar walks to a collection site on the destination, puts the actual virtual part in its inventory and returns to the existing lighting project. The house remains on its original host.

**Pause autonomous travel** applies to reachable, compatible hosts and reports unreachable peers. Closing a host stops new autonomous visitors. Automatic return is controlled separately on the current host. **Recall familiar** uses the existing transactional migration workflow. Ordinary migration and Return Home continue to use the existing controls.

Available stock in a habitat is virtual. It is generated by the rule’s weight, capacity and regeneration interval. No device control or privileged probing is involved.

## Run the demonstrations

```sh
go test -v ./internal/familiar -run 'TestLittleArchitectsAndExplorersDemonstration|TestUnattendedHouseholdRepairs|TestExpeditionPermissionAndOwnershipBoundaries'
python scripts/architects-dashboard.py --binary ./familiar
```

For a normal-speed test, use an isolated installation with three local familiars, start the companion overlay, and open **Community buildings**. Temporarily select **Accelerated testing** and advance test wear until roofs and walls are visibly degraded. Switch back to **Normal** before observing the repairs. Disable optional inference in **Inference settings**. Leave the workspace running and watch materials move, repair progress increase, houses recover, and ordinary activities resume. Bring a separate paired PT35 online using the steps above to test a normal-speed expedition. [PT35 launcher and companion settings](companionship.md)
