#!/usr/bin/env python3
"""Upgrade a real v0.1 host in place with three synthetic residents and a paired old phone."""
import contextlib
import os
from pathlib import Path
import sys
import tempfile
from demo import Device

def run(old,new,edition="new"):
    with tempfile.TemporaryDirectory() as d,contextlib.ExitStack() as done:
        root=Path(d)
        desktop=Device(root,"Desktop","desktop",[str(Path(old).resolve())]);done.callback(desktop.close)
        phone=Device(root,"Legacy phone","portable",[str(Path(old).resolve())]);done.callback(phone.close)
        phone.api("join",Invitation=desktop.api("invite"))
        ids=[desktop.api("create",Name=n)["ID"] for n in ("Birch","Maple")]
        f=phone.api("create",Name="Willow")["ID"]
        phone.api("remember",ID=f,Text="Synthetic keepsake",Value="private")
        assert phone.api("migrate",ID=f,Target=desktop.id)["Ready"]
        ids.append(f)
        partner=desktop.api("inspect",ID=f)["Life"]["Partner"] if edition=="same" else ""
        desktop.api("interact",ID=f,Other=partner or ids[0],Value="play")
        snapshots={i:desktop.api("get",ID=i) for i in ids}
        old_id=desktop.id;old_peers=desktop.api("status")["Peers"]
        assert desktop.api("evacuate",Value="persist")["SafeShutdown"]
        desktop.stop();old_bytes=(desktop.path/"host.json").read_bytes()
        desktop.command=[str(Path(new).resolve())];desktop.start()
        assert desktop.id==old_id and desktop.api("status")["Current"]==3
        if edition=="new":assert (desktop.path/"host.pre-v020.json").read_bytes()==old_bytes
        assert all(desktop.api("get",ID=i)==s for i,s in snapshots.items())
        assert desktop.api("status")["Peers"]==old_peers
        desktop.api("engage",ID=f,Value="pet")
        assert desktop.api("return-home",ID=f)["Ready"]
        assert phone.api("get",ID=f)["Memories"][:len(snapshots[f]["Memories"])]==snapshots[f]["Memories"]
        assert phone.api("migrate",ID=f,Target=desktop.id)["Ready"]
        assert desktop.api("inspect",ID=f)["Life"]["Affection"]>50
        print("The published earlier runtime upgraded with three residents, stable host ID, pairing and full resident records. A round trip through the earlier runtime preserved living state.")
if __name__=="__main__":run(*sys.argv[1:4])
