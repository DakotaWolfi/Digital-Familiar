#!/usr/bin/env python3
"""Exercise the actual Godot client against a disposable Go host and a restart."""
import argparse
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import time

sys.path.insert(0, str(Path(__file__).resolve().parents[2] / "scripts"))
from demo import Device


def wait_for(path, process):
    deadline = time.monotonic() + 24
    while time.monotonic() < deadline:
        if path.exists():
            return
        if process.poll() is not None:
            break
        time.sleep(0.06)
    raise RuntimeError(f"Godot did not reach {path.name}")


def run(args):
    with tempfile.TemporaryDirectory(prefix="familiar-world-smoke-") as directory:
        root = Path(directory)
        host = Device(root, "Maplebank", "desktop", [str(args.binary.resolve())])
        try:
            host.api("world", Value="settings", Text=json.dumps({
                "Limit": 48, "Discovery": 0, "Carry": 1, "Storage": 16, "Paused": True
            }))
            resident = host.api("create", Name="Maple", Value="fox")
            fid = resident["ID"]
            host.api("remember", ID=fid, Value="private", Text="Only Maple should know this.")
            home = host.api("world", Value="build", Name="den", ID=fid, X=340, Y=390)
            hid = home["ID"]
            # Complete only this disposable construction fixture before the
            # application connects. Godot never sees or opens the save file.
            host.stop()
            state_file = host.path / "host.json"
            state = json.loads(state_file.read_bytes())
            state["Projects"][hid].update(Finished=int(time.time()), Stage=3)
            state_file.write_text(json.dumps(state), encoding="utf-8")
            host.start()
            for kind in ("chest", "crystal"):
                item = host.api("world", Value="place", Name=kind, X=330, Y=420)
                host.api("world", Value="house-store", Other=hid, Target=item["ID"], ID=fid)
                if kind == "chest":
                    host.api("world", Value="house-install", Other=hid, Target=item["ID"], X=550, Y=350)
            old_items = host.api("world", Value="house", Other=hid)["Items"]
            old_resident = host.api("get", ID=fid)
            markers = root / "markers"
            markers.mkdir()
            command = [args.godot, "--headless", "--path", str(Path(__file__).resolve().parents[1]),
                       "--script", "res://tests/smoke.gd", "--", f"--endpoint={host.path / 'control.json'}",
                       f"--markers={markers}"]
            with (root / "godot.log").open("w+", encoding="utf-8") as log:
                process = subprocess.Popen(command, stdout=log, stderr=subprocess.STDOUT)
                try:
                    wait_for(markers / "running", process)
                    host.stop()
                    wait_for(markers / "offline", process)
                    host.start()
                    wait_for(markers / "reconnected", process)
                    assert process.wait(timeout=8) == 0
                finally:
                    if process.poll() is None:
                        process.terminate()
                        process.wait(timeout=5)
                    log.seek(0)
                    output = log.read()
                    print(output, end="")
                assert "SCRIPT ERROR" not in output
            check = host.api("get", ID=fid)
            for key in ("ID", "Epoch", "Home"):
                assert check[key] == old_resident[key], f"{key} changed during restart"
            previous_memories = old_resident["Memories"]
            assert check["Memories"][:len(previous_memories)] == previous_memories
            assert [(m["Kind"], m["Visibility"]) for m in check["Memories"][len(previous_memories):]] == [
                ("pet", "private")
            ], "the only new memory should be the single intentional interaction"
            assert host.api("world", Value="house", Other=hid)["Items"] == old_items
            assert host.api("status")["Current"] == 1
            print("Go host preserved identity, private memory, inventory and authoritative capacity through viewer reconnect.")
        finally:
            host.close()


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--binary", required=True, type=Path)
    parser.add_argument("--godot", default="godot")
    run(parser.parse_args())
