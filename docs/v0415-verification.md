# The Living Cycle verification

Issue [#25](https://github.com/DakotaWolfi/Digital-Familiar/issues/25) builds on published v0.4.14. The save format adds optional fields. Existing material, furniture and travel admission remain governed by their original limits. Existing inventory overflow stays in place. Old fragments age from their first observation by this version. Backward clock changes do not reapply elapsed time.

## Balancing and conservation

- Desktop, personal, stored and protected fragments lose up to 8, 2, 4 and 0.5 percentage points per day respectively. The 8×8 minimum is four intact pixels. Only the missing-pixel mask changes. Displayed artwork and active reservations suspend wear.
- Recycling credits intact pixels only. Exact RGB quantities are a bounded subset of the existing mixed pigment balance. Painting may convert reserved exact RGB stock into residual mixed paint. Restoration spends both matching quantity and corresponding channel balance, and stops when the available matches run out.
- The highest fill ratio drives collection pressure. Redundant discretionary finds are restricted from 50%, lifecycle recycling has priority at 75%, and pressure at or above 90% suppresses nonessential discoveries. Material reserves and project deliveries continue to use their existing bounded pools. Unclaimed scrap cleanup remains an owner setting.
- In an eight-resident baseline, gifts were 15 of 22 loose items at day 365. Autonomous offers now require recipient storage at planning and at acceptance, avoid duplicate gifts and preserve materials needed by active work. Owner-confirmed gifts can still use a loose slot. Existing gifts remain protected.
- Above 75% loose occupancy, construction and repairs prefer eligible loose materials, and residents prioritise carrying eligible items into storage. Autonomous digging accounts for current stock and project demand. Explicit digs and existing stashes keep their previous behaviour.
- Favourites, gifts, pinned items, completed art and active reservations are protected from autonomous recycling. Redundant toy salvage uses the same slot and object identity when its destination has material capacity. Repairs use existing compatible materials.
- Same-origin local dashboard authentication still requires the owner bearer token. A Firefox POST with a null Origin can pass only when its browser fetch metadata identifies a same-origin request.
- Repeated private routine memories compact near quota. Existing notes and meaningful memories remain. Local routine transitions have at most 2 KiB of new working headroom and existing over-limit saves cannot grow further than that headroom or their prior size. Travel and new portable possessions retain strict admission.
- Throws are stored on the shared ball and projected into browser and native desktop scenes. An interrupted throw returns the same ball to the world with its owner retained.

## Automated checks

The accelerated test samples four windows per simulated day. Each window advances the authoritative house wear clock by six hours and usually runs twelve three-second scheduler ticks. The final window at each checkpoint runs 100 ticks to sample complete shared games. Runs sample one, three and eight residents, a damaged home, an overfull warehouse, redundant toys and protected artwork. Reported heap usage and wall time describe the test harness. Production idle memory and desktop frame rate require hardware measurements. Ownership, continued house repair, and bounded loose and stored object counts are checked in code. The RGB and interrupted-game tests separately cover depleted matching colours and reloading an in-flight ball.

```sh
go test -v -run '^TestLivingCycle' ./internal/familiar
go test -race -count=1 -timeout 8m ./...
go test -v -count=1 -tags familiar_sustainability -timeout 15m -run '^TestLivingCycleSustainability$' ./internal/familiar
go build -tags familiar_demo -o familiar-demo ./cmd/familiar
python scripts/living-cycle-smoke.py --binary ./familiar-demo --firefox --screenshots verification
```

Check Actions for Windows, Linux x64 and ARM64, Android and Travel Hub results. The accelerated simulation runs in its own job and writes the `Living-Cycle-sustainability` artifact. Ordinary race suites run on all three native platforms with the simulation excluded by its build tag.

On a pull request, the Android job uploads `Familiar-Android-verification` with its checksum after the emulator checks. This ARM64-capable test APK uses the side-by-side package `ch.collarpet.familiar.living.hotfix` and a disposable signer. It can coexist with the standard Living app. If the device already has a Hotfix package signed by a different key, use a separate device or profile for verification to preserve that installation and its data.

## Physical acceptance

Verify Win+D, live Always on top toggles, taskbar Explorer restart, virtual desktops, fullscreen apps, desktop icon interactions and monitor boundaries on Windows 10 and 11. Confirm arm64 embedded rendering and native Android roaming on hardware. Colour blending and pointer-velocity throws are deferred.
