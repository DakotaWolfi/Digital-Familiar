# Connections rollout

Apply `database/003-connections.sql` after the two existing migrations on a test copy. The migration is additive and can be reapplied. Deploy the matching PHP code separately from the runtime. The older PHP build continues to use its original tables and routes. A rollback to older PHP temporarily suspends bilateral friendship permissions, while existing admission rules, enrolled devices, stored trips and recovery receipts remain intact.

Sign in once with the household owner's key on the portal. The first enrolled runtime establishes the existing LAN realm fingerprint. Join a new device to that same LAN household using the app's existing trusted device pairing. Copy its host ID to the portal and generate a ten-minute enrollment code. Paste it into the new device's Travel settings. Codes are bound to its existing host ID and realm, and the device creates its own Travel credential. The same device and credential can retry an interrupted response. Existing device revocation and travel recovery rules continue to apply.

Share a friend code privately. A request becomes a friendship only after the destination owner accepts it. Visitor admission is still controlled by each household's visibility, capacity and host settings. Blocking closes the relationship and recalls active visits between the two households. Replacing a friend code invalidates the old code for future requests.

Run `tests/local.sh` against a disposable MySQL database. No production connection is used by the test.
