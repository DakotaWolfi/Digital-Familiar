#!/usr/bin/env python3
"""Boot one saturated save through each of the four runtime versions."""
import json
from pathlib import Path
import sys
import tempfile
import time
from uuid import uuid4

from demo import Device


def check(binaries):
    with tempfile.TemporaryDirectory() as root:
        versions = ("0.4.13", "0.4.14", "0.4.15", "0.4.16")
        host = Device(Path(root), "Migrated household", "desktop", [str(binaries[0])])
        try:
            identity = host.id
            assert host.api("status")["Version"] == versions[0]
            host.api("world", Value="pause-world")
            ids = {host.api("create", Name=name)["ID"] for name in ("Claudia", "Kira", "Jenna")}
            artist = sorted(ids)[0]
            warehouse = host.api("world", ID=artist, Value="build", Name="community warehouse", X=600, Y=740)["ID"]
            host.stop()
            path = host.path / "host.json"
            state = json.loads(path.read_bytes())
            created = int(time.time()) - 3 * 86400
            state["Projects"][warehouse].update(Finished=created, Stage=2, House={"Storage": 20, "Capacity": 4})
            original = {}
            for kind, count in (("pixel", 12), ("component", 5), ("crystal", 6), ("stone", 24)):
                for i in range(count):
                    oid = uuid4().hex
                    item = dict(ID=oid, Kind=kind, Host=identity, X=460, Y=700, Created=created,
                                State="stored" if kind == "stone" else "available")
                    if kind == "stone":
                        item.update(House=warehouse, Owner=artist, Pinned=True)
                    if kind == "pixel":
                        item.update(Pixels=f"{i:02x}9966"*64, PixelSize=8, PixelSource="procedural", Pinned=i == 0)
                    original[oid] = item
            state["Objects"] = original
            state["Pigments"] = [5, 10, 15]
            path.write_text(json.dumps(state), encoding="utf-8")
            for version,binary in zip(versions,binaries,strict=True):
                host.command = [str(binary)]
                host.start()
                status = host.api("status")
                assert status["Version"] == version and host.id == identity
                assert {f["ID"] for f in status["Residents"]} == ids
                objects = {item["ID"]:item for item in host.api("world", Value="list")["Objects"]}
                assert objects.keys() == original.keys()
                for oid, item in original.items():
                    for field in ("Owner", "Kind", "Pixels", "State"):
                        assert (item.get(field) or "") == (objects[oid].get(field) or ""), (version, oid, field)
                    assert bool(item.get("Pinned")) == bool(objects[oid].get("Pinned")), (version, oid, "Pinned")
                if version == versions[-1]:
                    report=host.api("world", Value="desktop-supply")
                    assert report["ByKind"] == {"component":5,"crystal":6,"pixel":12}, report
                    assert (report["Loose"],report["Soft"],report["Hard"]) == (23,6,11)
                    assert host.api("world", Value="pigment-reserves", ID=artist)["Legacy"]["Balance"] == [40,80,120]
                print(f"{version}: original 23 loose objects, 24 stored materials and three identities preserved")
                host.stop()
        finally:
            host.close()


if __name__ == "__main__":
    check([Path(name).resolve() for name in sys.argv[1:]])
