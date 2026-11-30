#!/usr/bin/env python3
"""Run Go hosts against a local PHP/MySQL travel portal over fixture TLS."""

import argparse
import contextlib
import http.client
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
import os
from pathlib import Path
import ssl
import subprocess
import tempfile
import threading
import time

from demo import Device


class LocalTLS(ThreadingHTTPServer):
    daemon_threads = True

    def __init__(self, cert, key, upstream):
        super().__init__(("127.0.0.1", 0), Relay)
        self.upstream = upstream
        self.drop = ""
        self.offline = False
        self.lock = threading.Lock()
        tls = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
        tls.load_cert_chain(cert, key)
        self.socket = tls.wrap_socket(self.socket, server_side=True)


class Relay(BaseHTTPRequestHandler):
    def log_message(self, *args):
        return

    def do_POST(self):
        data = self.rfile.read(int(self.headers["Content-Length"]))
        if self.server.offline:
            self.close_connection = True
            return
        conn = http.client.HTTPConnection("127.0.0.1", self.server.upstream, timeout=5)
        try:
            conn.request("POST", self.path, data, {
                "Authorization": self.headers["Authorization"], "Content-Type": "application/json",
            })
            response = conn.getresponse()
            content = response.read()
            with self.server.lock:
                if self.server.drop == json.loads(data)["op"]:
                    self.server.drop = ""
                    self.close_connection = True
                    return
            self.send_response(response.status)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(content)))
            self.end_headers()
            self.wfile.write(content)
        finally:
            conn.close()


def local_ids(host):
    return {v["ID"] for v in host.api("status")["Residents"]}


def sync(host):
    for _ in range(12):
        try:
            host.api("global-sync")
            return
        except RuntimeError as err:
            if "communication in progress" not in str(err):
                raise
            time.sleep(.12)
    raise AssertionError("hub did not release its client lock")


def find(host, trip):
    sync(host)
    states = [t for t in host.api("global-status")["Owned"] or [] if t["id"] == trip]
    assert len(states) == 1
    return states[0]


def wait_value(fn):
    for _ in range(18):
        result = fn()
        if result:
            return result
        time.sleep(.2)
    raise AssertionError("expected local state was not reached")


def expect_error(fn, text):
    try:
        fn()
    except (RuntimeError, OSError) as error:
        assert text in str(error)
    else:
        raise AssertionError("expected an actionable failure")


def run(args):
    keys = json.loads(args.keys.read_text())
    with tempfile.TemporaryDirectory(prefix="df-global-fixture-") as root, contextlib.ExitStack() as close:
        root = Path(root)
        cert, key = root / "cert.pem", root / "key.pem"
        subprocess.run(["openssl", "req", "-newkey", "rsa:2048", "-nodes", "-x509", "-days", "1",
                        "-subj", "/CN=fixture", "-addext", "subjectAltName=IP:127.0.0.1",
                        "-keyout", str(key), "-out", str(cert)], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, check=True)
        proxy = LocalTLS(cert, key, args.php_port)
        thread = threading.Thread(target=proxy.serve_forever, daemon=True)
        thread.start()
        close.callback(proxy.server_close)
        close.callback(proxy.shutdown)
        os.environ["SSL_CERT_FILE"] = str(cert)
        url = "https://127.0.0.1:" + str(proxy.server_port)
        command = [str(args.binary.resolve())]
        home = Device(root, "Home", "desktop", command)
        guest = Device(root, "Guest habitat", "portable", command)
        alt = Device(root, "Household standby", "sanctuary", command)
        for host in (home, guest, alt):
            close.callback(host.close)
        alt.api("join", Invitation=home.api("invite"))
        for host, name in ((home, "owner_a"), (alt, "owner_a"), (guest, "owner_b")):
            host.api("global-enroll", Target=url, Text=keys[name])
            sync(host)
        guest.api("global-settings", Value="hosting", Reserve=True)
        sync(guest)
        first = home.api("create", Name="Traveller")["ID"]
        local = home.api("create", Name="Housemate")["ID"]
        guide = guest.api("create", Name="Local guide")["ID"]
        home.api("remember", ID=first, Text="Private checkpoint detail", Value="private")
        home.api("interact", ID=first, Other=local, Value="greet")
        original = home.api("get", ID=first)
        assert home.api("global-directory")[0]["host"] == guest.id

        proxy.drop = "depart"
        expect_error(lambda: home.api("global-depart", ID=first, Target=guest.id, Value="15"), "cannot reach")
        assert first not in local_ids(home)
        assert home.api("global-status")["Pending"] == 1
        home.stop()
        home.start()
        sync(home)
        sync(guest)
        guest_status = guest.api("global-status")
        trip = guest_status["Guests"][0]["id"]
        assert guest_status["Guests"][0]["state"] == "visiting"
        assert first not in local_ids(home) | local_ids(guest)
        assert "Private checkpoint detail" not in json.dumps(guest_status)
        assert "Private checkpoint detail" not in (guest.path/"host.json").read_text()
        guest.api("global-gesture", ID=trip, Other=guide, Value="souvenir")
        sync(guest)
        sync(guest)

        assert home.api("evacuate", Value="persist")["SafeShutdown"]
        home.stop()
        assert guest.api("evacuate", Value="persist")["SafeShutdown"]
        waiting = find(alt, trip)
        assert waiting["state"] == "waiting" and not waiting["home_online"]
        assert first not in local_ids(alt)
        guest.api("resume")
        home.start()
        assert wait_value(lambda: (sync(home),first in local_ids(home))[1])
        returned = home.api("get", ID=first)
        assert returned["Epoch"] > original["Epoch"]
        assert returned["Memories"][:len(original["Memories"])] == original["Memories"]
        assert returned["Relationships"][local] == original["Relationships"][local]
        assert returned["Home"] == original["Home"]
        assert any(m["Kind"] == "travel" for m in returned["Memories"])
        recovered_items = json.dumps(returned["Preferences"])
        assert "Travel keepsake" in recovered_items
        print("Dropped departure reply, restart, privacy, graceful surrender and offline-home recovery passed.")

        sync(guest)
        second = home.api("global-depart", ID=first, Target=guest.id, Value="15")
        sync(guest)
        assert guest.api("global-status")["Guests"][0]["state"] == "visiting"
        sync(guest)
        proxy.offline = True
        assert not guest.api("evacuate", Value="persist")["SafeShutdown"]
        guest.process.kill()
        guest.process.wait(5)
        guest.process = None
        expect_error(lambda: home.api("global-sync"), "cannot reach")
        assert local in local_ids(home) and first not in local_ids(home)
        proxy.offline = False
        sql = "UPDATE trips SET lease=UNIX_TIMESTAMP()-1 WHERE id='" + second["id"] + "'"
        subprocess.run([args.mysql, "--no-defaults", "-h127.0.0.1", f"-P{args.mysql_port}",
                        "-uroot", args.database, "-e", sql], check=True)
        proxy.drop = "commit-return"
        expect_error(lambda: home.api("global-sync"), "cannot reach")
        assert first not in local_ids(home)
        home.stop()
        home.start()
        sync(home)
        assert first in local_ids(home)
        guest.start()
        sync(guest)
        assert first not in local_ids(guest) and trip not in guest.api("global-status")["GuestActivities"]
        assert find(alt, second["id"])["acknowledged"]
        print("Hub outage, abrupt guest failure, fencing, dropped return commit and home journal recovery passed.")


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--binary", required=True, type=Path)
    p.add_argument("--keys", required=True, type=Path)
    p.add_argument("--php-port", type=int, default=48047)
    p.add_argument("--mysql", default="mysql")
    p.add_argument("--mysql-port", type=int, default=43306)
    p.add_argument("--database", default="travel_v047")
    run(p.parse_args())


if __name__ == "__main__":
    main()
