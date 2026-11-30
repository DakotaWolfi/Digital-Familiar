# Travel protocol v1

The HTTPS portal accepts JSON POSTs to `/api.php`. The body has `{"v":1,"op":"…"}` and operation fields. Send a 32-byte hex bearer key in the Authorization header. Responses contain `v` and `data`, or a bounded machine error string. Requests have a 1.9 MB limit. Clients must validate TLS normally and refuse redirects. No federation with arbitrary remote commands, user-supplied callbacks or inbound familiar ports is required.

| Operation | Authentication and request fields |
| --- | --- |
| register | New owner bearer key, one-use `code`, `label` |
| enroll | Owner key, `host` fingerprint, `host_key`, `realm` fingerprint and `label` |
| publish | Host key, `label`, `free`, `accepting`, optional `offline` |
| directory / poll | Host key, scope bound to its enrolled household and host |
| depart | Source host; `id`, `familiar`, source `epoch`, `home`, `destination`, `minutes`, public `appearance`, encrypted `snapshot` |
| cancel | Source host, `id`; if granted the tombstone precludes any delayed departure |
| lease | Destination host, `id`, current `epoch`, runtime `instance`, increasing `serial`, optional bounded `event` |
| gesture | Destination host, `id`, `epoch`, `instance`, `event_id`, `event` from the allowed gesture set |
| surrender | Destination host, `id`, `epoch`, `instance`, optional last checkpoint event |
| recall / recover-at | Owner’s enrolled host, `id` and approved `target` for retrieval |
| return-data / commit-return / ack-return | Designated owner host, `id` and relevant `epoch` for commits and durable acknowledgements |

The source freezes its own entry in a durable outbox before sending. A lost response is retried with the same trip ID. Cancelling a departure is allowed only when the hub can atomically prove it has no custody. A guest reserves local capacity durably before asking for its 45-second lease. The runtime uses a conservative monotonic deadline derived from the server response, advances guest events only through acknowledged hub operations, and uses a distinct instance ID after every restart. Destination leases are fenced before an expired trip can return to custody. A shutdown surrenders only after the destination durably stops processing the visitor.

The owning household’s private key material encrypts the full snapshot client-side using AES-GCM, with the trip and familiar UUID bound as associated data. The snapshot keeps complete portable familiar data. Buildings and other local objects remain on their original host. Foreign hosts receive a narrow cosmetic projection and can commit typed events only. They never run the full private familiar in their local resident store. The portal stores bounded encrypted event history separately, and the owning client applies it once when activating the familiar. Visits have fixed capacity and duration, and guests cannot access local inventory, settings, files or hardware. Keep destination labels and displayed familiar names suitable for other households to see.

The target writes a durable inbound journal before `commit-return`. That operation irrevocably grants the selected owner host a higher epoch. The hub waits for `ack-return` before allowing any deletion of checkpoint data or another trip by the same familiar. If the target has already been granted authority, resume its own local journal. Reassigning that grant to a second host before reconciliation is unsafe. MySQL serializes authority changes in short transactions under a shared lock, independent of PHP workers. The hub’s current database is the coordination authority and must have a stable host clock and consistent durable backups.
