#!/usr/bin/env python3
"""Exercise four independent host processes over authenticated TCP in temporary directories."""
import argparse
import contextlib
import json
import os
from pathlib import Path
import socket
import subprocess
import sys
import tempfile
import time
import urllib.request
import urllib.error

opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))

def port():
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        return sock.getsockname()[1]

class Device:
    def __init__(self, root, name, role, command):
        self.path = root / name
        self.path.mkdir()
        self.name, self.role, self.command = name, role, command
        self.port = port()
        self.process = None
        self.log = (self.path / 'test-output.log').open('ab')
        self.start()
        # Declare fixture capacity explicitly. Booting four emulated hosts can briefly
        # reduce an automatic recommendation to one even when both residents fit.
        config = self.api("config")
        config.update(AutoCapacity=False, MaxResidents=4)
        self.api("configure", Settings=config)

    def start(self):
        directory = str(self.path)
        if os.name != "nt" and any("wine" in Path(str(s)).name.lower() for s in self.command[:-1]):
            directory = "Z:" + directory.replace("/", "\\")
        self.process = subprocess.Popen([*self.command, "--dir", directory, "serve",
            "--name", self.name, "--role", self.role, "--listen", "127.0.0.1:" + str(self.port)],
            stdout=self.log, stderr=self.log)
        for _ in range(250):
            if self.process.poll() is not None:
                raise RuntimeError(self.name + " failed: " + (self.path / 'test-output.log').read_text(errors='replace')[-1000:])
            try:
                self.ep = json.loads((self.path / "control.json").read_text())
                self.id = self.api("status")["Host"]["ID"]
                return
            except (OSError, ValueError):
                time.sleep(.08)
        raise RuntimeError(self.name + " did not start")

    def api(self, action, **fields):
        req = urllib.request.Request(self.ep["URL"] + "/local",
            data=json.dumps({"Action":action, **fields}).encode(),
            headers={"Authorization":"Bearer " + self.ep["Token"], "Content-Type":"application/json"})
        try:
            with opener.open(req, timeout=40) as r:
                return json.load(r)["Data"]
        except urllib.error.HTTPError as e:
            raise RuntimeError(f"{self.name} {action}: {e.read().decode(errors='replace')}") from e

    def stop(self):
        if self.process and self.process.poll() is None:
            self.process.terminate()
            try: self.process.wait(5)
            except subprocess.TimeoutExpired: self.process.kill(); self.process.wait()
        self.process = None

    def close(self):
        self.stop()
        self.log.close()

def run(root, binary, commands, faults):
    with contextlib.ExitStack() as cleanup:
        hosts = []
        for name,role in [("Collar","collar"),("Windows","desktop"),("PT35","portable"),("Android","portable")]:
            device = Device(root,name,role,commands.get(name,[binary]))
            cleanup.callback(device.close)
            hosts.append(device)
        collar,pc,pt,phone = hosts
        print("Runtime targets:", ", ".join(h.name+"="+h.api("status")["Hardware"]["OS"]+"/"+h.api("status")["Hardware"]["Arch"] for h in hosts),flush=True)
        for h in hosts[1:]: h.api("join", Invitation=collar.api("invite"))
        def status(msg): print(msg, flush=True)
        def ready(r):
            assert r['Ready'],r
            return r
        def ids(h): return {v["ID"] for v in h.api("status")["Residents"]}
        def only(fid,expected):
            assert [h.name for h in hosts if h.process and fid in ids(h)] == [expected.name]
        a=collar.api("create",Name="Aster")["ID"]
        b=pc.api("create",Name="Bramble")["ID"]
        collar.api("remember", ID=a, Text="Blue pebble at the demo dock", Value="private")
        status("1–2  Aster on Collar; Bramble on Windows.")
        if faults:
            pc.stop()
            report=collar.api("migrate",ID=a,Target=pc.id)
            assert not report['Ready'] and a in ids(collar)
            pc.start()
            (collar.path/"demo-fault").write_text("after-prepare error")
            report=collar.api("migrate",ID=a,Target=pc.id)
            assert not report['Ready'] and a in ids(collar) and a not in ids(pc),report
            status("     Offline destination and lost PREPARE acknowledgement retained Aster on Collar.")
        ready(collar.api("migrate",ID=a,Target=pc.id)); only(a,pc)
        pc.api("interact",ID=a,Other=b,Value="play");assert ids(pc)=={a,b}
        first=pc.api("get",ID=a);assert first["Relationships"][b]>0
        assert "Blue pebble at the demo dock" not in json.dumps(pc.api("get",ID=b)["Memories"])
        status("3–4  Both residents on Windows; joint play recorded, private discovery isolated.")
        if faults:
            (pc.path/"demo-fault").write_text("after-release exit")
            with contextlib.suppress(OSError): pt.api("migrate",ID=a,Target=pt.id)
            assert pc.process.wait(5)==72
            pc.start();pc.api("recover");only(a,pt)
            status("     Source killed after durable release; restarted journal completed activation.")
        else: ready(pc.api("migrate",ID=a,Target=pt.id))
        assert ids(pc)=={b};status("5–6  Aster on PT35; Bramble still on Windows.")
        assert not ids(collar)
        if faults:
            (pt.path/"demo-fault").write_text("after-commit error")
            report=collar.api("return-home",ID=a)
            assert not report['Ready'];pt.api("recover")
        ready(collar.api("return-home",ID=a));only(a,collar)
        current=collar.api("get",ID=a)
        assert current["Memories"][:len(first["Memories"])]==first["Memories"]
        assert current["ID"]==a and current["Epoch"]==4 and len(current["History"])==3
        status("7–8  Empty Collar requested Return Home; identity, memories and relationship retained.")
        ready(pc.api("migrate",ID=b,Target=phone.id));only(b,phone);assert not ids(pc)
        evacuation=pc.api("evacuate",Value="home");assert evacuation["SafeShutdown"];pc.stop()
        status("9–11 Bramble on Android; Windows empty and safely stopped.")
        for host,fid in [(collar,a),(phone,b)]:
            assert host.api("chat",ID=fid,Text="hello")["Residence"]==host.id
            host.api("remember",ID=fid,Text="Still here after shutdown",Value="private")
        status("12   Both residents interacted and wrote memories with Windows offline.")

def main():
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument("--binary",required=True,help="familiar binary for simulated roles")
    p.add_argument("--commands",help='JSON file mapping a role to its executable argv, e.g. {"Android":["qemu-aarch64","..."]}')
    p.add_argument("--faults",action="store_true",help="requires -tags familiar_demo binaries")
    args=p.parse_args()
    commands=json.loads(Path(args.commands).read_text()) if args.commands else {}
    with tempfile.TemporaryDirectory(prefix="familiar-demo-") as d:
        run(Path(d),str(Path(args.binary).resolve()),commands,args.faults)
if __name__=="__main__": main()
