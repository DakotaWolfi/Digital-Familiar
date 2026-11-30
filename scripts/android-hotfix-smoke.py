#!/usr/bin/env python3
"""Install the alternate Android package and restore the stopped original host."""
import contextlib
import json
from pathlib import Path
import sys
import tempfile

# Import the existing emulator controls from the executable smoke test.
from runpy import run_path
from demo import Device

android = run_path(str(Path(__file__).with_name("android-smoke.py")))
adb, Phone, until = (android[name] for name in ("adb", "Phone", "until"))
standard = "ch.collarpet.familiar.living"
side_by_side = standard + ".hotfix"


def run(old_apk, new_apk, binary):
    with tempfile.TemporaryDirectory() as folder, contextlib.ExitStack() as cleanup:
        desktop = Device(Path(folder), "Recovery witness", "desktop", [str(Path(binary).resolve())])
        cleanup.callback(desktop.close)
        original = Phone(old_apk, standard)
        cleanup.callback(original.close)
        replacement = Phone(new_apk, side_by_side)
        cleanup.callback(replacement.close)
        assert original.id != replacement.id
        assert "47444" in replacement.api("diagnostics")["Listener"]
        assert "47444" not in original.api("diagnostics")["Listener"]

        gateway = "10.0.2.2:" + str(desktop.port)
        invite = desktop.api("invite")
        original.api("join", Invitation=invite, Target=gateway)
        original.api("test-connection", ID=desktop.id, Target=gateway)
        traveller = original.api("create", Name="Portable resident")["ID"]
        original.api("remember", ID=traveller, Text="Portable fixture memory", Value="private")
        project = original.api("world", Value="build", ID=traveller, Name="den", X=620, Y=740)
        item = original.api("world", Value="place", Name="ball", X=670, Y=740)
        original.api("world", Value="give", ID=traveller, Other=item["ID"])
        original.api("engage", ID=traveller, Value="attention")
        state = original.api("get", ID=traveller)
        assert original.api("migrate", ID=traveller, Target=desktop.id)["Ready"]
        assert original.api("status")["Current"] == 0
        saved_config = original.api("config")
        passphrase = "disposable checkpoint fixture"
        checkpoint = original.api("identity-backup", Reason=passphrase)
        assert checkpoint["Format"] == "digital-familiar:identity-backup:1"

        adb("shell", "am", "force-stop", standard)
        replacement.api("identity-restore", Value="restore empty host", Reason=passphrase, Text=json.dumps(checkpoint))
        adb("shell", "am", "force-stop", side_by_side)
        replacement.start()
        assert replacement.api("status")["Host"]["ID"] == original.id
        assert replacement.api("status")["Draining"]
        replacement.api("identity-activate", Text="activate " + original.id)
        assert replacement.api("config") == saved_config
        assert any(p["ID"] == project["ID"] for p in replacement.api("world", Value="list")["Projects"])
        until("restored Android outbound route", lambda: replacement.api("test-connection", ID=desktop.id, Target=gateway))

        def home_ready():
            options = desktop.api("destinations", ID=traveller)
            entry = next((d for d in options if d["Host"]["ID"] == original.id), None)
            if not entry or not entry["Available"]:
                raise RuntimeError(entry or "The new Android callback has not been registered")
            return True

        until("desktop can reach the restored Android host", home_ready)
        report = desktop.api("return-home", ID=traveller)
        assert report["Ready"], report
        returned = replacement.api("get", ID=traveller)
        assert returned["Home"] == original.id and returned["Epoch"] > state["Epoch"]
        assert returned["Memories"][:len(state["Memories"])] == state["Memories"]
        inventory = replacement.api("world", Value="list", ID=traveller)["Inventory"]
        assert any(entry["ID"] == item["ID"] for entry in inventory)
        assert desktop.api("status")["Current"] == 0
        assert adb("shell", "pm", "path", standard).startswith("package:")
        print("Differently signed side-by-side Android app restored the stopped original host identity, local house and configuration. A resident returned with its memories while the old app remained installed.")


if __name__ == "__main__":
    run(*sys.argv[1:4])
