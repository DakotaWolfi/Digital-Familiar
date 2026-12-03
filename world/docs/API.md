# World frontend API v1

The Go host owns identities, locations, inventory, simulation, and travel custody. The Godot project consumes a limited view and submits explicit interaction requests. The existing peer wire protocol and persistence schema remain unchanged.

Send `POST /world/v1` to the loopback address in the selected runtime’s `control.json`. Use `Content-Type: application/json` and `Authorization: Bearer <Token>`. The route uses the existing local owner checks, including origin validation. The viewer accepts only numeric `127.0.0.1` and `::1` with an explicit port. It does not follow redirects or copy the credential into the project or logs. Connect and reconnect reread the local descriptor. Existing trusted-host tools still manage pairing. This API has no peer or Travel Hub listener.

## Snapshot and capabilities

```json
{"version":1,"op":"snapshot"}
```

The response follows the runtime’s `{ "Data": …, "Error": … }` envelope. Successful snapshot data includes `version`, `capabilities`, `host` (durable host UUID), `name`, `runtime`, `paused`, `reset`, `changes` and `removed`. The first successful snapshot has `reset: true`. Reject unknown versions and use only capabilities present in the response.

Changes use `key`, `stamp`, and `value`. `key` is `type:id`, with `type` set to `familiar`, `building`, or `object`. Renderers can retain their node and update its data when the same key changes. `stamp` is an opaque digest. `point` and `target` are optional normalized habitat coordinates from 0 to 1000. A supplied `[0,0]` is a real location. A missing `point` leaves placement to the renderer. `guest`, `inside`, `activity`, `speech`, `spoken_at`, appearance, progress and visible carried items are supplied when applicable. Durable private memory entries, pairing credentials, and unexposed objects are omitted from this view.

```json
{"version":1,"op":"snapshot","host":"<host UUID>","known":{"familiar:<ID>":"<stamp>"}}
```

Send all retained keys and stamps from the last successful response. Only records whose stamp changed are returned. Remove `removed` keys and apply changes. Clear all retained entries on `reset` (including a changed host UUID). The viewer polls asynchronously and leaves the last coherent snapshot read-only on a failed connection. Reconnection does not resend a previous mutation.

## Inspect and interact

| Capability | Request fields after `version` | Result |
| --- | --- | --- |
| `building.inspect` | `op: inspect`, `host`, `id` | Current condition, storage use and capacity, item records, occupant positions |
| `resident.pet` | `op: interact`, `host`, `id`, `verb: pet` | Authoritative interaction result |
| `resident.greet` | `op: interact`, `host`, `id`, `verb: greet` | Existing attention interaction |
| `resident.play` | `op: interact`, `host`, `id`, `verb: play` | Authoritative interaction result |

An inspection returns the item `ID`, `Name`, `Kind`, and `State` fields and, when available, `Owner`, `Interior`, `PixelSize`, and `Pixels`. The room renderer uses installed item locations and lists other stored contents. A pixel item keeps its original RGB samples. The runtime verifies building availability, the host UUID, and resident ownership. Guest interaction, inventory writes, migrations, bulk state imports, and general command forwarding have no World API operation. The viewer reports runtime errors and waits for the next snapshot before treating an interaction as a change to the world.
