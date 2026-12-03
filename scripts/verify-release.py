#!/usr/bin/env python3
"""Verify the public package checksums, CPU types, licenses and allowed payloads."""
import hashlib
from pathlib import Path
import re
import struct
import sys
from zipfile import ZipFile

from release_metadata import PACKAGED_NOTES, load_release

root=Path(__file__).resolve().parents[1]
folder=Path(sys.argv[1])
release=load_release(root)
version=release.version
prefix="Digital-Familiar-"+version+"-"
win,linux,apk,side=[prefix+suffix for suffix in ("Windows-x64.zip","Linux.zip","Android-arm64.apk","Android-Side-by-Side-arm64.apk")]
sums={}
for line in (folder/"SHA256SUMS").read_text().splitlines():
    m=re.fullmatch(r"([a-f0-9]{64})  ([A-Za-z0-9_.-]+)",line)
    assert m and m[2] not in sums,"invalid checksum manifest"
    sums[m[2]]=m[1]
assert set(sums)=={win,linux,apk,side},"unexpected manifest contents"
for name,digest in sums.items():
    assert hashlib.sha256((folder/name).read_bytes()).hexdigest()==digest,name

docs={"README.md","LICENSE","THIRD_PARTY_NOTICES.txt",PACKAGED_NOTES,*["docs/"+s+".md" for s in ("architecture","hardware","licensing","verification","verification-v020","verification-v021","verification-v030","verification-v031","little-engineers","android-signing","upgrade","troubleshooting","minds","verification-v040","verification-v041","living-world","neighbours","verification-v042","verification-v043","home-improvement","companionship","verification-v044","little-architects","verification-v045","embedded-habitats","verification-v046","global-travel","verification-v0471","verification-v0472","verification-v048","verification-v0481","verification-v0482","verification-v049")] }
docs.update("docs/artwork/"+name+".webp" for name in ("classic","full","species","species-enlarged"))
docs.update(["docs/inventory-verification/README.md", "docs/inventory-verification/gallery-phone.png", "docs/inventory-verification/inventory-640.png"])
docs.update("docs/inventory-polish/"+name for name in (
    "README.md", "inventory-before.png", "inventory-after.png", "shelf-after.png",
    "buildings-after.png", "companions-before.png", "companions-after.png",
))
native={"Familiar.exe","familiar-cli.exe","Upgrade-Familiar.ps1"}
linuxfiles={"familiar-linux-amd64","familiar-linux-arm64","packaging/systemd/familiar.service","packaging/familiar-shutdown","scripts/power-sample.py","packaging/launcher/digital-familiar-habitat.desktop","packaging/printstation/familiar_station.py"}
for name,expected in [(win,docs|native),(linux,docs|linuxfiles)]:
    with ZipFile(folder/name) as z:
        assert len(z.namelist())==len(expected) and set(z.namelist())==expected
        assert z.testzip() is None
        for n in docs:
            source = release.notes if n == PACKAGED_NOTES else root / n
            assert z.read(n) == source.read_bytes(), n
        if name==win:
            assert z.read("Upgrade-Familiar.ps1")== (root/"packaging/Upgrade-Familiar.ps1").read_bytes()
            for n,subsystem in [("Familiar.exe",2),("familiar-cli.exe",3)]:
                b=z.read(n)
                off=struct.unpack_from("<I",b,0x3c)[0]
                assert b[:2]==b"MZ" and b[off:off+4]==b"PE\0\0"
                assert struct.unpack_from("<H",b,off+4)[0]==0x8664
                assert struct.unpack_from("<H",b,off+24+68)[0]==subsystem
        else:
            for n,machine in [("familiar-linux-amd64",62),("familiar-linux-arm64",183)]:
                b=z.read(n)
                assert b[:6]==b"\x7fELF\x02\x01" and struct.unpack_from("<H",b,18)[0]==machine
                assert z.getinfo(n).external_attr>>16 & 0o111
for name in (apk,side):
    with ZipFile(folder/name) as z:
        assert z.testzip() is None
        names=z.namelist()
        assert "classes.dex" in names and "AndroidManifest.xml" in names
        assert [n for n in names if n.startswith("lib/") and not n.endswith("/")]==["lib/arm64-v8a/libfamiliar.so"]
        b=z.read("lib/arm64-v8a/libfamiliar.so")
        assert b[:6]==b"\x7fELF\x02\x01" and struct.unpack_from("<H",b,18)[0]==183
        for n in ["LICENSE","THIRD_PARTY_NOTICES.txt"]:assert z.read("assets/"+n)==(root/n).read_bytes()
        assert set(n for n in names if n.startswith("assets/") and not n.endswith("/"))=={"assets/LICENSE","assets/THIRD_PARTY_NOTICES.txt"}
print("All four packages match SHA256SUMS. Executable architectures, Windows subsystems, document and license bytes, archive contents and Linux execution permissions verified.")
