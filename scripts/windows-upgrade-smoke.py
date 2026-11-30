#!/usr/bin/env python3
"""Exercise the distributed upgrade helper with a v0.1 process and three disposable residents."""
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import json
from demo import Device

def run(legacy, products):
    root = Path(__file__).resolve().parents[1]
    with tempfile.TemporaryDirectory() as temp:
        folder = Path(temp)
        old = folder / "v01"
        new = folder / "v02"
        old.mkdir()
        new.mkdir()
        shutil.copyfile(legacy, old / "familiar-cli.exe")
        for exe in ["Familiar.exe", "familiar-cli.exe"]:
            shutil.copyfile(Path(products) / exe, new / exe)
        script = new / "Upgrade-Familiar.ps1"
        shutil.copyfile(root / "packaging" / script.name, script)
        pc = Device(folder, "Household test", "desktop", [str(old / "familiar-cli.exe")])
        try:
            made = [pc.api("create", Name=name)["ID"] for name in ("Juniper", "Dawn", "Frost")]
            before = {i:pc.api("get", ID=i) for i in made}
            bootstrap=pc.path/".familiar-upgrade-fixture.ps1"
            shutil.copyfile(script,bootstrap)
            subprocess.run(["powershell.exe","-NoProfile","-ExecutionPolicy","RemoteSigned","-File",str(bootstrap),"-StateDir",str(pc.path),"-ApplicationDir",str(new),"-RemoveBootstrap","-NoGui"], check=True, timeout=40)
            assert not bootstrap.exists()
            assert len(list((pc.path/"update-backups").glob("legacy-*.json")))==1
            pc.ep = json.loads((pc.path/"control.json").read_text())
            assert pc.api("status")["Host"]["ID"] == pc.id
            assert pc.api("status")["Current"] == 3 and pc.api("status")["Version"]==(root/"VERSION").read_text().strip()
            assert all(pc.api("get", ID=i) == before[i] for i in made)
            print("Packaged PowerShell upgrade preserved the existing live host and three complete resident records.")
        finally:
            pc.close()
            # Restrict process cleanup to this test's uniquely named temporary directory.
            import os
            ep=json.loads((pc.path/"control.json").read_text())
            port=str(int(ep["URL"].rsplit(":",1)[1]))
            env=dict(os.environ,FAMILIAR_TEST_PORT=port,FAMILIAR_TEST_BINARY=str(new/"familiar-cli.exe"))
            script = """
                $s = Get-NetTCPConnection -State Listen -LocalPort $env:FAMILIAR_TEST_PORT -ErrorAction SilentlyContinue | Where-Object LocalAddress -EQ '127.0.0.1' | Select-Object -First 1
                if ($s) {
                    $p = Get-Process -Id $s.OwningProcess
                    if ($p.ProcessName -ne 'familiar-cli' -or (Get-FileHash $p.Path).Hash -ne (Get-FileHash $env:FAMILIAR_TEST_BINARY).Hash) { throw 'Unexpected test listener' }
                    $p.Kill()
                    if (!$p.WaitForExit(9000)) { throw 'Test host did not close' }
                }
            """
            subprocess.run(["pwsh","-NoProfile","-Command",script],env=env,check=True,timeout=20)

if __name__ == "__main__":
    run(*sys.argv[1:3])
