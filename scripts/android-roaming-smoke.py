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
SETTINGS = "com.android.settings"
POSITIVE_BUTTON = "android:id/button1"


def ui():
    path = "/sdcard/roaming-smoke.xml"
    result = adb("shell", "uiautomator", "dump", path)
    if "dumped to" not in result:
        raise RuntimeError(result)
    data = adb("shell", "cat", path)
    return list(ET.fromstring(data).iter("node"))


def point(node):
    x1, y1, x2, y2 = map(int, re.findall(r"\d+", node.get("bounds", "")))
    return (x1 + x2) // 2, (y1 + y2) // 2


def focused_window():
    return next((line.strip() for line in adb("shell", "dumpsys", "window", "displays").splitlines()
                 if "mCurrentFocus=Window{" in line), "")


def tap_at(at):
    adb("shell", "input", "tap", *map(str, at))


def tap(text, resource_id=None):
    def locate():
        nodes = ui()
        # Material dialog buttons expose the capitalized display text to UI Automator.
        for node in nodes:
            if (node.get("text", "").strip().casefold() == text.casefold()
                    and node.get("enabled") == "true"
                    and (resource_id is None or node.get("resource-id") == resource_id)):
                return point(node)
        controls = [(n.get("resource-id"), n.get("text")) for n in nodes
                    if n.get("class") == "android.widget.Button"]
        raise RuntimeError(f"{focused_window()} visible buttons: {controls}")

    tap_at(until("visible action " + text, locate, 20))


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


def overlay_allowed():
    return re.search(r"\bSYSTEM_ALERT_WINDOW:\s+allow\b", adb("shell", "appops", "get", APP, OP)) is not None


def roaming_service():
    return "ch.collarpet.familiar.RoamingService" in adb("shell", "dumpsys", "activity", "services", APP)


def denied_app_opens_settings():
    open_app()
    tap("Open overlay settings", POSITIVE_BUTTON)
    until("system Settings opened by Digital Familiar", lambda: SETTINGS + "/" in focused_window(), 20)
    # API 35 opens the system list. Select the app before reading its permission.
    tap("Digital Familiar Living")

    def app_switch():
        return next((node for node in ui() if node.get("package") == SETTINGS
                     and node.get("class") == "android.widget.Switch"
                     and node.get("enabled") == "true"), None)

    return until("Digital Familiar overlay permission switch", app_switch, 20)


def permit_through_settings():
    switch = denied_app_opens_settings()
    assert switch.get("checked") == "false" and not overlay_allowed()
    tap_at(point(switch))
    until("application overlay granted through Settings",
          overlay_allowed, 15)


def bounds_on_screen(width, height):
    rect = sprite_rect()
    if rect:
        x1, y1, x2, y2 = rect
        if (0 <= x1 < x2 <= width and 0 <= y1 < y2 <= height
                and x2-x1 <= width/2 and y2-y1 <= height/2):
            return rect
    return None


def run(apk, output):
    phone = Phone(str(apk))
    try:
        # A newly installed app must request approval and persist no activation.
        adb("shell", "appops", "set", APP, OP, "default")
        # Keep autonomous movement from reacting to coordinates meant for a touch gesture.
        phone.api("world", Value="pause-world")
        ident = phone.api("create", Name="Juniper", Value="wolf")["ID"]
        phone.api("world", ID=ident, Value="desktop-place", X=760, Y=820)
        switch = denied_app_opens_settings()
        assert switch.get("checked") == "false" and not overlay_allowed()
        adb("shell", "input", "keyevent", "KEYCODE_BACK")
        adb("shell", "input", "keyevent", "KEYCODE_BACK")
        until("dashboard focused after leaving Settings", lambda: APP + "/" in focused_window(), 15)
        assert not windows() and not roaming_service(), "permission denial started roaming"
        permit_through_settings()
        adb("shell", "am", "start", "-W", "-n", COMPONENT)
        assert not windows() and not roaming_service(), "consent alone started roaming"
        open_app()
        tap("Start roaming", POSITIVE_BUTTON)
        until("one companion window and an active roaming service",
              lambda: len(windows()) == 1 and roaming_service(), 25)
        adb("shell", "input", "keyevent", "KEYCODE_HOME")
        until("system launcher is focused", lambda: (focus := focused_window()) and APP not in focus, 15)
        assert len(windows()) == 1, "overlay did not survive leaving the app"
        save(output, "android-roaming-home.png")
        width, height = map(int, re.findall(r"(\d+)x(\d+)", adb("shell", "wm", "size"))[-1])
        x1, y1, x2, y2 = until("bounded companion coordinates", lambda: bounds_on_screen(width, height), 12)
        x, y = (x1+x2)//2, (y1+y2)//2
        adb("shell", "input", "tap", str(x), str(y))
        until("touch pets the resident", lambda: phone.api("get", ID=ident)["Schedule"]["Activity"] in
              ("being petted", "happy", "affectionate"), 12)
        before = phone.api("status")["Residents"][0]["Position"]
        adb("shell", "input", "swipe", str(x), str(y), str(max(10, x-width//7)), str(max(10, y-height//7)), "500")

        def moved_up_left():
            after = phone.api("status")["Residents"][0]["Position"]
            return after[0] < before[0] and after[1] < before[1]

        until("drag updates the existing resident", moved_up_left, 12)

        # Open the dashboard and tap its top control outside the small sprite surface.
        # The dialog appearing with the overlay attached verifies outside touches.
        open_app()
        tap("Hide companions")
        until("hide removes windows", lambda: not windows(), 10)
        open_app()
        tap("Show companions")
        until("show returns windows", lambda: len(windows()) == 1, 20)
        adb("shell", "wm", "user-rotation", "lock", "1")
        until("landscape configuration", lambda: "-land-" in adb("shell", "am", "get-config"), 20)
        until("bounded landscape overlay", lambda: len(windows()) == 1 and bounds_on_screen(height, width), 20)
        save(output, "android-roaming-landscape.png")
        adb("shell", "wm", "user-rotation", "lock", "0")

        adb("shell", "input", "keyevent", "KEYCODE_SLEEP")
        until("screen-off suspension", lambda: not windows(), 12)
        adb("shell", "input", "keyevent", "KEYCODE_WAKEUP")
        adb("shell", "wm", "dismiss-keyguard")
        until("resume after unlock", lambda: len(windows()) == 1, 20)

        adb("shell", "am", "force-stop", APP)
        phone.start()
        assert overlay_allowed() and not windows() and not roaming_service(), "process restart restored activation"
        assert phone.api("get", ID=ident)["ID"] == ident and phone.api("status")["Host"]["ID"] == phone.id
        open_app()
        tap("Start roaming", POSITIVE_BUTTON)
        until("explicit reactivation after process restart", lambda: len(windows()) == 1, 20)
        adb("shell", "appops", "set", APP, OP, "deny")
        until("revocation removes windows and stops the roaming service",
              lambda: not windows() and not roaming_service(), 12)
        phone.start()
        assert phone.api("get", ID=ident)["ID"] == ident and phone.api("status")["Host"]["ID"] == phone.id
        assert not overlay_allowed() and not windows() and not roaming_service(), "roaming resumed after revocation"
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
