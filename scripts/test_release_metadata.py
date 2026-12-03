import tempfile
import unittest
from pathlib import Path

from release_metadata import load_release


class ReleaseMetadataTests(unittest.TestCase):
    def setUp(self) -> None:
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        (self.root / "VERSION").write_text("0.4.13\n", encoding="utf-8")
        self.manifest = self.root / "android/src/main/AndroidManifest.xml"
        self.manifest.parent.mkdir(parents=True)
        self.write_android_version("0.4.13")
        self.notes = self.root / "docs/releases/v0.4.13.md"
        self.notes.parent.mkdir(parents=True)
        self.title = "Digital Familiar v0.4.13 — A Place Called Home"
        self.notes.write_text(f"# {self.title}\n\nRelease changes and upgrade guidance.\n", encoding="utf-8")

    def write_android_version(self, version: str, code: str = "24") -> None:
        self.manifest.write_text(
            '<manifest xmlns:android="http://schemas.android.com/apk/res/android" '
            f'android:versionName="{version}" android:versionCode="{code}"/>',
            encoding="utf-8",
        )

    def test_valid_metadata_uses_the_heading_and_versioned_source(self) -> None:
        metadata = load_release(self.root, "v0.4.13")
        self.assertEqual(metadata.title, self.title)
        self.assertEqual(metadata.version, "0.4.13")
        self.assertEqual(metadata.notes, self.notes)
        self.assertEqual(metadata.android_version_code, "24")
        self.assertEqual(load_release(self.root), metadata)

    def test_missing_current_notes_do_not_fall_back_to_an_older_release(self) -> None:
        self.notes.rename(self.notes.with_name("v0.4.10.1.md"))
        (self.root / "docs/release-notes.md").write_text(f"# {self.title}\n\nOld fallback.\n", encoding="utf-8")
        with self.assertRaisesRegex(ValueError, "missing release notes: docs/releases/v0.4.13.md"):
            load_release(self.root)

    def test_current_filename_cannot_hide_a_stale_heading(self) -> None:
        self.notes.write_text("# Digital Familiar v0.4.10.1 — Everything in Its Place\n\nOld notes.\n", encoding="utf-8")
        with self.assertRaisesRegex(ValueError, "must start with # Digital Familiar v0.4.13"):
            load_release(self.root)

    def test_missing_subtitle_or_description_is_rejected(self) -> None:
        self.notes.write_text("# Digital Familiar v0.4.13 — \n\nDescription.\n", encoding="utf-8")
        with self.assertRaisesRegex(ValueError, "<subtitle>"):
            load_release(self.root)
        self.notes.write_text(f"# {self.title}\n\n", encoding="utf-8")
        with self.assertRaisesRegex(ValueError, "include a release description"):
            load_release(self.root)

    def test_release_tag_must_match_the_application_version_exactly(self) -> None:
        for tag in ("v0.4.12", "0.4.13", "v0.4.13-rc.1", ""):
            with self.subTest(tag=tag), self.assertRaisesRegex(ValueError, "release tag .* does not match VERSION"):
                load_release(self.root, tag)

    def test_android_version_must_match_even_without_a_release_tag(self) -> None:
        self.write_android_version("0.4.12")
        with self.assertRaisesRegex(ValueError, "Android versionName .* does not match VERSION"):
            load_release(self.root)

    def test_android_version_code_must_be_a_positive_integer(self) -> None:
        for code in ("", "0", "-1", "not-a-number"):
            with self.subTest(code=code), self.assertRaisesRegex(ValueError, "Android versionCode"):
                self.write_android_version("0.4.13", code)
                load_release(self.root)

    def test_four_part_application_versions_are_supported(self) -> None:
        version = "0.4.13.1"
        (self.root / "VERSION").write_text(version + "\n", encoding="utf-8")
        self.write_android_version(version)
        self.notes.with_name(f"v{version}.md").write_text(
            f"# Digital Familiar v{version} — Maintenance\n\nPatch changes.\n", encoding="utf-8"
        )
        self.assertEqual(load_release(self.root, f"v{version}").version, version)


if __name__ == "__main__":
    unittest.main()
