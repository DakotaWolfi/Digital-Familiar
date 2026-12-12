#!/usr/bin/env python3
"""Exercise the public PHP document root and a disposable MySQL database."""
import argparse
import base64
from concurrent.futures import ThreadPoolExecutor
from http.cookiejar import CookieJar
import json
import os
from pathlib import Path
import re
from secrets import token_bytes, token_hex
import subprocess
from urllib.error import HTTPError
from urllib.parse import urlencode, urlparse
from urllib.request import Request, build_opener, HTTPCookieProcessor, urlopen


class Portal:
    def __init__(self, base):
        assert urlparse(base).hostname == "127.0.0.1", "Use a local disposable portal"
        self.base = base.rstrip("/")
        self.opener = build_opener(HTTPCookieProcessor(CookieJar()))

    def form(self, action, status=200, **fields):
        with self.opener.open(self.base + "/", timeout=5) as r:
            text = r.read().decode()
        csrf = re.search(r'name="csrf" value="([a-f0-9]{64})"', text)[1]
        req = Request(self.base + "/", urlencode({"action": action, "csrf": csrf, **fields}).encode())
        try:
            with self.opener.open(req, timeout=5) as r:
                code, result = r.status, r.read().decode()
        except HTTPError as err:
            code, result = err.code, err.read().decode()
        assert code == status, (action, code)
        return result

    def api(self, token, op, status=200, **args):
        req = Request(self.base + "/api.php", json.dumps({"v": 1, "op": op, **args}).encode(),
                      {"Content-Type": "application/json", "Authorization": "Bearer " + token})
        try:
            with urlopen(req, timeout=5) as r:
                code, result = r.status, json.load(r)
        except HTTPError as err:
            code, result = err.code, json.load(err)
        assert code == status, (op, code, result.get("error"))
        return result.get("data", result)


def register(target, admin, name):
    html = admin.form("registration")
    registration = re.search(r"<code>([a-f0-9]{64})</code>", html)[1]
    token = token_hex(32)
    household = target.api(token, "register", code=registration, label=name)["household"]
    assert target.api(token, "register", code=registration, label=name)["household"] == household
    assert target.api(token_hex(32), "register", status=403, code=registration, label=name)["error"] == "registration-code-unavailable"
    owner = Portal(target.base)
    owner.form("login", key=token)
    return household, token, owner


def enroll(p, owner, realm, label, ready=True):
    h, k = token_hex(32), token_hex(32)
    p.api(owner, "enroll", host=h, host_key=k, label=label, realm=realm)
    p.api(k, "publish", label=label, free=8, accepting=ready, saved_accepting=ready)
    return h, k


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("base")
    parser.add_argument("private_fixture", type=Path)
    parser.add_argument("--mysql", default="mysql")
    parser.add_argument("--prepare-only", metavar="OUTPUT", type=Path)
    args = parser.parse_args()
    config = json.loads(args.private_fixture.read_text())
    assert config["local_test"] is True and config["db_host"] == "127.0.0.1"
    p = Portal(args.base)
    with urlopen(args.base + "/health.php", timeout=5) as response:
        assert json.load(response)["travel_ready"]
    admin = Portal(args.base)
    for target in ("/app/hub.php", "/config/config.php", "/database/001-travel.sql", "/database/002-visitor-experiences.sql", "/.git/config"):
        try:
            urlopen(args.base + target, timeout=5)
        except HTTPError as err:
            assert err.code in (403, 404)
        else:
            raise AssertionError("Private path was public: " + target)
    try:
        urlopen(Request(args.base + "/", urlencode({"action":"login","csrf":"invalid"}).encode()), timeout=5)
    except HTTPError as err:
        assert err.code == 403
    else:
        raise AssertionError("CSRF rejection missing")
    admin.form("login", key=config["admin_bootstrap_secret"])
    a, owner_a, web_a = register(p, admin, "Fixture A")
    b, owner_b, web_b = register(p, admin, "Fixture B")
    web_b.form("settings", label="Fixture B", visibility="invitation", capacity="2", minutes="30", social="on", souvenirs="on")
    web_b.form("permission", household=a, rule="invite")
    if args.prepare_only:
        web_a.form("settings", label="Fixture A", visibility="public", capacity="2", minutes="30", social="on", souvenirs="on")
        fd = os.fdopen(os.open(args.prepare_only, os.O_CREAT | os.O_EXCL | os.O_WRONLY, 0o600), 'w')
        with fd:
            json.dump({"owner_a": owner_a, "owner_b": owner_b}, fd)
        return
    realm_a, realm_b = token_hex(32), token_hex(32)
    source, ka = enroll(p, owner_a, realm_a, "Source")
    destination, kb = enroll(p, owner_b, realm_b, "Destination")
    alternate, alt_key = enroll(p, owner_a, realm_a, "Alternate")
    outsider, outsider_key = enroll(p, owner_a, realm_a, "Nonselected host")
    assert p.api(ka, "directory")["destinations"][0]["host"] == destination
    admission = p.api(ka, "publish", label="Source", free=8, accepting=True, saved_accepting=True)["admission"]
    assert admission == {"accepting":False,"free":0,"reason":"household-private"}
    admission = p.api(kb, "publish", label="Destination", free=8, accepting=True, saved_accepting=True)["admission"]
    assert admission == {"accepting":True,"free":2,"reason":""}

    assert p.api(kb, "directory")["destinations"] == []
    assert p.api(token_hex(32), "poll", status=401)["error"] == "host-authentication-required"
    assert p.api(owner_b, "enroll", status=409, host=source, host_key=token_hex(32), label="Copied", realm=realm_b)["error"] == "host-already-enrolled"

    # Two independent devices use host-specific one-use codes. No portal
    # owner credential, host key or LAN private key is copied to them.
    for name in ("Desktop", "Phone"):
        host, key = token_hex(32), token_hex(32)
        page = web_a.form("pair-code", host=host)
        code = re.search(r"It expires in ten minutes.</p><code>([a-f0-9]{64})</code>", page)[1]
        payload = dict(host=host, host_key=key, label=name, realm=realm_a)
        assert p.api(code, "pair-device", status=403, **(payload | {"host": token_hex(32)}))["error"] == "device-code-unavailable"
        assert p.api(code, "pair-device", status=409, **(payload | {"realm": realm_b}))["error"] == "pair-household-hosts-first"
        assert p.api(code, "pair-device", **payload)["household"] == a
        assert p.api(code, "pair-device", **payload)["household"] == a
        assert p.api(code, "pair-device", status=403, **(payload | {"host_key": token_hex(32)}))["error"] == "device-code-unavailable"
        assert host in p.api(ka, "directory")["homes"]
        web_a.form("revoke", host=host)
        assert p.api(key, "poll", status=401)["error"] == "host-authentication-required"
    expired_host=token_hex(32)
    page=web_a.form("pair-code",host=expired_host)
    expired=re.search(r"It expires in ten minutes.</p><code>([a-f0-9]{64})</code>",page)[1]
    subprocess.run([args.mysql,"--no-defaults","-h127.0.0.1",f"-P{config['db_port']}","-uroot",
                    config["db_name"],"-e",f"UPDATE device_pairings SET expires=0 WHERE host='{expired_host}'"],check=True)
    assert p.api(expired,"pair-device",status=403,host=expired_host,host_key=token_hex(32),label="Expired",realm=realm_a)["error"]=="device-code-unavailable"
    code=re.search(r"Your friend code <code>([a-f0-9]{32})</code>",web_b.form("friend-code"))[1]
    web_b.form("permission", household=a, rule="clear")
    web_b.form("settings", label="Fixture B",visibility="friends",capacity="2",minutes="30",social="on",souvenirs="on")
    web_a.form("friend-request",code=code)
    web_a.form("friend-request",code=code)
    assert not p.api(ka,"directory")["destinations"]
    web_a.form("friend-accept",status=409,household=b)
    web_b.form("friend-accept",household=a)
    assert p.api(ka,"directory")["destinations"][0]["host"]==destination
    web_b.form("friend-block",household=a)
    assert not p.api(ka,"directory")["destinations"]
    web_a.form("friend-request",status=404,code=code)
    web_b.form("friend-unblock",household=a)
    web_a.form("friend-request",status=409,code=code)
    web_b.form("permission",household=a,rule="invite")
    web_b.form("settings", label="Fixture B",visibility="invitation",capacity="2",minutes="30",social="on",souvenirs="on")

    id_, fid = token_hex(16), token_hex(16)
    snapshot = base64.b64encode(token_bytes(96)).decode()
    appearance = {"name": "Ada", "species": "fox", "appearance": "silver wolf", "palette": {"base": "#228877"}}
    depart = dict(id=id_, familiar=fid, home=source, destination=destination, epoch=1, minutes=9,
                  appearance=appearance, snapshot=snapshot)
    assert p.api(ka, "depart", status=400, **(depart | {"appearance": appearance | {"secret": "forbidden"}}))["error"] == "invalid-projection"
    assert p.api(ka, "depart", **depart)["revision"] == 1
    assert p.api(ka, "depart", **depart)["revision"] == 1
    assert p.api(ka, "depart", status=409, **(depart | {"id": token_hex(16)}))["error"] == "familiar-already-travelling-or-stale"
    view = p.api(kb, "poll")["offers"][0]
    assert view["familiar"] == fid and view["experiences"]
    assert "source" not in view and "snapshot" not in view and "origin_label" not in view
    assert p.api(kb, "return-data", status=404, id=id_)["error"] == "unknown-trip"
    assert p.api(kb, "recall", status=404, id=id_)["error"] == "unknown-trip"
    instance = token_hex(16)
    visit = p.api(kb, "lease", id=id_, epoch=1, serial=1, instance=instance)
    assert visit["epoch"] == 2 and visit["state"] == "visiting"
    assert p.api(kb, "lease", id=id_, epoch=1, serial=1, instance=instance)["lease"] == visit["lease"]
    pulse = dict(id=id_, epoch=2, serial=2, instance=instance, event="shared-play")
    checked = p.api(kb, "lease", **pulse)
    assert checked["revision"] == 3
    assert p.api(kb, "lease", **pulse)["revision"] == 3
    assert p.api(kb, "lease", status=409, **(pulse | {"instance": token_hex(16)}))["error"] == "lease-fenced"
    assert p.api(ka, "return-data", id=id_, status=409)["error"] == "custody-unavailable"
    gift = dict(id=id_, epoch=2, instance=instance, event_id=token_hex(16), event="souvenir")
    assert p.api(kb, "gesture", **gift)["recorded"]
    assert p.api(kb, "gesture", **gift)["recorded"]
    assert p.api(kb, "gesture", status=409, **(gift | {"event_id":token_hex(16)}))["error"] == "guest-interaction-cooldown"
    found = dict(id=id_, epoch=2, instance=instance, event_id=token_hex(16), kind="collected", item=token_hex(16), type="ball")
    assert p.api(ka, "experience", status=404, **found)["error"] == "unknown-trip"
    assert p.api(kb, "experience", status=400, **(found | {"type":"private-memory"}))["error"] == "invalid-guest-event"
    assert p.api(kb, "experience", **found)["recorded"]
    assert p.api(kb, "experience", **found)["recorded"]
    assert p.api(kb, "experience", status=409, **(found | {"event_id":token_hex(16)}))["error"] == "duplicate-visit-item"
    assert p.api(kb, "experience-status", id=id_, event_id=found["event_id"])["recorded"]
    outward = found | {"kind":"gift-out","peer":token_hex(16),"event_id":token_hex(16)}
    assert p.api(kb, "experience", status=409, **(outward | {"item": token_hex(16)}))["error"] == "guest-item-unavailable"
    assert p.api(kb, "experience", **outward)["recorded"]
    assert p.api(kb, "experience", **outward)["recorded"]
    assert p.api(kb, "experience", status=409, **(outward | {"event_id":token_hex(16)}))["error"] == "guest-item-unavailable"
    web_b.form("permission", household=a, rule="block")
    assert p.api(kb, "lease", id=id_, epoch=2, serial=3, instance=instance)["recall"]
    web_b.form("permission", household=a, rule="invite")



    p.api(ka, "publish", label="Source", free=0, accepting=False, offline=True)
    with ThreadPoolExecutor(max_workers=4) as pool:
        recalls = list(pool.map(lambda _: p.api(alt_key, "recall", id=id_), range(4)))
    assert all(trip["recall"] for trip in recalls)
    assert p.api(kb, "surrender", id=id_, instance=instance, epoch=2, event="rested")["waiting"]
    assert p.api(ka, "poll")["owned"][0]["home_online"] is False
    assert p.api(outsider_key, "return-data", status=409, id=id_)["error"] == "custody-unavailable"
    web_a.form("recover-at", trip=id_, host=alternate)
    p.api(alt_key,"publish",label="Legacy alternate",free=8,accepting=True)
    assert p.api(alt_key,"return-data",status=409,id=id_)["error"]=="compatible-host-required"
    assert p.api(alt_key,"commit-return",status=409,id=id_,epoch=3)["error"]=="compatible-host-required"
    p.api(alt_key,"publish",label="Upgraded alternate",free=8,accepting=True,saved_accepting=True)

    data = p.api(alt_key, "return-data", id=id_)
    assert data["snapshot"] == snapshot and data["events"] == ["shared-play", "souvenir", "rested"]
    assert data["experiences"] == [
        {"id":found["event_id"],"kind":"collected","item":found["item"],"type":"ball"},
        {"id":outward["event_id"],"kind":"gift-out","item":found["item"],"type":"ball","peer":outward["peer"]},
    ]
    assert p.api(ka, "commit-return", status=409, id=id_, epoch=3)["error"] == "custody-unavailable"
    with ThreadPoolExecutor(max_workers=3) as pool:
        commits = list(pool.map(lambda _: p.api(alt_key, "commit-return", id=id_, epoch=3), range(3)))
    assert all(x["epoch"] == 4 and x["claimed_by"] == alternate for x in commits)
    assert p.api(alt_key, "return-data", id=id_)["snapshot"] == snapshot
    web_a.form("delete", trip=id_, status=409)
    assert p.api(alt_key, "ack-return", id=id_, epoch=4)["acknowledged"]
    assert p.api(alt_key, "ack-return", id=id_, epoch=4)["acknowledged"]
    web_a.form("delete", trip=id_)

    id2 = token_hex(16)
    again = depart | {"id": id2, "epoch": 4}
    p.api(ka, "depart", **again)
    p.api(kb, "lease", id=id2, epoch=4, serial=1, instance=instance)
    p.api(kb, "lease", id=id2, epoch=5, serial=2, instance=instance, event="explored")
    subprocess.run([args.mysql, "--no-defaults", "-h127.0.0.1", f"-P{config['db_port']}", "-uroot",
        config["db_name"], "-e", f"UPDATE trips SET lease=UNIX_TIMESTAMP()-1 WHERE id='{id2}'"], check=True)
    assert p.api(ka, "poll")["owned"][0]["state"] == "waiting"
    assert p.api(kb, "lease", status=409, id=id2, epoch=5, serial=3, instance=instance)["error"] == "lease-fenced"
    assert p.api(ka, "return-data", id=id2)["events"] == ["explored"]
    mysql_args = ["--no-defaults", "-h127.0.0.1", f"-P{config['db_port']}", "-uroot"]
    dump_path = Path(args.mysql).with_name("mysqldump")
    archive = subprocess.check_output([str(dump_path), *mysql_args, "--no-tablespaces", "--single-transaction", config["db_name"]])
    assert snapshot.encode() in archive and b"Private checkpoint detail" not in archive
    subprocess.run([args.mysql,*mysql_args,"-e","CREATE DATABASE travel_v047_restore"],check=True)
    subprocess.run([args.mysql,*mysql_args,"travel_v047_restore"],input=archive,check=True)
    result=subprocess.check_output([args.mysql,*mysql_args,"-Nse",f"SELECT state,epoch FROM travel_v047_restore.trips WHERE id='{id2}'"],text=True)
    assert result.strip()=="waiting\t6"
    hold_file = args.private_fixture.with_suffix(".php.hold")
    try:
        hold_file.touch(exist_ok=False)
        assert p.api(ka, "commit-return", status=503, id=id2, epoch=6)["error"] == "recovery-hold"
    finally:
        hold_file.unlink(missing_ok=True)
    p.api(ka, "commit-return", id=id2, epoch=6)
    p.api(ka, "ack-return", id=id2, epoch=7)

    cancelled = token_hex(16)
    assert p.api(ka, "cancel", id=cancelled)["cancelled"]
    assert p.api(ka, "depart", status=409, **(depart | {"id":cancelled,"epoch":7}))["error"] == "departure-cancelled"
    web_b.form("permission", household=a, rule="block")
    assert p.api(ka, "directory")["destinations"] == []
    assert p.api(ka, "depart", status=409, **(depart | {"id":token_hex(16),"epoch":7}))["error"] == "destination-unavailable"
    web_b.form("revoke", host=destination)
    assert p.api(kb, "poll", status=401)["error"] == "host-authentication-required"
    print("MySQL/PHP integration passed registration, CSRF sessions, private admission, replay, fenced leases, concurrent recall and commits, offline sanctuary, return confirmation, explicit deletion and revocation.")


if __name__ == "__main__":
    main()
