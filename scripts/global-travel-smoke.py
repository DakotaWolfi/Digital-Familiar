#!/usr/bin/env python3
"""Run Go hosts against a local PHP/MySQL travel portal over fixture TLS."""

import argparse
import contextlib
import http.client
from http.cookiejar import CookieJar
from urllib.parse import urlencode
from urllib.request import HTTPCookieProcessor, Request, build_opener
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
import os
import re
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
        self.limit_publish_for = ""
        self.limited = 0
        self.offline = False
        self.lock = threading.Lock()
        tls = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
        tls.load_cert_chain(cert, key)
        self.socket = tls.wrap_socket(self.socket, server_side=True)


class Relay(BaseHTTPRequestHandler):
    def log_message(self, *args):
        return

    def do_GET(self):
        assert self.headers.get("Authorization") is None
        self.relay()

    def do_POST(self):
        self.relay(self.rfile.read(int(self.headers["Content-Length"])))

    def relay(self, data=None):
        if self.server.offline:
            self.close_connection = True
            return
        request = json.loads(data) if data else {}
        with self.server.lock:
            if (request.get("op") == "publish" and self.server.limit_publish_for
                    and request.get("label") == self.server.limit_publish_for):
                self.server.limited += 1
                self.server.limit_publish_for = ""
                self.send_response(429)
                self.send_header("Retry-After", "4")
                self.send_header("Content-Length", "0")
                self.end_headers()
                return
        conn = http.client.HTTPConnection("127.0.0.1", self.server.upstream, timeout=5)
        try:
            headers = {}
            if data is not None:
                headers = {"Authorization": self.headers["Authorization"], "Content-Type": "application/json"}
            conn.request(self.command, self.path, data, headers)
            response = conn.getresponse()
            content = response.read()
            with self.server.lock:
                if data and self.server.drop == request["op"]:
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


def hub_api(host, operation, **args):
    # The host's background lease exchange can hold the client for up to 18 seconds.
    deadline = time.monotonic() + 22
    while time.monotonic() < deadline:
        try:
            return host.api(operation, **args)
        except RuntimeError as err:
            if "communication in progress" not in str(err):
                raise
            time.sleep(.2)
    raise AssertionError(f"{operation}: hub did not release its client lock within 22 seconds")


def sync(host):
    return hub_api(host, "global-sync")


def evacuate_safely(host):
    busy = "Travel hub communication in progress. Retry shutdown preparation."
    deadline = time.monotonic() + 22
    while True:
        report = host.api("evacuate", Value="persist")
        if report["SafeShutdown"]:
            return
        blockers = [item for item in report.get("Items") or [] if not item["Ready"]]
        # A healthy shutdown can overlap the scheduled sync that owns the
        # hub lock. All other failures must still stop the test.
        if (time.monotonic() >= deadline or len(blockers) != 1
                or blockers[0]["Phase"] != "hub" or blockers[0]["Detail"] != busy):
            raise AssertionError(f"{host.name} could not safely shut down: {report}")
        time.sleep(.2)


def find(host, trip):
    sync(host)
    states = [t for t in host.api("global-status")["Owned"] or [] if t["id"] == trip]
    assert len(states) == 1
    return states[0]


def wait_value(fn, seconds=4):
    deadline = time.monotonic() + seconds
    while time.monotonic() < deadline:
        result = fn()
        if result:
            return result
        time.sleep(.2)
    raise AssertionError("expected local state was not reached")


def quiet_world(host):
    host.api("world", Value="settings", Text=json.dumps({
        "Limit": 48, "Discovery": 0, "Carry": 1, "Storage": 16, "Autonomous": False,
    }))


def current_guest(host, trip):
    return next(v for v in host.api("status")["Guests"] if v["Guest"]["Trip"] == trip)


def expect_guest_state(host, trip, activity, seconds=40):
    return wait_value(lambda: current_guest(host, trip)["Activity"] == activity, seconds)


def expect_error(fn, text):
    try:
        fn()
    except (RuntimeError, OSError) as error:
        assert text in str(error)
    else:
        raise AssertionError("expected an actionable failure")


def exercise_dashboard_connections(page, host, proxy):
    from playwright.sync_api import expect

    sync(host)
    portal_status = page.locator("#hub-status")
    local_status = page.locator("#hub-local-status")
    heartbeat = page.locator("#hub-admission")
    # Leave focus in an input. Status updates must continue while editing.
    address = page.locator("#hub-url")
    address.focus()
    expect(portal_status).to_contain_text("Travel Hub connection confirmed", timeout=10000)
    expect(heartbeat).to_contain_text("Last published heartbeat")
    before_outage = host.api("global-status")
    assert before_outage["LastSync"] and before_outage["Admission"]["PublishedAt"]

    proxy.offline = True
    try:
        expect_error(lambda: sync(host), "Travel Hub HTTPS connection failed")
        # A background publish can finish after the initial dashboard read.
        # Once the failed sync owns and releases the client, the last published
        # heartbeat is authoritative for the duration of this outage.
        admission = host.api("global-status")["Admission"]
        published = admission["PublishedAt"]
        assert published >= before_outage["Admission"]["PublishedAt"]
        published_text = page.evaluate("seconds => new Date(seconds * 1000).toLocaleString()", published)
        expect(portal_status).to_contain_text("Showing last known trip status", timeout=10000)
        expect(local_status).to_be_hidden()
        expect(heartbeat).to_contain_text("Last published heartbeat " + published_text)
        expect(heartbeat).to_contain_text(
            "Heartbeat accepted visitors" if admission["Accepting"] else "Heartbeat did not accept arrivals")
        expect(heartbeat).to_contain_text(f'{admission["Free"]} slots reported at heartbeat')
        expect(portal_status).to_contain_text("Next automatic sync", timeout=10000)
        assert host.api("global-status")["Admission"] == admission
    finally:
        proxy.offline = False
    expect(portal_status).to_contain_text("Travel Hub connection confirmed", timeout=23000)
    expect(portal_status).not_to_contain_text("Showing last known trip status")
    expect(address).to_be_focused()

    saved_settings = host.api("global-status")
    before = host.ep.copy()
    dashboard_url = page.url
    host.stop()
    page.locator("#hub-test").click()
    expect(page.locator("#hub-test-result")).to_contain_text("local Familiar runtime could not be reached")
    page.locator("#hub-sync").click()
    expect(page.locator("#hub-feedback")).to_contain_text("local Familiar runtime could not be reached")
    expect(local_status).to_contain_text("Read local Travel Hub status")
    expect(portal_status).to_contain_text("Live Travel Hub connectivity is unknown")
    expect(heartbeat).to_contain_text("Last published heartbeat")
    host.start()
    assert host.ep == before
    expect(local_status).to_be_hidden(timeout=12000)
    expect(portal_status).to_contain_text("Travel Hub connection confirmed", timeout=24000)
    assert page.url == dashboard_url
    recovered = host.api("global-status")
    assert all(recovered[key] == saved_settings[key] for key in ("Household", "Accepting", "Automatic"))
    print("Chromium verified distinct portal and local API failures, historical heartbeat, and automatic recovery in the same tab.")


def exercise_dashboard(args, home, guest, keys, url, proxy):
    from playwright.sync_api import expect, sync_playwright

    def submit(page, selector, action):
        for _ in range(8):
            if action == "global-depart":
                page.once("dialog", lambda dialog: dialog.accept())
            with page.expect_response(
                    lambda response: response.url.endswith("/local")
                    and response.request.method == "POST"
                    and response.request.post_data_json.get("Action") == action) as reply:
                page.locator(selector).click()
            result = reply.value.json()
            if not result["Error"]:
                return
            if "communication in progress" not in result["Error"]:
                raise AssertionError(f"{action}: {result['Error']}")
            time.sleep(.3)
        raise AssertionError(f"{action}: host kept its travel lock")

    with sync_playwright() as pw:
        browser = pw.chromium.launch(executable_path=args.chromium, args=["--no-sandbox"])
        pages = []
        errors = []
        for host, name, size in ((home, "owner_a", (1024, 768)), (guest, "owner_b", (390, 810))):
            page = browser.new_page(viewport={"width": size[0], "height": size[1]})
            page.on("pageerror", lambda error: errors.append(str(error)))
            with page.expect_response(lambda response: response.url.endswith("/global-travel.js")) as asset:
                page.goto(host.ep["URL"] + "/?page=travel#key=" + host.ep["Token"])
            assert asset.value.ok and "javascript" in asset.value.headers["content-type"]
            page.locator("#global-hub > summary").click()
            expect(page.locator("#hub-status")).to_contain_text("Host is not enrolled")
            page.locator("#hub-url").fill(url)
            submit(page, "#hub-test", "global-test")
            expect(page.locator("#hub-test-result")).to_have_text("Travel Hub HTTPS and API are ready.")
            page.locator("#hub-key").fill(keys[name])
            submit(page, "#hub-enroll", "global-enroll")
            expect(page.locator("#hub-status")).to_contain_text("Hub enrolled")
            expect(page.locator("#hub-key")).to_have_value("")
            assert page.evaluate("document.documentElement.scrollWidth <= innerWidth")
            pages.append(page)

        owner, destination = pages
        exercise_dashboard_connections(owner, home, proxy)
        traveller = home.api("create", Name="Dashboard traveller", Value="snow-leopard")["ID"]
        collar = dict(Style="cyber", Tag="heart", Primary="#ae5252", Secondary="#644979", Buckle="#eac577", Glow="#66e4db")
        home.api("palette", ID=traveller, Text=json.dumps(collar))
        guide = guest.api("create", Name="Dashboard guide")["ID"]
        quiet_world(guest)
        home.api("remember", ID=traveller, Text="Private dashboard fixture", Value="private")
        with tempfile.TemporaryDirectory() as offline_dir:
            old_home = Device(Path(offline_dir),"Unenrolled home","desktop",home.command)
            try:
                old_home.api("join",Invitation=home.api("invite"))
                home.api("set-home", ID=traveller, Target=old_home.id)
            finally:
                old_home.close()
        original = home.api("get", ID=traveller)
        destination.locator("#hub-accept").check()
        submit(destination, "#hub-save", "global-settings")
        expect(destination.locator("#hub-save")).to_be_enabled()
        assert guest.api("global-status")["Accepting"]
        submit(destination, "#hub-sync", "global-sync")

        submit(owner, "#hub-directory", "global-directory")
        expect(owner.locator("#hub-destination")).to_have_value(guest.id)
        owner.locator("#hub-familiar").select_option(traveller)
        owner.locator("#hub-minutes").fill("15")
        expect_error(lambda: home.api("global-depart", ID=traveller, Target=guest.id), "enroll-home-first")
        expect_error(lambda: home.api("global-depart", ID=traveller, Target=guest.id, Other=original["Home"]), "temporary travel home")
        owner.locator("#hub-temporary-home").check()
        proxy.drop = "depart"
        submit(owner, "#hub-depart", "global-depart")
        expect(owner.locator("#hub-feedback")).to_contain_text("Awaiting hub confirmation")
        sync(home)
        assert traveller not in local_ids(home)
        submit(destination, "#hub-sync", "global-sync")
        expect(destination.locator("#hub-guests")).to_contain_text("Dashboard traveller · Visiting")
        visiting = guest.api("status")["Guests"][0]
        assert visiting["Species"] == "snow-leopard" and visiting["Appearance"] == original["Appearance"] and visiting["Collar"] == collar
        expect(destination.locator("#hub-guests img")).to_have_attribute("src", re.compile(r"/illustrated\.png\?.*species=snow-leopard"))
        expect(destination.locator("#hub-guests")).not_to_contain_text("Private dashboard fixture")
        expect(destination.get_by_role("button", name="Offer virtual keepsake")).to_be_visible()
        destination.locator('#home-navigation [data-page="familiars"]').click()
        destination.locator("#refresh").click()
        expect(destination.locator(".visiting-card")).to_contain_text("Dashboard traveller")
        expect(destination.locator(".visiting-card")).to_contain_text("Fixture A")
        assert destination.locator(".visiting-card .card-destination").count()==0
        trip = guest.api("status")["Guests"][0]["Guest"]["Trip"]
        destination.evaluate("localStorage.setItem('familiar-theme','dark')")
        destination.goto(guest.ep["URL"]+"/?guest="+trip)
        expect(destination.locator("html")).to_have_attribute("data-theme","dark")
        assert destination.evaluate("document.documentElement.scrollWidth <= innerWidth")
        destination.evaluate("localStorage.setItem('familiar-theme','light');applyTheme()")
        expect(destination.locator("html")).to_have_attribute("data-theme","light")
        expect(destination.locator("#guest-heading")).to_contain_text("Dashboard traveller")
        expect(destination.locator("#guest-controls")).to_be_visible()
        guest.api("engage", ID=guide, Value="attention")
        guest.api("world", ID=guide, Value="desktop-place", X=710, Y=820)
        guest.api("world", ID=trip, Value="desktop-place", X=185, Y=620)
        submit(destination, '[data-guest-action="play-together"]', "global-visitor")
        expect(destination.locator("#guest-detail")).to_contain_text("Approaching")
        moving = current_guest(guest, trip)
        resident = next(f for f in guest.api("status")["Residents"] if f["ID"] == guide)
        assert moving["Scene"]["Session"] == resident["Scene"]["Session"] != ""
        expect(destination.locator("#guest-activity")).to_contain_text("playing", timeout=42000)
        expect(destination.locator("#guest-detail")).to_contain_text("Interaction completed")
        wait_value(lambda: current_guest(guest, trip)["Scene"]["Session"] == "", 22)
        destination.goto(guest.ep["URL"]+"/?id="+guide)
        destination.locator("#other").select_option("guest-"+trip)
        submit(destination, "#conversation", "interact")
        expect(destination.locator("#speech")).to_contain_text("Approaching")
        expect_guest_state(guest, trip, "socialising")
        destination.goto(guest.ep["URL"]+"/")
        destination.locator('#home-navigation [data-page="travel"]').click()
        destination.locator("#global-hub > summary").click() if not destination.locator("#global-hub").evaluate("e=>e.open") else None


        submit(owner, "#hub-sync", "global-sync")
        expect(owner.locator("#hub-owned")).to_contain_text("Dashboard traveller · Visiting")
        submit(owner, "#hub-owned button:text-is('Recall')", "global-recall")
        submit(owner, "#hub-sync", "global-sync")
        expect(owner.locator("#hub-owned")).to_contain_text(re.compile("Recall pending|Returned"))
        submit(destination, "#hub-sync", "global-sync")
        owner.locator("#hub-minutes").focus()
        sync(home)
        done = next(t for t in home.api("global-status")["Owned"] if t["id"] == trip)
        assert done["state"] == "done" and done["acknowledged"] and not done["recall"], done
        expect(owner.locator("#hub-owned")).to_contain_text("Dashboard traveller · Returned", timeout=16000)
        expect(owner.locator("#hub-owned")).not_to_contain_text("Recall pending")
        expect(owner.locator("#hub-minutes")).to_be_focused()
        returned = home.api("get", ID=traveller)
        assert returned["Epoch"] > original["Epoch"]
        assert returned["Memories"][:len(original["Memories"])] == original["Memories"]
        assert traveller not in local_ids(guest)
        assert returned["Home"] == original["Home"]
        destination.locator('#home-navigation [data-page="familiars"]').click()
        destination.locator("#refresh").click()
        expect(destination.locator(".visiting-card")).to_have_count(0)
        destination.goto(guest.ep["URL"]+"/habitat.html?guest="+trip)
        expect(destination.locator("#guest-unavailable")).to_be_visible()
        expect(destination.locator("#embedded-pet")).to_be_disabled()
        owner.goto(home.ep["URL"]+"/?id="+traveller+"&home=1")
        expect(owner.locator("#permanent-home")).to_contain_text("Unenrolled home")
        expect(owner.locator("#home-target")).to_have_value(home.id)
        owner.once("dialog",lambda dialog:dialog.accept())
        owner.locator("#sethome").click()
        expect(owner.locator("#permanent-home")).to_contain_text("Online")
        assert home.api("get",ID=traveller)["Home"]==home.id
        assert traveller in home.api("status")["Reserved"]
        assert not errors, errors
        browser.close()
    print("Chromium dashboard verified JavaScript loading, enrolment, hosting, directory, departure, recall and durable return.")


def device_code(url, owner_key, host_id):
    portal=build_opener(HTTPCookieProcessor(CookieJar()))
    def submit(action, **fields):
        with portal.open(url + "/",timeout=8) as page:
            csrf=re.search(r'name="csrf" value="([a-f0-9]{64})"',page.read().decode())[1]
        with portal.open(Request(url+"/",urlencode(dict(csrf=csrf,action=action,**fields)).encode()),timeout=8) as response:
            return response.read().decode()
    submit("login",key=owner_key)
    html=submit("pair-code",host=host_id)
    return re.search(r"It expires in ten minutes.</p><code>([a-f0-9]{64})</code>",html)[1]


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
        if args.dashboard:
            exercise_dashboard(args, home, guest, keys, url, proxy)
            enroll = ((alt, "owner_a"),)
        else:
            enroll = ((home, "owner_a"), (alt, "owner_a"), (guest, "owner_b"))
        for host, name in enroll:
            if args.device_pairing and host is alt:
                code=device_code(f"http://127.0.0.1:{args.php_port}",keys[name],host.id)
                enrolled=host.api("global-pair-device", Target=url, Text=code)
                assert enrolled["Household"]==home.api("global-status")["Household"]
            else:
                host.api("global-enroll", Target=url, Text=keys[name])
            sync(host)
        guest.api("global-settings", Value="hosting", Reserve=True)
        sync(guest)
        first = home.api("create", Name="Traveller")["ID"]
        local = home.api("create", Name="Housemate")["ID"]
        guide = guest.api("create", Name="Local guide")["ID"]
        quiet_world(guest)
        home.api("remember", ID=first, Text="Private checkpoint detail", Value="private")
        home.api("interact", ID=first, Other=local, Value="greet")
        original = home.api("get", ID=first)
        assert home.api("global-directory")[0]["host"] == guest.id

        proxy.drop = "depart"
        pending = home.api("global-depart", ID=first, Target=guest.id, Value="15")
        assert pending["state"] == "pending" and pending["id"]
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
        projected = guest.api("status")["Guests"][0]
        assert projected["Guest"]["Trip"] == trip and projected["Guest"]["Familiar"] == first
        assert guest.api("engage", ID=trip, Value="pet")
        guest.api("world", ID=trip, Value="desktop-hold")
        guest.api("world", ID=trip, Value="desktop-place", X=400, Y=780)
        assert guest.api("status")["Guests"][0]["Position"] == [400, 780]
        expect_error(lambda: guest.api("get", ID=trip), "requires the familiar’s home household")
        carried = guest.api("world", Value="place", Name="ball", X=500, Y=840)["ID"]
        keepsake = guest.api("world", Value="place", Name="wood", X=520, Y=850)["ID"]
        proxy.drop = "experience"
        guest.api("global-visitor", ID=trip, Value="collect", Target=carried)
        assert any(t["ID"] == carried for t in (guest.api("status")["Objects"] or []))
        expect_guest_state(guest, trip, "inspecting object")
        def dropped_experience():
            if not proxy.drop:
                return True
            try:
                guest.api("global-sync")
            except RuntimeError as err:
                if not any(reason in str(err) for reason in ("HTTPS connection failed", "communication in progress")):
                    raise
            return not proxy.drop
        wait_value(dropped_experience, 8)
        sync(guest)
        wait_value(lambda: current_guest(guest, trip)["Scene"]["Session"] == "", 25)
        guest.api("global-visitor", ID=trip, Value="collect", Target=keepsake)
        expect_guest_state(guest, trip, "inspecting object")
        sync(guest)
        cargo = current_guest(guest, trip)["Guest"]["Cargo"]
        assert {item["ID"] for item in cargo} == {carried, keepsake}
        wait_value(lambda: current_guest(guest, trip)["Scene"]["Session"] == "", 25)
        guest.api("engage", ID=guide, Value="attention")
        guest.api("world", ID=guide, Value="desktop-place", X=805, Y=805)
        guest.api("world", ID=trip, Value="desktop-place", X=210, Y=755)
        guest.api("global-visitor", ID=trip, Value="guest-offer", Target=carried, Other=guide)
        guest.api("global-visitor", ID=trip, Value="guest-gift-accept", Other=guide)
        assert not any(t["ID"] == carried for t in (guest.api("status")["Objects"] or []))
        expect_guest_state(guest, trip, "greeting")
        sync(guest)
        item = next(t for t in guest.api("status")["Objects"] if t["ID"] == carried)
        assert item["Owner"] == guide
        # Other enrolled hosts also publish in the background. Only the guest
        # should receive the one-shot limit, whether its manual sync or timer wins.
        with proxy.lock:
            proxy.limit_publish_for = guest.name
        expect_error(lambda: sync(guest), "HTTP 429")
        status = guest.api("global-status")
        assert status["Connection"] == "rate-limit" and status["RetryAt"]
        expect_error(lambda: sync(guest), "HTTP 429")
        with proxy.lock:
            assert proxy.limited == 1
        assert guest.api("status")["Guests"][0]["Guest"]["Trip"] == trip
        wait_value(lambda: guest.api("global-status")["RetryAt"] == 0, seconds=8)

        guest.api("global-gesture", ID=trip, Other=guide, Value="souvenir")
        sync(guest)
        sync(guest)

        evacuate_safely(home)
        home.stop()
        evacuate_safely(guest)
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
        assert keepsake in recovered_items and carried not in recovered_items
        print("Dropped responses, rate backoff, visitor interactions, durable item ownership, graceful surrender and offline-home recovery passed.")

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
        expect_error(lambda: home.api("global-sync"), "Travel Hub HTTPS connection failed")
        assert local in local_ids(home) and first not in local_ids(home)
        proxy.offline = False
        sql = "UPDATE trips SET lease=UNIX_TIMESTAMP()-1 WHERE id='" + second["id"] + "'"
        subprocess.run([args.mysql, "--no-defaults", "-h127.0.0.1", f"-P{args.mysql_port}",
                        "-uroot", args.database, "-e", sql], check=True)
        proxy.drop = "commit-return"
        expect_error(lambda: home.api("global-sync"), "Travel Hub HTTPS connection failed")
        assert first not in local_ids(home)
        home.stop()
        home.start()
        proxy.drop = "ack-return"
        expect_error(lambda: home.api("global-sync"), "HTTPS connection failed")
        assert first in local_ids(home)
        recovering = next(t for t in home.api("global-status")["Owned"] if t["id"] == second["id"])
        assert recovering["state"] == "done" and not recovering["acknowledged"] and not recovering["recall"], recovering
        sync(home)
        assert first in local_ids(home)
        assert next(t for t in home.api("global-status")["Owned"] if t["id"] == second["id"])["acknowledged"]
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
    p.add_argument("--dashboard", action="store_true")
    p.add_argument("--device-pairing",action="store_true")
    p.add_argument("--chromium")
    p.add_argument("--mysql", default="mysql")
    p.add_argument("--mysql-port", type=int, default=43306)
    p.add_argument("--database", default="travel_v047")
    run(p.parse_args())


if __name__ == "__main__":
    main()
