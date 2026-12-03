#!/usr/bin/env python3
"""Validate the current release and resolve its title and Markdown notes."""

import argparse
from dataclasses import dataclass
from pathlib import Path
import re
import shutil
import xml.etree.ElementTree as ET


PACKAGED_NOTES = "docs/release-notes.md"
ANDROID_XML = "{http://schemas.android.com/apk/res/android}"


@dataclass(frozen=True)
class ReleaseMetadata:
    version: str
    title: str
    notes: Path
    android_version_code: str


def load_release(root: Path, tag: str | None = None) -> ReleaseMetadata:
    version = (root / "VERSION").read_text(encoding="utf-8").strip()
    if not re.fullmatch(r"(?:0|[1-9][0-9]*)(?:\.(?:0|[1-9][0-9]*)){2,3}", version):
        raise ValueError("VERSION must contain a three- or four-part numeric release version")

    expected_tag = f"v{version}"
    if tag is not None and tag != expected_tag:
        raise ValueError(f"release tag {tag!r} does not match VERSION ({expected_tag})")

    manifest = ET.parse(root / "android/src/main/AndroidManifest.xml").getroot()
    android_version = manifest.get(f"{ANDROID_XML}versionName")
    if android_version != version:
        raise ValueError(f"Android versionName {android_version!r} does not match VERSION ({version})")

    android_version_code = manifest.get(f"{ANDROID_XML}versionCode", "")
    if not re.fullmatch(r"[1-9][0-9]*", android_version_code):
        raise ValueError("Android versionCode must be a positive integer")

    notes = root / "docs" / "releases" / f"{expected_tag}.md"
    if not notes.is_file():
        raise ValueError(f"missing release notes: {notes.relative_to(root)}")
    heading, _, description = notes.read_text(encoding="utf-8").partition("\n")
    prefix = f"# Digital Familiar {expected_tag} — "
    subtitle = heading.removeprefix(prefix)
    if not heading.startswith(prefix) or not subtitle or not subtitle.isprintable() or subtitle != subtitle.strip():
        raise ValueError(f"{notes.name} must start with {prefix}<subtitle>")
    if not description.strip():
        raise ValueError(f"{notes.name} must include a release description")
    return ReleaseMetadata(version, heading.removeprefix("# "), notes, android_version_code)


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--tag", help="the exact Git tag planned for publication")
    parser.add_argument("--notes-file", type=Path, help="copy the validated notes to this path")
    parser.add_argument("--android-version-code", action="store_true", help="print the Android versionCode instead of the title")
    args = parser.parse_args()
    try:
        release = load_release(Path(__file__).resolve().parents[1], args.tag)
        if args.notes_file is not None:
            shutil.copyfile(release.notes, args.notes_file)
    except (OSError, ValueError, ET.ParseError) as exc:
        parser.exit(1, f"Release metadata: {exc}\n")
    print(release.android_version_code if args.android_version_code else release.title)


if __name__ == "__main__":
    main()
