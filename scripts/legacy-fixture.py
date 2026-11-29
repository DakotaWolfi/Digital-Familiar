#!/usr/bin/env python3
"""Fetch the released v0.1 fixture and verify its public checksum before execution."""
import hashlib
import io
import os
import platform
from pathlib import Path
import sys
import urllib.request
from zipfile import ZipFile

windows=os.name=="nt"
name="Windows-x64" if windows else "Linux"
expected="d792590d2a0fba7f8f6497970b5819e623f9f14d5bef740667073c3d52af625b" if windows else "89c1215552ab59e3a5a5cd6d1cbdc2204c0af01c29cb845d7fbd93e7ec4e05ea"
url="https://github.com/DakotaWolfi/Digital-Familiar/releases/download/v0.1.0/Digital-Familiar-0.1.0-"+name+".zip"
with urllib.request.urlopen(url,timeout=90) as response:data=response.read()
if hashlib.sha256(data).hexdigest()!=expected:raise SystemExit("v0.1 fixture checksum mismatch")
with ZipFile(io.BytesIO(data)) as archive:
    arch="arm64" if platform.machine().lower() in {"arm64","aarch64"} else "amd64"
    binary=archive.read("familiar-cli.exe" if windows else "familiar-linux-"+arch)
out=Path(sys.argv[1]);out.write_bytes(binary);out.chmod(0o755)
