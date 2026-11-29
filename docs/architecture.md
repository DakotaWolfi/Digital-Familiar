# Architecture and protocol v1

## Host and resident identity

A host creates an Ed25519 keypair on first start. SHA-256 of its public key is the permanent host ID. TLS 1.3 proves possession of that key. The caller pins the destination public key, independently of its IP or DNS name. One-time, key-pinned enrollment transfers a household credential over TLS. Subsequent peer requests carry an HMAC over protocol version, operation, authenticated sender, destination and exact payload. Members of one household are trusted owner controllers. The local UI uses a separate random per-installation token and a loopback control listener.

A resident has a random 128-bit ID, owner household, authority epoch and individual state. Creation starts epoch 1. A peer status response contains a resident directory and resource readings. Only an authenticated owner request can retrieve a resident's private state. Local social events run against the two named resident records. Sharing requires a memory explicitly marked shareable and a relationship or recipient policy. By default nothing is shared.

| Operation | Authoritative host | Data sent |
| --- | --- | --- |
| Observation | Current resident host | Directory, status or owner-requested state |
| Local interaction | Current resident host | Owner action and result |
| Remote inference | Current resident host | User's prompt, familiar name and personality to the explicitly selected provider |
| Migration | Fenced source, then activated destination | Entire resident state, transaction ID, source and target |

No ongoing desktop connection is needed after migration. A sanctuary runs the same software with a sanctuary role, a capacity budget and optionally **LowPower**. There is no central owner directory or inference dependency.

## Ownership handover

| Durable transition | Source | Destination | Restart rule |
| --- | --- | --- | --- |
| Start offer | Remove from runnable residents, retain full state in outgoing offer | No change | An undecided offer rolls back locally and queues ABORT |
| PREPARE acknowledged | Frozen | Stage immutable transfer and hash, claim a slot | Destination cannot run a staged transfer |
| Source releases | Persist irreversible release decision and transfer payload | Prepared | Retry COMMIT until acknowledged |
| COMMIT acknowledged | Retain release journal until acknowledgement is durable locally | Insert resident at next epoch and save commit receipt atomically | Repeated COMMIT returns the saved result, including after a later onward move |
| Finish | Keep sent receipt and high-water mark, remove payload | Active | A delayed or replayed packet cannot reactivate an older epoch |

After writing the sent receipt, the source sends a final acknowledgement to the destination. Both sides persist this evidence and retry an interrupted acknowledgement. Once it arrives, the destination can confirm a previous successful handover while the source is offline.

A frozen handover can have zero executing copies for a short time. This preserves one ownership lineage through partitions. Before release, a failed prepare restores the source and retries cancellation of the remote reservation. After release, unilateral rollback could create a duplicate. The durable source and destination records wait for recovery. An incoming prepared transfer has no expiry. It needs a source decision. Concurrent independent transfers share only the brief host-store transaction lock.

Every state change uses a validated copy, temporary file, flush and atomic replacement. Linux also fsyncs the parent directory. Windows uses MoveFileExW with replacement and write-through. One process holds an exclusive store lock. After an uncertain disk write, further mutations require restart and a readable durable store. This assumes working local storage and operating systems honouring flush requests. An old disk image or VM snapshot must never be booted as a second live copy of an enrolled host.

## Admission and behaviour

Named home reservations, existing residents, pending offers and prepared transfers count as a union of familiar IDs. A returning resident consumes its own reservation once. Generic reserved slots remain free. Enrolment, resident creation and transfer operations are independent. The destination checks the resource limits inside the same transaction that claims the slot. Reserving a home cannot give a host additional RAM or override a low battery.

Each resident has its own schedule, relationship scores, memory policy, profile and history. A shared activity loop coordinates structured greetings, play, observation, exploration, sharing, sleep, goodbyes and arrivals. Serialised state size is capped per familiar. Operations that would exceed the quota return an error while retaining the previous state. Raise **PerStateKiB** on a full host. Summaries add memories and preserve originals.

Tier 0 performs rules, bounded recall and templates. Tier 1 expands memory association and selects activities from personality, previous discoveries and current workload. Tier 2 enables measured local inference, private memory summarisation and model-assisted planning. Tier 3 adds shared concurrent generation if measured speed, cores, memory and GPU offload meet the configured policy. A local owner can enable model-assisted resident greetings with **Model.SocialDialogue** and `social-dialogue --id A --other B`. Failed, slow or saturated providers yield to local dialogue. Shared providers have a bounded concurrency limit. Ollama offload is verified from loaded-model VRAM usage.

## Wire surface

All peer requests are JSON POSTs under `/v1/`. Fields use the exported names in `internal/familiar/model.go`. Replies use `{"Data":...}` or `{"Error":"..."}`. TLS pins, the household proof and a bounded request body apply to status, admission, preparation, commit, abort, owner workflows, reservations and inference. Enrollment additionally needs its single-use invitation. Browser code can call only the authenticated loopback interface. A pairing invitation grants household-wide trust to its recipient.

The desktop never collects screenshots, application contents or typed text. Optional cursor tracking reads only cursor position. Shared desktop rendering uses one sprite palette and one animation loop per desktop process.
