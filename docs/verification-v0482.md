# Digital Familiar v0.4.8.2 verification

## Reproduction

`go test -v ./internal/familiar -run 'TestMakingFriends|TestProjectSupply|TestVisitorMeeting|TestVisitorAutonomous|TestGiftHandoff'`

The fixture reproduces four residents, six structures, 43 stored items, one visible ball, a fourth den missing wood, and a level-one communal warehouse with a 76% roof missing wood and stone. The old 48-entry condition included all structures and stored objects. The new accounting starts at one loose slot in use. In simulation the fourth den completes, the roof reaches 100%, both communal buildings reach level two, and a visitor collects an unallocated item into custody. Reopening the host store retains the four residents, six structures, the repaired roof, the visiting lease and the 43 original stored item IDs and owners. A separate fixture fills the only ordinary loose slot with a protected possession and completes a house through the single project supply slot.

The visitor fixtures exercise both directions of owner-initiated interaction, shared movement targets, cooldown, autonomous welcome, consent and lease expiry. Local and foreign gift regressions reject transfers while participants are apart and verify one item ID at handoff. Renderer tests use simulated desktop coordinates. The browser fixtures use Chromium and a disposable PHP/MySQL Travel Hub, including the actual visitor inspector and existing recovery paths.

## Limits and physical checks

- The loose cap is the lower of the simulation ceiling and the desktop cleanup limit. Individual categories still have limits. Hidden loose items retain their slots. Stored, installed and borrowed stored items use the storage budget. Carried loose items keep their original loose slots, and construction can stage only the materials required by its recipe. One replenishment slot is available to active projects if ordinary loose space is full. Setting a category limit or discovery to zero prevents replenishment through that path.
- A deliberately full, protected habitat can prevent an optional visitor find until a loose slot opens. The workspace reports the limiting budget. Orphaned references are reported and preserved for review.
- Live approaches are lease-scoped. Restarting, recalling or losing the lease can interrupt an approach. Completed ownership changes use the existing durable Travel Hub receipt process. The visitor host sees public appearance and approved visit information. Visitor dialogue and social choices run offline.
- Physical-device verification is pending. On Windows, place a visitor and local resident far apart and start **Play together**. Verify that both move together before playing, then repeat with a gift. Move the recipient before arrival and confirm the gift waits or the action is interrupted. On Android, repeat in the in-app habitat. On PT35, check the inspector and workspace at 640 × 480. Reopen the original household and observe Cody’s house and communal repairs while checking the stored-object count.
