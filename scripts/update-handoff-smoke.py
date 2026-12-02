#!/usr/bin/env python3
"""Run the real detached updater on disposable resident stores with two builds."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import time
from demo import Device, port

def create_service_double(place):
    bin_dir=place/"service-bin"
    bin_dir.mkdir()
    command=bin_dir/"systemctl"
    command.write_text("""#!/usr/bin/env python3
import json, os, signal, subprocess, sys
from pathlib import Path
args=sys.argv[1:]
if len(args)!=4 or args[0]!="--user" or args[2]!="--" or args[3]!=os.environ["DF_UNIT"]:
    raise SystemExit(2)
action=args[1]
pid_file=Path(os.environ["DF_PID"])
with open(os.environ["DF_ACTIONS"],"a") as log:
    print(action,args[3],file=log)
if action=="stop":
    try:
        os.kill(int(pid_file.read_text()),signal.SIGTERM)
        pid_file.unlink()
    except (ProcessLookupError,FileNotFoundError):
        pass
elif action=="start":
    launch=json.loads(os.environ["DF_LAUNCH"])
    with open(os.environ["DF_LOG"],"ab") as log:
        proc=subprocess.Popen(launch,stdin=subprocess.DEVNULL,stdout=log,stderr=log,start_new_session=True)
    pid_file.write_text(str(proc.pid))
else:
    raise SystemExit(3)
""")
    command.chmod(0o755)
    return bin_dir


def run(old, candidate, service_helper=None):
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
                pc.api("world",Value="settings",Text='{"Limit":48,"Discovery":0,"Carry":1,"Storage":16,"Autonomous":false,"Paused":true}')
                project=pc.api("world",Value="build",ID=peers[1],Name="den",X=630,Y=735)
                toy=pc.api("world",Value="place",Name="ball",X=660,Y=735)
                pc.api("world",Value="give",ID=peers[1],Other=toy["ID"])
                cfg=pc.api("config")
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
                data=dict(Old=str(previous),Next=str(dest),Expected=target_tag,
                    Directory=str(pc.path),Host=pc.id,Residents=identities,Admin="http://"+admin,
                    Args=["--dir",str(pc.path),"serve","--admin",admin,"--listen","127.0.0.1:"+str(pc.port)],
                    Previous=original_version,Hash=checksum if mode=="success" else "0"*64)
                env=dict(os.environ)
                helper=previous
                if service_helper:
                    unit="pt35-familiar@living.service"
                    data.update(Systemd=True,Unit=unit)
                    bin_dir=create_service_double(place)
                    env.update(PATH=str(bin_dir)+os.pathsep+env["PATH"], DF_UNIT=unit,
                        DF_PID=str(place/"service.pid"), DF_ACTIONS=str(place/"service-actions.log"),
                        DF_LAUNCH=json.dumps([str(previous),*data["Args"]]), DF_LOG=str(place/"service.log"))
                    helper=service_helper
                plan.write_text(json.dumps(data))
                code=subprocess.run([str(helper),"update-handoff",str(plan)],env=env,timeout=45).returncode
                if service_helper:
                    actions=(place/"service-actions.log").read_text().splitlines()
                    assert actions[0]==f"stop {unit}" and actions[-1]==f"start {unit}",actions
                assert (code==0)==(mode=="success"),(mode,code)
                pc.ep=json.loads((pc.path/"control.json").read_text())
                s=pc.api("status")
                assert s["Version"]==(expected_version if mode=="success" else original_version),s["Version"]
                assert s["Host"]["ID"]==pc.id and s["Current"]==3 and not s["Draining"]
                assert all(pc.api("get",ID=f)==expected[f] for f in peers)
                assert pc.api("config")==cfg
                world=pc.api("world",Value="list",ID=peers[1])
                assert any(p["ID"]==project["ID"] and p["Owner"]==peers[1] for p in world["Projects"])
                assert any(item["ID"]==toy["ID"] for item in world["Inventory"])
                assert not pc.api("update-status")["Locked"]
                assert "completed" in pc.api("update-status")["Result"] if mode=="success" else "failed" in pc.api("update-status")["Result"]
                print(f"{mode}: host UUID, all three familiar UUIDs, epochs, house, inventory and configuration verified.",flush=True)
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

if __name__=="__main__":
    parser=argparse.ArgumentParser()
    parser.add_argument("old",type=lambda s:Path(s).resolve())
    parser.add_argument("candidate",type=lambda s:Path(s).resolve())
    parser.add_argument("--service-helper",type=lambda s:Path(s).resolve())
    args=parser.parse_args()
    run(args.old,args.candidate,args.service_helper)
