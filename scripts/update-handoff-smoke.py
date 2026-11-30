#!/usr/bin/env python3
"""Run the real detached updater on disposable resident stores with two builds."""
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import time
from demo import Device, port

def run(old, candidate):
    expected_version=(Path(__file__).resolve().parents[1]/"VERSION").read_text().strip()
    target_tag="v"+expected_version
    win=os.name=="nt"
    binary="familiar-cli.exe" if win else "familiar"
    archived="familiar-cli.exe" if win else ("familiar-linux-arm64" if "aarch64" in os.uname().machine else "familiar-linux-amd64")
    with tempfile.TemporaryDirectory() as folder:
        root=Path(folder)
        for mode in ("rollback","success"):
            place=root/mode;place.mkdir()
            previous=place/binary
            shutil.copy2(old,previous)
            pc=Device(place,"fixture","desktop",[str(previous)])
            try:
                peers=[pc.api("create",Name=name)["ID"] for name in ("Willow","Ash","Maple")]
                pc.api("remember",ID=peers[1],Text="fixture memory",Value="private")
                expected={f:pc.api("get",ID=f) for f in peers}
                original_version=pc.api("status")["Version"]
                pc.stop()
                # This fixture emulates a stopped, checkpointed process. The
                # runtime tests separately call the actual locking checkpoint.
                state=pc.path/"host.json"
                data=json.loads(state.read_bytes())
                identities=sorted(f"{f}/{expected[f]['Epoch']}" for f in peers)
                data.update(UpdateLocked=True,UpdateExpected=target_tag,UpdateOriginal=original_version,UpdateHost=pc.id,UpdateResidents=identities,Draining=True)
                state.write_text(json.dumps(data))
                stage=place/"stage";stage.mkdir()
                dest=stage/archived
                shutil.copy2(candidate,dest)
                admin="127.0.0.1:"+str(port())
                plan=stage/"handoff.json"
                checksum=hashlib.sha256(dest.read_bytes()).hexdigest()
                plan.write_text(json.dumps(dict(Old=str(previous),Next=str(dest),Expected=target_tag,
                    Directory=str(pc.path),Host=pc.id,Residents=identities,Admin="http://"+admin,
                    Args=["--dir",str(pc.path),"serve","--admin",admin,"--listen","127.0.0.1:"+str(pc.port)],
                    Hash=checksum if mode=="success" else "0"*64)))
                code=subprocess.run([str(previous),"update-handoff",str(plan)],timeout=45).returncode
                assert (code==0)==(mode=="success"),(mode,code)
                pc.ep=json.loads((pc.path/"control.json").read_text())
                s=pc.api("status")
                assert s["Version"]==(expected_version if mode=="success" else original_version),s["Version"]
                assert s["Host"]["ID"]==pc.id and s["Current"]==3 and not s["Draining"]
                assert all(pc.api("get",ID=f)==expected[f] for f in peers)
                assert not pc.api("update-status")["Locked"]
                assert "completed" in pc.api("update-status")["Result"] if mode=="success" else "failed" in pc.api("update-status")["Result"]
                print(f"{mode}: host UUID, all three familiar UUIDs, epochs and durable records verified.",flush=True)
            finally:
                pc.close()
                # Kill only the process that owns this isolated test listener.
                try:
                    ep=json.loads((pc.path/"control.json").read_text())
                    lp=int(ep["URL"].rsplit(":",1)[1])
                    if win:
                        env=dict(os.environ,FAM_FIXTURE_PORT=str(lp),FAM_FIXTURE_ROOT=str(place))
                        subprocess.run(["pwsh","-NoProfile","-Command",
                         "$p=Get-NetTCPConnection -State Listen -LocalPort $env:FAM_FIXTURE_PORT -ErrorAction SilentlyContinue | Select-Object -First 1;"
                         "if ($p) {$proc=Get-Process -Id $p.OwningProcess;"
                         "if (!$proc.Path.StartsWith($env:FAM_FIXTURE_ROOT,[StringComparison]::OrdinalIgnoreCase)) {throw 'unexpected process'};"
                         "$proc.Kill();$proc.WaitForExit(6000) | Out-Null}"],env=env,check=True,timeout=14)
                    else:
                        import signal
                        for process in Path('/proc').glob('[0-9]*/exe'):
                            try:
                                if process.resolve(strict=True)==previous:os.kill(int(process.parent.name),signal.SIGTERM)
                            except OSError:pass
                        time.sleep(1.2)
                except FileNotFoundError:pass

if __name__=="__main__":run(*sys.argv[1:3])
