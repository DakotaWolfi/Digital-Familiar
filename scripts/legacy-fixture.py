#!/usr/bin/env python3
"""Fetch a released fixture and verify its pinned checksum before execution."""
import hashlib
import io
import os
import platform
from pathlib import Path
import sys
import time
import urllib.error
import urllib.request
import uuid
from zipfile import ZipFile

windows=os.name=="nt"
name="Windows-x64" if windows else "Linux"
version=sys.argv[2] if len(sys.argv)>2 else "0.1.0"
hashes={
 "0.4.10":("26f648a0b25004d2f3a7433e1e1b0af736c872c3bf9055df769bba464b9ee3f4","0cd88ac26a72fe90aaf3c2b26009913839cba6407a53bf4d4fcbccb79f9164a0"),
 "0.4.9":("253556edbab28c41417b6703466d837adb5184cfce16b8f6aeb10dc94b005eef","fbc207d4ad7e7bb6535ab89283b6a4be287dd4de10fef171e4b69aa6d980409f"),
 "0.4.8.2":("f749087eb6a9348b5610876725d98b90738dd485633edcd3dadfbe855b42ff19","42f075b7e91e07fd4dae943affd80616b732619124b43ccbb5847e193ef3fe4a"),
 "0.4.8.1":("400ea77a5ef0299b1a450792eff58f061a231cdcff01d6c3126c0e96c7c043d0","ce2a26c829b67dd6c55dbe746f677285464c1526e40d792a167f73dae7c3cfac"),
 "0.4.8":("17220b833fc4ba42528575d5c87a28c1b6b20fc5085ca98cb32a36ba44225a83","6fedded29985947b7be76ad13f0589c3aaadc493b309aef9b5c564af22877c88"),
 "0.4.7.2":("6ad020cf9973e91e16066c6b28fa64ee4e6de2c0da2d2de7b66c955e580910eb","91e4f4b653bef1fdb24628ae7b4d29ee3cbaf1c265a1feb15786d73e11feb881"),
 "0.4.7.1":("dc676350f6a4c78f7c5fbe2f64ef475c3bf1062e845470c36e1e4884fbb17537","5e5bb4fa23a4ce8af965723222192ccf71e936c23c8b0d81c95619ba746f9daa"),
 "0.4.7":("62704805621f63c2013f7ad11a4729aca4d0c5491ab61a5e2a5ed92080c59d43","e6c75ec202eb1273919256c5be7b718e84c1e164e9a8c4cde037149bc07b0acc"),
 "0.4.6":("1b71449c594fb1833d32b06640eac2447be975f3179c1dcebf4a6968fbe64e0c","3bd1df4e58ec556f3511315979145b35faa5eb095d4faa0132bf832d7d470b8a"),
 "0.4.5":("4d59a606660e2e7e85327a69f631dedd78d02250465c13aba732089e0ecee70c","2ab64102877cd654e72354aabbedd37b1f074e7dd0dc96757c4ab31750366a0b"),
 "0.4.4":("fae7939ef6ce4dabfa19a00e4517e11972e7d4dd2f6426d5195defee64139a6c","032c0d380ee322e4b4ea892a9e438c980b75ff5115ad6a150ebc69357a0d42ab"),
 "0.4.3":("f9d1509eb6ce7680ee80683d17970869b276e7838849fe26cce234603e77abc2","6b590d318ca3d8f198c6e0a9007882c7a4795a19bdfa799e066373d1c9595d26"),
 "0.4.2":("ae0c3b8a86570a57d77889b2974529c21eb97ea36fcb46548cabc2474a636b46","ce97df60743baca530137c053f8d2334f0dad655395010b1e0cdc1bff71063f2"),
 "0.4.1":("627e1d66ebfd2145409fcfb73f052bc9c58ddada4928d6910ed0ed5f09a598d4","d09fe186200c1c3b160cd46f1aecda6919aa4375d32cac200462e081c7a37f50"),
 "0.4.0":("eb277622129b320f9021c88a3d013eaaee35cc44158cef4ed574fbed3344823c","0a29a4aa8c01dd8b0fb849da634239f4937fff2694e6975525740347533e8fa0"),
 "0.3.1":("a900dee18c7eda76d534f8f5b53fd2977c6ca149aa8f72fcaa716d07be09e783","1b2d1092ca82a59361bffa71bae9bf9c33ea0b45648578bfda80aad6014c74f2"),
 "0.3.0":("61a37bc97a5cd4830034e466830c558709ec25c050aeb846b2a777818b9c2f3b","a29a89f21824f657b50927c6d20134de4f121f938a960e17ffd772e6feb331e5"),
 "0.2.1":("33731d1cd938c66e49361a0f4d79e9e33357b34e531e9f2a01b18d94e67af432","b9d968005d5c445d877a98e3436bff3c5a0f55c8bfe66f9bab0c0e2a55c12ebd"),
 "0.1.0":("d792590d2a0fba7f8f6497970b5819e623f9f14d5bef740667073c3d52af625b","89c1215552ab59e3a5a5cd6d1cbdc2204c0af01c29cb845d7fbd93e7ec4e05ea"),
 "0.2.0":("f0259bbf7b265afac1706924480718ee43bd7a31843905035f67be21c337821d","69eea92d34ae3ea9b791e656503331683b50737e223dad3064732a53069826b4"),
}
expected=hashes[version][0 if windows else 1]
url=f"https://github.com/DakotaWolfi/Digital-Familiar/releases/download/v{version}/Digital-Familiar-{version}-{name}.zip"
for attempt in range(3):
    # GitHub redirects to a short-lived URL. A cached redirect can outlive it.
    try:
        with urllib.request.urlopen(f"{url}?fixture={uuid.uuid4().hex}", timeout=90) as response:
            data = response.read()
        break
    except urllib.error.HTTPError as error:
        if attempt == 2 or error.code not in {502, 503, 504, 618}:
            raise
        time.sleep(2)
if hashlib.sha256(data).hexdigest()!=expected:raise SystemExit("released fixture checksum mismatch")
with ZipFile(io.BytesIO(data)) as archive:
    arch="arm64" if platform.machine().lower() in {"arm64","aarch64"} else "amd64"
    binary=archive.read("familiar-cli.exe" if windows else "familiar-linux-"+arch)
out=Path(sys.argv[1]);out.write_bytes(binary);out.chmod(0o755)
