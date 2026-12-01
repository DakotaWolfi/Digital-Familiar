# Digital Familiar v0.4.8.3 · Keeping in Touch

- An open dashboard can reconnect after a local runtime restart. The Travel Hub panel reports local runtime failures separately from portal connection and authorization failures.
- The last heartbeat shows the capacity reported at the time. The panel marks cached trip and destination data and shows the last successful sync, pending retries, and per-operation diagnostics.
- Temporary failures are retried automatically. A pending departure can be reconciled without blocking an unrelated guest lease renewal.

Keep the existing private state directory on Windows and Linux. Android uses the existing package IDs and permanent signer for an in-place update. The update requires no Travel Hub deployment. [Upgrade instructions](https://github.com/DakotaWolfi/Digital-Familiar/blob/main/docs/upgrade.md) · [Verification](https://github.com/DakotaWolfi/Digital-Familiar/blob/main/docs/global-travel.md#v0483-verification)

Released under the MIT license.
