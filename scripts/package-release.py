#!/usr/bin/env python3
"""Assemble a release from named products, without reading any user or runtime directory."""
import argparse
import hashlib
from pathlib import Path
import shutil
from zipfile import ZIP_DEFLATED, ZipFile

from release_metadata import PACKAGED_NOTES, load_release

root=Path(__file__).resolve().parents[1]
p=argparse.ArgumentParser(description=__doc__)
p.add_argument("--products",type=Path,default=root/"dist")
p.add_argument("--output",type=Path,default=root/"dist"/"release")
args=p.parse_args()
release=load_release(root)
version=release.version
args.output.mkdir(parents=True,exist_ok=True)
base="Digital-Familiar-"+version
docs=["README.md","LICENSE","THIRD_PARTY_NOTICES.txt","docs/architecture.md","docs/hardware.md","docs/licensing.md","docs/verification.md","docs/upgrade.md","docs/troubleshooting.md","docs/verification-v020.md","docs/verification-v021.md","docs/verification-v030.md","docs/verification-v031.md","docs/little-engineers.md","docs/android-signing.md",PACKAGED_NOTES,"docs/minds.md","docs/verification-v040.md","docs/verification-v041.md","docs/living-world.md","docs/neighbours.md","docs/verification-v042.md","docs/verification-v043.md","docs/home-improvement.md","docs/companionship.md","docs/verification-v044.md","docs/little-architects.md","docs/verification-v045.md","docs/embedded-habitats.md","docs/verification-v046.md","docs/global-travel.md","docs/verification-v0471.md","docs/verification-v0472.md","docs/verification-v048.md","docs/verification-v0481.md","docs/verification-v0482.md","docs/verification-v049.md","docs/artwork/classic.webp","docs/artwork/full.webp","docs/artwork/species.webp","docs/artwork/species-enlarged.webp"]
docs.extend(["docs/inventory-verification/README.md", "docs/inventory-verification/gallery-phone.png", "docs/inventory-verification/inventory-640.png"])
docs.extend("docs/inventory-polish/"+name for name in (
    "README.md", "inventory-before.png", "inventory-after.png", "shelf-after.png",
    "buildings-after.png", "companions-before.png", "companions-after.png",
))
def archive(name,binaries,extras=()):
    path=args.output/(base+"-"+name+".zip")
    with ZipFile(path,"w",compression=ZIP_DEFLATED,compresslevel=8) as z:
        for n in binaries:z.write(args.products/n,n)
        for n in [*docs,*extras]:
            source = release.notes if n == PACKAGED_NOTES else root / n
            z.write(source, Path(n).name if n.endswith(".ps1") else n)
    with ZipFile(path) as z:assert z.testzip() is None
    return path
win=archive("Windows-x64",["Familiar.exe","familiar-cli.exe"],["packaging/Upgrade-Familiar.ps1"])
linux=archive("Linux",["familiar-linux-arm64","familiar-linux-amd64"],["packaging/systemd/familiar.service","packaging/familiar-shutdown","scripts/power-sample.py","packaging/launcher/digital-familiar-habitat.desktop","packaging/printstation/familiar_station.py"])
def android_package(product, suffix):
    apk=args.output/(base+"-"+suffix+".apk")
    shutil.copyfile(args.products/product,apk)
    with ZipFile(apk) as z:
        assert z.testzip() is None
        for n in ["LICENSE","THIRD_PARTY_NOTICES.txt"]:
            assert z.read("assets/"+n)==(root/n).read_bytes()
        assert sorted(n for n in z.namelist() if n.startswith("lib/") and not n.endswith("/"))==["lib/arm64-v8a/libfamiliar.so"]
    return apk

apk=android_package("Familiar-android.apk","Android-arm64")
side=android_package("Familiar-android-side-by-side.apk","Android-Side-by-Side-arm64")
products=(win,linux,apk,side)
manifest=args.output/"SHA256SUMS"
manifest.write_text("".join(hashlib.sha256(f.read_bytes()).hexdigest()+"  "+f.name+"\n" for f in products))
for f in (*products,manifest):print(f.name)
