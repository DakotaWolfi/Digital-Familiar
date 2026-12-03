# Shared CI coordination

Owner infrastructure work: branch `infra/reuse-ci-oven`. Parallel feature work: #17 (Godot) and #18 (Art of Living). Keep existing test and release gates, signing, migration, custody and Android overlay checks. Do not copy an older workflow over this change; integrate main before merge and resolve workflow edits deliberately. Feature-specific additions are welcome; coordinate shared infrastructure changes in the infrastructure PR.

## First optimization

- Pin Linux x64 hosted jobs to Ubuntu 24.04; native ARM64 already uses 24.04.
- Enable setup-go's normal dependency/build cache, keyed by platform and go.sum. Race tests still run with -count=1.
- Cache only downloaded Android fixture APT archives, scoped to Noble/architecture with weekly rotation. Refresh signed APT indexes and install normally every run. Cold cache still works. Increase fixture install timeout to 25 minutes. No signing material, APKs, live emulator state or household data are cached.
- Keep all old-version fixtures, actual emulator tests and packaging validation. SDK/NDK and historical fixture caching are future measured optimizations; avoid caching disposable signing identities.

## Validation

Compare cold and warm cache runs, install-step duration and cache restore/save size. Confirm APT still validates archives and all five verification jobs pass. Do not publish a new app version for this infrastructure-only change. Existing release remains immutable. If cache restore/save fails, inspect logs; a normal uncached installation remains necessary. No claim of speedup until measured.
