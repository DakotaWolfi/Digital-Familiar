#!/usr/bin/env python3
"""Check a real backend stop and restart without evacuating its resident."""
from pathlib import Path
import os
import sys
import tempfile
import time
import urllib.error

from demo import Device


with tempfile.TemporaryDirectory() as tmp:
    # GitHub's Linux runner may itself be a systemd service. This fixture owns
    # its child process directly, so do not inherit the runner's service marker.
    os.environ.pop("INVOCATION_ID", None)
    host = Device(Path(tmp), "Local restart", "desktop", [str(Path(sys.argv[1]).resolve())])
    relaunched = False
    try:
        resident = host.api("create", Name="Familiar who stays home")["ID"]
        host.api("world", Value="pause-world")
        fragment = host.api("world", Value="pixel-generate", Name="8", X=300, Y=450)
        before = host.api("get", ID=resident)
        local = dict(Text="manage this local application")
        host.api("local-application", Value="restart", **local)
        assert host.process.wait(12) == 0
        for _ in range(120):
            try:
                live = host.api("status")
                relaunched = True
                break
            except (urllib.error.URLError, TimeoutError):
                time.sleep(.1)
        assert relaunched, "replacement runtime did not start on the original endpoint"
        assert live["Host"]["ID"] == host.id
        assert host.api("get", ID=resident) == before
        assert host.api("world", Value="inspect", Other=fragment["ID"])["Pixels"] == fragment["Pixels"]
        assert live["WorldPaused"]
        print("Runtime restarted on the same endpoint with the same identity, resident, RGB bytes, and simulation state.")
    finally:
        try:
            if relaunched:
                host.api("local-application", Value="stop", **local)
                for _ in range(100):
                    try:
                        host.api("status")
                    except (urllib.error.URLError, TimeoutError):
                        break
                    time.sleep(.1)
                else:
                    raise RuntimeError("replacement runtime did not stop")
        finally:
            host.close()
