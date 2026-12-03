# Release metadata

`VERSION` is the application version used by the Go builds and the release tag. The Android manifest's `versionName` must match it. Increase the manifest's `versionCode` for each Android release so existing installations can upgrade. CI checks the built APKs against these values. For each release, add `docs/releases/v<VERSION>.md`. Its first line is the GitHub release title, with the Markdown heading marker removed. The rest of the file is the release description. This versioned Markdown file also supplies `docs/release-notes.md` in the Windows and Linux ZIPs.

Start the file with a heading such as:

```markdown
# Digital Familiar v0.4.13 — A Place Called Home
```

Write the release changes, upgrade guidance, contributor credits, and outstanding acceptance checks below the heading. Keep older notes for reference. The path and heading must match the current version exactly, including the `v` prefix on the tag and heading. Verification fails if the current notes are missing, name another version, or omit the description.

Run these checks before opening or updating a release PR:

```sh
python3 -m unittest discover -s scripts -p 'test_release_metadata.py'
python3 scripts/release_metadata.py --tag "v$(cat VERSION)"
```

The PR workflow runs both checks. The release job reads the title and copies the approved notes from the same file, then appends the verified public Android signer information to its copy. See the [published v0.4.10.1 notes](https://github.com/DakotaWolfi/Digital-Familiar/releases/tag/v0.4.10.1) for the earlier release.
