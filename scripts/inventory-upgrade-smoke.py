#!/usr/bin/env python3
"""Reopen a populated synthetic published household using the release candidate."""
import json
from pathlib import Path
import sys
import tempfile
import time
from uuid import uuid4

from demo import Device


def run(old, new, previous="0.4.9"):
    with tempfile.TemporaryDirectory() as work:
        host = Device(Path(work), "Populated household", "desktop", [str(Path(old).resolve())])
        try:
            assert host.api("status")["Version"] == previous
            host.api("world", Value="settings", Text=json.dumps({
                "Limit": 48, "Discovery": 0, "Carry": 1, "Storage": 16, "Paused": True,
            }))
            residents = [host.api("create", Name=name)["ID"] for name in ("Aster", "Birch", "Cedar", "Willow")]
            host.api("remember", ID=residents[0], Value="private", Text="Synthetic pre-upgrade memory")
            host.api("interact", ID=residents[0], Other=residents[1], Value="greet")
            buildings = []
            for i, kind in enumerate(["den"] * 4 + ["community warehouse", "community workshop"]):
                buildings.append(host.api("world", ID=residents[i % 4], Value="build", Name=kind,
                                          X=235 + i * 95, Y=715)["ID"])
            before = {fid: host.api("get", ID=fid) for fid in residents}
            original_host = host.id
            host.stop()
            statefile = host.path / "host.json"
            state = json.loads(statefile.read_bytes())
            now = int(time.time())
            originals = {}
            crystal_ids = []
            for i, (pid, count) in enumerate(zip(buildings, [39, 45, 41, 38, 19, 21], strict=True)):
                house = state["Projects"][pid]
                house.update(Finished=now, Stage=2, House={"Storage": 70 if i == 0 else 64 if i < 4 else 24,
                                                            "Capacity": 4, "Visitors": "friends" if i < 4 else "local"})
                if i == 0:
                    house["Condition"] = {"Level": 4, "Parts": {"roof": 76}, "Features": ["shelves"]}
                for n in range(count):
                    oid = uuid4().hex
                    toy = {"ID": oid, "Kind": "decoration" if n % 3 else "wood", "Owner": house["Owner"],
                           "Host": original_host, "House": pid, "State": "stored", "X": house["X"],
                           "Y": house["Y"], "Created": now, "Durability": 100}
                    if i == 0 and n == 0:
                        toy.update(Kind="shelf", Name="Original shelf", CraftedBy="Aster",
                                   Improvement={"Level": 1, "Quality": 75, "Condition": 99})
                    if i == 0 and n == 1:
                        toy.update(Kind="pixel", Name="Original fragment", PixelSize=8, PixelSource="fixture",
                                   Pixels="".join(f"{v:02x}805a" for v in range(64)))
                    if previous == "0.4.10" and i == 0 and n in (3, 6, 9):
                        toy.update(Kind="crystal", Owner=residents[n//3-1], ResourceOrigin=f"museum-{n}")
                        if n == 9:
                            toy["Gift"] = True
                        crystal_ids.append(oid)
                    originals[oid] = toy
            loose = {"ID": uuid4().hex, "Kind": "ball", "Owner": residents[0], "Host": original_host,
                     "State": "available", "X": 250, "Y": 720, "Created": now, "Durability": 100}
            state["Objects"] = {**originals, loose["ID"]: loose}
            assert len(originals) == 203
            statefile.write_text(json.dumps(state), encoding="utf-8")

            host.start()
            old_world = host.api("world", Value="list")
            assert old_world["Accounting"]["Stored"] == 203
            baseline = {o["ID"]: o for o in old_world["Objects"]}
            assert set(baseline) == set(originals) | {loose["ID"]}
            host.stop()
            host.command = [str(Path(new).resolve())]
            host.start()
            assert host.id == original_host and host.api("status")["Current"] == 4
            assert all(host.api("get", ID=fid) == before[fid] for fid in residents)
            world = host.api("world", Value="list")
            assert {p["ID"] for p in world["Projects"]} == set(buildings)
            objects = {o["ID"]: o for o in world["Objects"]}
            assert set(objects) == set(baseline)
            for oid in originals:
                retained = ("Owner", "Host", "House", "Kind", "Pixels", "PixelSource", "Improvement", "ResourceOrigin", "Gift", "Stack")
                assert {k: objects[oid].get(k) for k in retained} == {k: baseline[oid].get(k) for k in retained}, oid
            view = host.api("world", Value="house", Other=buildings[0])
            space = view["Space"]
            assert (space["Storage"], space["Furniture"], space["Stored"]) == (72, 1, 38), space
            accounting = world["Accounting"]
            assert (accounting["Stored"], accounting["Furniture"], accounting["StoredSlots"]) == (203, 1, 202), accounting
            if previous == "0.4.10":
                crystals = {item["ID"]: item for item in view["Items"] if item["Kind"] == "crystal"}
                assert set(crystals) == set(crystal_ids), crystals
                for oid in crystal_ids:
                    item, original = crystals[oid], originals[oid]
                    assert (item["Owner"], item["Host"], item["House"], item["State"], item["Shared"]) == (
                        original["Owner"], original_host, buildings[0], "stored", False), item
                    assert bool(item.get("Gift")) == original.get("Gift", False), item
                    assert item["ResourceOrigin"] == original["ResourceOrigin"], item
                groups = [group for group in view["InventoryGroups"] if group["Kind"] == "crystal"]
                assert [group["IDs"] for group in groups] == [sorted(crystal_ids)], groups
                ordinary = [oid for oid in crystal_ids if not originals[oid].get("Gift")]
                gift = next(oid for oid in crystal_ids if originals[oid].get("Gift"))
                batches = [batch for batch in view["Stacks"] if batch["Kind"] == "crystal"]
                assert [(batch["IDs"], batch.get("Editable")) for batch in batches] == [(sorted(ordinary), True)], batches
                assert view["StackRestrictions"].get(gift) == "Gift excluded from batch editing"
            host.api("world", Value="house-store", ID=residents[0], Other=buildings[0], Target=loose["ID"])
            host.stop()
            host.start()
            saved = host.api("world", Value="inspect", Other=loose["ID"])
            assert saved["House"] == buildings[0] and saved["Owner"] == residents[0]
            accounting = host.api("world", Value="list")["Accounting"]
            assert (accounting["Stored"], accounting["StoredSlots"]) == (204, 203), accounting
            print(f"Published v{previous} upgraded with four residents, six buildings and 203 original possessions. Storage accepted the next item and retained it after restart.")
        finally:
            host.close()


if __name__ == "__main__":
    run(*sys.argv[1:])
