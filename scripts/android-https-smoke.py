#!/usr/bin/env python3
"""Exercise real APK Android HTTPS plus a separate authenticated TLS fixture."""
import contextlib
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
from pathlib import Path
import runpy
import shlex
import ssl
import subprocess
import sys
import tempfile
import threading

from demo import Device, port

android = runpy.run_path(str(Path(__file__).with_name("android-smoke.py")))
adb, Phone, until = (android[name] for name in ("adb", "Phone", "until"))
PORTAL = "https://df-travel-hub.famosindustries.ch"


class Portal(BaseHTTPRequestHandler):
    def log_message(self, *_):
        pass

    def send_data(self, code, payload):
        data = json.dumps(payload).encode()
        self.send_response(code)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def do_GET(self):
        if self.path != "/health.php" or self.headers.get("Authorization"):
            self.send_data(401, {})
            return
        self.send_data(200, {"service":"digital-familiar-travel-hub","protocol":1,"travel_ready":True})

    def do_POST(self):
        req = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        auth = self.headers.get("Authorization")
        op = req.get("op")
        if self.path != "/api.php" or req.get("v") != 1:
            self.send_data(400, {"v":1,"error":"protocol-mismatch"})
            return
        with self.server.state_lock:
            if op == "enroll" and auth == "Bearer " + self.server.owner:
                self.server.token = req["host_key"]
                data = {"household": "1"*32}
            elif self.server.token and auth == "Bearer " + self.server.token and op == "publish":
                data = {"now": 1}
            elif self.server.token and auth == "Bearer " + self.server.token and op == "poll":
                data = {"owned": [], "offers": []}
            else:
                self.send_data(401, {"v":1,"error":"authentication-required"})
                return
            self.server.calls.add(op)
        self.send_data(200, {"v":1,"data":data})


def native_command(app, command):
    return ["adb", "shell", "run-as", app, "sh", "-c", shlex.quote(command)]


def run(archive):
    with contextlib.ExitStack() as done, tempfile.TemporaryDirectory() as folder:
        phone = Phone(archive)
        done.callback(phone.close)
        api = phone.api("global-test", Target=PORTAL)
        assert api["OK"] and api["HTTP"] == 200 and api["Protocol"] == 1, api
        print("Installed Android foreground runtime reached the public Travel Hub over verified HTTPS.", flush=True)
        home = adb("shell", "run-as", phone.app, "pwd")
        bundle = home + "/files/host/system-trust/roots.pem"
        roots = adb("shell", "run-as", phone.app, "grep", "-c", "BEGIN", bundle)
        assert int(roots) > 0
        base = adb("shell", "pm", "path", phone.app).splitlines()[0].removeprefix("package:")
        executable = str(Path(base).parent / "lib/x86_64/libfamiliar.so")
        # Match the supervisor's environment. The shell's HOME can be absent.
        trust = f"HOME={home}/files SSL_CERT_FILE={bundle} SSL_CERT_DIR={home}/files/host/system-trust"
        native = f"{trust} {executable} travel-hub-test --url {PORTAL}"
        good = subprocess.run(native_command(phone.app, "GODEBUG=netdns=cgo+2 " + native),
                              capture_output=True, text=True, timeout=16)
        assert good.returncode == 0, (good.stdout, good.stderr)
        assert "cgo DNS resolver" in good.stderr, good.stderr
        assert json.loads(good.stdout)["OK"]
        old = subprocess.run(native_command(phone.app, "GODEBUG=netdns=go+2 "+native),
                             capture_output=True, text=True, timeout=16)
        old_report = json.loads(old.stdout)
        assert old.returncode and old_report["Category"] in ("dns", "dns-timeout"), old_report
        print("Forcing the previous pure-Go resolver with the same roots reproduced:", old_report["Category"], flush=True)

        work = Path(folder)
        crt, key = work/"ca.pem", work/"key.pem"
        subprocess.run(["openssl", "req", "-newkey", "rsa:2048", "-nodes", "-x509", "-days", "1",
                        "-subj", "/CN=Digital Familiar local test",
                        "-addext", "subjectAltName=IP:10.0.2.2",
                        "-keyout", str(key), "-out", str(crt)], check=True,
                       stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        server = ThreadingHTTPServer(("127.0.0.1", 0), Portal)
        server.daemon_threads = True
        server.owner = "2"*64
        server.token = ""
        server.calls = set()
        server.state_lock = threading.Lock()
        tls = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
        tls.load_cert_chain(crt, key)
        server.socket = tls.wrap_socket(server.socket, server_side=True)
        threading.Thread(target=server.serve_forever, daemon=True).start()
        done.callback(server.server_close)
        done.callback(server.shutdown)
        address = "https://10.0.2.2:" + str(server.server_port)
        rejected = phone.api("global-test", Target=address)
        assert rejected["Category"] == "tls-verification", rejected
        fixture = home + "/files/test-hub"
        subprocess.run(native_command(phone.app,f"mkdir -p {fixture} && cat > {fixture}/roots.pem"),
                       input=crt.read_bytes(), check=True)
        process = subprocess.Popen(native_command(phone.app,
                    f"echo $$ > {fixture}/pid; export HOME={home}/files SSL_CERT_FILE={fixture}/roots.pem SSL_CERT_DIR={fixture}; "
                    f"exec {executable} --dir {fixture} serve --listen 127.0.0.1:0"),
                    stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
        done.callback(process.terminate)
        ep = until("Android TLS fixture host",lambda:json.loads(adb("shell","run-as",phone.app,"cat",fixture+"/control.json")))
        pid = adb("shell","run-as",phone.app,"cat",fixture+"/pid")
        assert pid.isdecimal()
        done.callback(adb,"shell","run-as",phone.app,"kill","-TERM",pid)
        local = port()
        adb("forward","tcp:"+str(local),"tcp:"+ep["URL"].rsplit(":",1)[1])
        done.callback(adb,"forward","--remove","tcp:"+str(local))
        fixture_host = type("FixtureHost", (), {"api":Device.api})()
        fixture_host.name = "Android HTTPS fixture"
        fixture_host.ep = dict(ep, URL=f"http://127.0.0.1:{local}")
        assert fixture_host.api("global-test", Target=address)["OK"]
        fixture_host.api("global-enroll", Target=address, Text=server.owner)
        fixture_host.api("global-sync")
        assert {"enroll", "publish", "poll"} <= server.calls
        print("Android rejected an untrusted TLS certificate and completed enrollment and authenticated API calls with explicit fixture trust.")


if __name__ == "__main__":
    run(sys.argv[1])
