# Digital Familiar v0.4.7.2 · Android Connectivity and Signing

- The Android native runtime uses the Android resolver for hostnames and loads active Android system trust anchors before connecting to the Travel Hub. HTTPS continues to verify the server name and chain.
- **Test HTTPS connection** checks the hub without credentials and identifies DNS, TLS trust, timeout, refusal, HTTP and API problems without showing tokens or raw server responses.
- Public Android release builds require the permanent signing key. The release identifies its public certificate and includes standard and side-by-side package options for migrating from a fallback-signed installation.

[Upgrade instructions](https://github.com/DakotaWolfi/Digital-Familiar/blob/main/docs/upgrade.md#v0472) · [Verification](https://github.com/DakotaWolfi/Digital-Familiar/blob/main/docs/verification-v0472.md)

MIT licence.
