#!/usr/bin/env python3
"""Reopen a populated household from a published or merged runtime."""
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
        peer = None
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
            if previous in {"0.4.11", "0.4.12", "0.4.13"}:
                peer = Device(Path(work), "Portable fixture", "portable", [str(Path(old).resolve())])
                peer.api("join", Invitation=host.api("invite"))
                config = host.api("config")
                config["MaxResidents"] = 5
                host.api("configure", Settings=config)
                traveller = host.api("create", Name="Traveller")["ID"]
                host.api("reserve", ID=traveller)
                assert host.api("migrate", ID=traveller, Target=peer.id)["Ready"]
                original_traveller = peer.api("get", ID=traveller)
                assert traveller in host.api("status")["Reserved"]
            before = {fid: host.api("get", ID=fid) for fid in residents}
            original_host = host.id
            host.stop()
            statefile = host.path / "host.json"
            state = json.loads(statefile.read_bytes())
            now = int(time.time())
            originals = {}
            crystal_ids = []
            mosaic_ids = []
            legacy_painting = None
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
                    if previous in {"0.4.11", "0.4.12", "0.4.13"} and i == 0:
                        if n in (1, 2):
                            toy.update(Kind="pixel", Name=f"Original fragment {n}", PixelSize=8, PixelSource="fixture",
                                       Pixels="".join(f"{v:02x}805{n}" for v in range(64)))
                            mosaic_ids.append(oid)
                        if n == 4:
                            toy.update(Pinned=True, Gift=True, ResourceOrigin="pre-upgrade gift")
                    if previous == "0.4.13" and i == 0 and n == 5:
                        toy.update(Kind="painting", Name="Original painting", PixelSize=16,
                                   PixelSource="original painting", Pixels="010307" + "000000" * 255)
                        legacy_painting = oid
                    if previous == "0.4.10" and i == 0 and n in (3, 6, 9):
                        toy.update(Kind="crystal", Owner=residents[n//3-1], ResourceOrigin=f"museum-{n}")
                        if n == 9:
                            toy["Gift"] = True
                        crystal_ids.append(oid)
                    originals[oid] = toy
            loose = {"ID": uuid4().hex, "Kind": "ball", "Owner": residents[0], "Host": original_host,
                     "State": "available", "X": 250, "Y": 720, "Created": now, "Durability": 100}
            state["Objects"] = {**originals, loose["ID"]: loose}
            if mosaic_ids:
                state["Artworks"] = {"original-artwork": {
                    "ID": "original-artwork", "House": buildings[0], "Owner": residents[0],
                    "Name": "Original mosaic", "Fragments": mosaic_ids,
                }}
            if legacy_painting:
                state["Pigments"] = [1000, 2000, 3000]
                state["Community"] = {"Limit": 2, "Autonomous": False}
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
            if peer:
                assert traveller in host.api("status")["Reserved"]
                assert peer.api("get", ID=traveller) == original_traveller
            assert all(host.api("get", ID=fid) == before[fid] for fid in residents)
            world = host.api("world", Value="list")
            assert {p["ID"] for p in world["Projects"]} == set(buildings)
            objects = {o["ID"]: o for o in world["Objects"]}
            assert set(objects) == set(baseline)
            for oid in originals:
                retained = ("Owner", "Host", "House", "Kind", "Pixels", "PixelSource", "Improvement", "ResourceOrigin", "Gift", "Pinned", "Stack")
                assert {k: objects[oid].get(k) for k in retained} == {k: baseline[oid].get(k) for k in retained}, oid
            view = host.api("world", Value="house", Other=buildings[0])
            space = view["Space"]
            assert (space["Storage"], space["Furniture"], space["Stored"]) == (72, 1, 38), space
            if mosaic_ids:
                assert len(view["Artwork"]) == 1
                saved = view["Artwork"][0]
                assert saved["ID"] == "original-artwork" and saved["Fragments"] == mosaic_ids and saved["Owner"] == residents[0]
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
            if peer:
                assert traveller in host.api("status")["Reserved"]
                assert peer.api("return-home", ID=traveller)["Ready"]
                returned = host.api("get", ID=traveller)
                assert returned["Home"] == original_host and returned["Epoch"] == original_traveller["Epoch"] + 1
                assert peer.api("status")["Current"] == 0
            if legacy_painting:
                view = host.api("world", Value="house", Other=buildings[0])
                assert view["Pigments"] == [1000, 2000, 3000] and view["PigmentRemainder"] == [0, 0, 0]
                assert host.api("world", Value="community")["Settings"]["Limit"] == 2
                assert host.api("world", Value="pigment-recycle", ID=residents[0], Target=legacy_painting,
                                Text="recycle painting into pigments", Reserve=True) == [1001, 2003, 3007]
                assert host.api("world", Value="house", Other=buildings[0])["Artwork"][0]["Fragments"] == mosaic_ids
            print(f"v{previous} upgraded with four residents, six buildings and 203 original possessions. Storage accepted the next item and retained it after restart.")
            if peer:
                print("The original mosaic, pinned gift and active home reservation survived the upgrade. The traveller returned with its custody epoch advanced.")
        finally:
            if peer:
                peer.close()
            host.close()


if __name__ == "__main__":
    run(*sys.argv[1:])
