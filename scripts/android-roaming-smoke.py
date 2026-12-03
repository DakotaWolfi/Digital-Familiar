#!/usr/bin/env python3
"""Exercise consent, small Android overlay windows and lifecycle on an API 35 emulator."""
import argparse
from pathlib import Path
import re
import runpy
import subprocess
import xml.etree.ElementTree as ET

android = runpy.run_path(str(Path(__file__).with_name("android-smoke.py")))
APP, Phone, adb, until = (android[name] for name in ("APP", "Phone", "adb", "until"))
COMPONENT = APP + "/ch.collarpet.familiar.MainActivity"
OP = "SYSTEM_ALERT_WINDOW"


def ui():
    adb("shell", "uiautomator", "dump", "/sdcard/roaming-smoke.xml")
    data = adb("shell", "cat", "/sdcard/roaming-smoke.xml")
    return ET.fromstring(data).iter("node")


def point(node):
    x1, y1, x2, y2 = map(int, re.findall(r"\d+", node.get("bounds", "")))
    return (x1 + x2) // 2, (y1 + y2) // 2


def tap(text):
    def locate():
        return next((node for node in ui() if node.get("text") == text), None) is not None
    until("visible action " + text, locate, 20)
    node = next(node for node in ui() if node.get("text") == text)
    adb("shell", "input", "tap", *map(str, point(node)))


def windows():
    data = adb("shell", "dumpsys", "window", "windows")
    return [chunk for chunk in re.split(r"\n\s*Window #\d+", data)
            if re.match(r"[0-9]*\s*Window\{[^\n]*Pocket companion", chunk)
            and "ty=APPLICATION_OVERLAY" in chunk]


def sprite_rect():
    for chunk in windows():
        match = re.search(r"frame=\[(\d+),\s*(\d+)\]\[(\d+),\s*(\d+)\]", chunk)
        if match:
            return tuple(map(int, match.groups()))
        match = re.search(r"\{\s*\((\d+),(\d+)\)\((\d+)x(\d+)\)", chunk)
        if match:
            x, y, w, h = map(int, match.groups())
            return x, y, x + w, y + h
    return None


def save(output, name):
    if output:
        output.mkdir(parents=True, exist_ok=True)
        data = subprocess.check_output(["adb", "exec-out", "screencap", "-p"])
        (output / name).write_bytes(data)


def open_app():
    adb("shell", "am", "start", "-W", "-n", COMPONENT)
    tap("Pocket companions")


def permit_through_settings():
    # Android 11+ can present the global list even when the app URI is supplied.
    adb("shell", "am", "start", "-W", "-a", "android.settings.action.MANAGE_OVERLAY_PERMISSION", "-d", "package:" + APP)
    def row_or_switch():
        found = None
        for node in ui():
            if node.get("class") == "android.widget.Switch":
                return point(node), True, node.get("checked") == "true"
            if node.get("text") == "Digital Familiar Living":
                found = point(node)
        return (found, False, False) if found else None
    at, switch, granted = until("overlay permission settings", row_or_switch, 20)
    if not switch:
        adb("shell", "input", "tap", *map(str, at))
        at, switch, granted = until("app overlay switch", lambda: (v if (v := row_or_switch()) and v[1] else None), 20)
    if not granted:
        adb("shell", "input", "tap", *map(str, at))
    until("application overlay granted through Settings",
          lambda: "allow" in adb("shell", "appops", "get", APP, OP), 15)


def run(apk, output):
    phone = Phone(str(apk))
    try:
        # A newly installed app must request approval and persist no activation.
        adb("shell", "appops", "set", APP, OP, "default")
        ident = phone.api("create", Name="Juniper", Value="wolf")["ID"]
        phone.api("world", ID=ident, Value="desktop-place", X=760, Y=820)
        open_app()
        tap("Open overlay settings")
        adb("shell", "am", "start", "-W", "-n", COMPONENT)
        assert not windows(), "permission denial created a companion window"
        permit_through_settings()
        adb("shell", "am", "start", "-W", "-n", COMPONENT)
        assert not windows(), "consent alone started roaming"
        open_app()
        tap("Start roaming")
        until("one companion window", lambda: len(windows()) == 1, 25)
        adb("shell", "input", "keyevent", "KEYCODE_HOME")
        until("system launcher is focused", lambda: any("mCurrentFocus" in l and APP not in l
              for l in adb("shell", "dumpsys", "window").splitlines()), 15)
        assert len(windows()) == 1, "overlay did not survive leaving the app"
        save(output, "android-roaming-home.png")
        rect = until("bounded companion coordinates", sprite_rect, 12)
        x1, y1, x2, y2 = rect
        width, height = map(int, re.findall(r"(\d+)x(\d+)", adb("shell", "wm", "size"))[-1])
        assert 0 < x2-x1 <= width/2 and 0 < y2-y1 <= height/2, rect
        x, y = (x1+x2)//2, (y1+y2)//2
        adb("shell", "input", "tap", str(x), str(y))
        until("touch pets the resident", lambda: phone.api("get", ID=ident)["Schedule"]["Activity"] in
              ("being petted", "happy", "affectionate"), 12)
        before = phone.api("status")["Residents"][0].get("Position")
        adb("shell", "input", "swipe", str(x), str(y), str(max(10, x-width//7)), str(max(10, y-height//7)), "500")
        until("drag updates the existing resident", lambda: phone.api("status")["Residents"][0].get("Position") != before, 12)

        # Open the dashboard and tap its top control outside the small sprite surface.
        # The dialog appearing with the overlay attached verifies outside touches.
        open_app()
        tap("Hide companions")
        until("hide removes windows", lambda: not windows(), 10)
        open_app()
        tap("Show companions")
        until("show returns windows", lambda: len(windows()) == 1, 20)
        adb("shell", "wm", "user-rotation", "lock", "1")
        until("landscape overlay", lambda: len(windows()) == 1, 20)
        save(output, "android-roaming-landscape.png")
        adb("shell", "wm", "user-rotation", "lock", "0")

        adb("shell", "input", "keyevent", "KEYCODE_SLEEP")
        until("screen-off suspension", lambda: not windows(), 12)
        adb("shell", "input", "keyevent", "KEYCODE_WAKEUP")
        adb("shell", "wm", "dismiss-keyguard")
        until("resume after unlock", lambda: len(windows()) == 1, 20)

        adb("shell", "appops", "set", APP, OP, "deny")
        until("revocation removes windows", lambda: not windows(), 12)
        phone.start()
        assert phone.api("get", ID=ident)["ID"] == ident
        assert not windows(), "process restart restored activation"
        print("Android API 35 verified consent, a bounded window outside the app, touch outside it, hide/show, rotation, screen-off, revocation and stable host custody.")
    finally:
        adb("shell", "wm", "user-rotation", "free")
        adb("shell", "appops", "set", APP, OP, "default")
        phone.close()
        adb("uninstall", APP)


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("apk", type=Path)
    parser.add_argument("--output", type=Path)
    args = parser.parse_args()
    run(args.apk, args.output)
