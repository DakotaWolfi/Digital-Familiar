#!/usr/bin/env python3
"""Check two empty hosts on separate kernel LAN interfaces using only DNS-SD discovery."""
import contextlib
import json
from pathlib import Path
import secrets
import subprocess
import sys
import tempfile
import time

def run(*args, **kwargs):
    return subprocess.run(args, check=True, capture_output=True, **kwargs)

def verify(binary):
    binary = str(Path(binary).resolve())
    suffix = secrets.token_hex(3)
    spaces = ["fa"+suffix, "fb"+suffix]
    with tempfile.TemporaryDirectory() as temp, contextlib.ExitStack() as cleanup:
        devices = []
        for name in spaces:
            run("ip","netns","add",name)
            cleanup.callback(run,"ip","netns","del",name)
        run("ip","link","add",spaces[0],"type","veth","peer","name",spaces[1])
        for n, space in enumerate(spaces):
            ns=["ip","netns","exec",space]
            run("ip","link","set",space,"netns",space)
            run(*ns,"ip","link","set","lo","up")
            run(*ns,"ip","addr","add",f"192.0.2.{11+n}/24","dev",space)
            run(*ns,"ip","link","set",space,"up")
            run(*ns,"ip","route","add","224.0.0.0/4","dev",space)
            # Limit this rule to the isolated test namespace. The legacy discovery
            # channel cannot satisfy this test by accident.
            run(*ns,"iptables","-A","INPUT","-p","udp","--dport","47441","-j","DROP")
            directory=Path(temp)/space
            directory.mkdir()
            devices.append((ns, directory, "desktop" if n==0 else "portable"))
        def start(d):
            ns, folder, role = d
            return subprocess.Popen([*ns,binary,"--dir",str(folder),"serve","--role",role,"--listen",":47440"],stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
        def stop(p):
            p.terminate()
            try:p.wait(8)
            except subprocess.TimeoutExpired:p.kill();p.wait()
        def api(d,action,**fields):
            ns,folder,_=d
            return json.loads(run(*ns,binary,"--dir",str(folder),"request",input=json.dumps(dict(Action=action,**fields)).encode()).stdout)
        def wait(probe,timeout=75):
            deadline=time.monotonic()+timeout
            while time.monotonic()<deadline:
                try:
                    if probe():return
                except (OSError, ValueError, subprocess.CalledProcessError):pass
                time.sleep(.35)
            raise AssertionError("Synthetic LAN condition timed out")
        processes=[start(d) for d in devices]
        for p in processes:cleanup.callback(stop,p)
        wait(lambda:all(api(d,"status") for d in devices))
        invite=api(devices[0],"invite")
        api(devices[1],"join",Invitation=invite,Target="192.0.2.11:47440")
        ids=[api(d,"status")["Host"]["ID"] for d in devices]
        for p in processes:stop(p)
        # Only these newly generated stopped test households are touched. Preserve
        # their keys and remove remembered IPs to require a network advertisement.
        for _,folder,_ in devices:
            state=folder/"host.json"
            doc=json.loads(state.read_bytes());doc["Peers"]={}
            state.write_text(json.dumps(doc))
        for d in devices:cleanup.callback(stop,start(d))
        def advertised():
            for n,d in enumerate(devices):
                peer=next((p for p in api(d,"diagnostics")["Peers"] or [] if p["ID"]==ids[1-n]),None)
                if not peer or not peer["Advertisement"] or not peer["Compatible"] or peer["Slots"]<1:return False
            return True
        wait(advertised)
        for n,d in enumerate(devices):
            assert api(d,"test-connection",ID=ids[1-n])["Host"]["ID"]==ids[1-n]
        print("Both empty hosts discovered signed DNS-SD records across separate LAN interfaces, advertised free slots and authenticated in both directions.")
if __name__=="__main__":
    verify(sys.argv[1])
