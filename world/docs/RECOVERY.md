# v0.5.0 playable milestone verification and recovery

The branch started from published v0.4.11 `f5dcf8b29d7c2646d296f20b71657833ffc23555`. It adds the authenticated `/world/v1` projection, the separate Godot project, and this verification material. Existing application metadata, signing, packaging, Android overlay, and storage schema are untouched. The v0.4.12 simulation work in [issue #15](https://github.com/DakotaWolfi/Digital-Familiar/issues/15) and CI work in [PR #19](https://github.com/DakotaWolfi/Digital-Familiar/pull/19) continue independently.

## Reproduce from a fresh checkout

```sh
git fetch origin
git switch --track origin/feature/window-into-the-world-v050
go vet ./...
go test -race -count=1 ./...
go test -race -count=15 -run '^TestWorldFrontend' ./internal/familiar
godot --headless --editor --path world --import
godot --headless --path world --script res://tests/smoke.gd
go build -tags familiar_demo -o /tmp/familiar-world-demo ./cmd/familiar
python3 world/tests/live.py --binary /tmp/familiar-world-demo
python3 scripts/demo.py --binary /tmp/familiar-world-demo --faults
```

If the branch already exists locally, switch to it and fast-forward from the remote. The live test creates its own temporary state and runs the actual Godot client against the Go server. It checks initial snapshots, accepted petting, installed versus stored furnishings, identity handling, offline mutation rejection, and reconnection after host restart. It compares all prior memories and the exact inventory on disk through the runtime API, and checks that exactly one new private interaction memory persisted.

## Results

| Check | Result |
| --- | --- |
| `go vet ./...` and `go test -race -count=1 ./...` | Passed on Linux x86-64, including frontend and updater regressions |
| World API contract under the Go race detector, 15 runs | Passed, including credential, origin, version, private field, and incremental update checks |
| Godot standalone smoke and live Go restart | Passed with Godot 4.7.2 on Linux x86-64 |
| Four-host migration and fault demo | Passed with simulated Collar, Windows, PT35, and Android roles on Linux. Exercised offline destination, lost PREPARE acknowledgement, interrupted commit, recovery, Return Home, and offline behavior. |
| Graphical smoke and screenshots | Passed with the X11 viewer under Xvfb and Mesa llvmpipe. Verified original 8×8 texture pixels and captured the sample at 1440 × 900. The virtual graphics driver reported that it could not change VSync. |
| Separate Godot resource pack | Built with the Linux x86-64 export preset and launched from the generated `.pck` |

Windows native runtime and viewer, ARM64, Android and physical GPU behavior require device verification. Native standalone export requires the matching Godot export templates. There is no published milestone package. Rendered footage and screenshots from your household are private unless you choose to share them.

To regenerate the synthetic screenshots, run this with a graphical Godot session:

```sh
godot --path world -- --capture=/absolute/path/to/synthetic-captures
```

## Resume development

Run the standalone sample first, then connect a disposable host using the [play guide](../README.md). Keep rendering, projection, gestures, and art changes on this branch. Reconcile future runtime changes with v0.4.12 before integration. Before a future merge, verify a mixed populated household and native Linux and Windows exports against the exact integrated head. Preserve existing signing and verification gates. The development branch remains available for review without a merge or release.
