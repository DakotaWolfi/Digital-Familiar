#!/usr/bin/env python3
"""Assemble a release from named products, without reading any user or runtime directory."""
import argparse
import hashlib
from pathlib import Path
import re
import shutil
from zipfile import ZIP_DEFLATED, ZipFile

root=Path(__file__).resolve().parents[1]
p=argparse.ArgumentParser(description=__doc__)
p.add_argument("--products",type=Path,default=root/"dist")
p.add_argument("--output",type=Path,default=root/"dist"/"release")
args=p.parse_args()
version=(root/"VERSION").read_text().strip()
if not re.fullmatch(r"[0-9]+\.[0-9]+\.[0-9]+",version):raise ValueError("invalid release version")
args.output.mkdir(parents=True,exist_ok=True)
base="Digital-Familiar-"+version
docs=["README.md","LICENSE","THIRD_PARTY_NOTICES.txt","docs/architecture.md","docs/hardware.md","docs/licensing.md","docs/verification.md","docs/upgrade.md","docs/troubleshooting.md","docs/verification-v020.md","docs/verification-v021.md","docs/verification-v030.md","docs/verification-v031.md","docs/little-engineers.md","docs/android-signing.md","docs/release-notes.md","docs/minds.md","docs/verification-v040.md","docs/verification-v041.md","docs/living-world.md","docs/neighbours.md","docs/verification-v042.md","docs/verification-v043.md","docs/home-improvement.md","docs/companionship.md","docs/verification-v044.md","docs/little-architects.md","docs/verification-v045.md","docs/embedded-habitats.md","docs/verification-v046.md","docs/global-travel.md"]
def archive(name,binaries,extras=()):
    path=args.output/(base+"-"+name+".zip")
    with ZipFile(path,"w",compression=ZIP_DEFLATED,compresslevel=8) as z:
        for n in binaries:z.write(args.products/n,n)
        for n in [*docs,*extras]:z.write(root/n,Path(n).name if n.endswith(".ps1") else n)
    with ZipFile(path) as z:assert z.testzip() is None
    return path
win=archive("Windows-x64",["Familiar.exe","familiar-cli.exe"],["packaging/Upgrade-Familiar.ps1"])
linux=archive("Linux",["familiar-linux-arm64","familiar-linux-amd64"],["packaging/systemd/familiar.service","packaging/familiar-shutdown","scripts/power-sample.py","packaging/launcher/digital-familiar-habitat.desktop","packaging/printstation/familiar_station.py"])
apk=args.output/(base+"-Android-arm64.apk")
shutil.copyfile(args.products/"Familiar-android.apk",apk)
with ZipFile(apk) as z:
    assert z.testzip() is None
    for n in ["LICENSE","THIRD_PARTY_NOTICES.txt"]:
        assert z.read("assets/"+n)==(root/n).read_bytes()
    assert sorted(n for n in z.namelist() if n.startswith("lib/") and not n.endswith("/"))==["lib/arm64-v8a/libfamiliar.so"]
manifest=args.output/"SHA256SUMS"
manifest.write_text("".join(hashlib.sha256(f.read_bytes()).hexdigest()+"  "+f.name+"\n" for f in (win,linux,apk)))
for f in (win,linux,apk,manifest):print(f.name)
