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
APP_LABEL = "Digital Familiar Living"
OVERLAY_PREFERENCE = "Allow display over other apps"


def ui_hierarchy():
    path = "/sdcard/roaming-smoke.xml"
    result = adb("shell", "uiautomator", "dump", path)
    if "dumped to" not in result:
        raise RuntimeError(result)
    return adb("shell", "cat", path)


def point(node):
    x1, y1, x2, y2 = map(int, re.findall(r"\d+", node.get("bounds", "")))
    return (x1 + x2) // 2, (y1 + y2) // 2


def has_extent(node):
    bounds = re.findall(r"\d+", node.get("bounds", ""))
    if len(bounds) != 4:
        return False
    x1, y1, x2, y2 = map(int, bounds)
    return x2 > x1 and y2 > y1


def focused_window():
    return next((line.strip() for line in adb("shell", "dumpsys", "window", "displays").splitlines()
                 if "mCurrentFocus=Window{" in line), "")


def tap_at(at):
    adb("shell", "input", "tap", *map(str, at))


def visible_action(text, resource_id=None):
    def locate():
        nodes = list(ET.fromstring(ui_hierarchy()).iter("node"))
        # Material dialog buttons expose the capitalized display text to UI Automator.
        for node in nodes:
            if (node.get("text", "").strip().casefold() == text.casefold()
                    and node.get("enabled") == "true"
                    and (resource_id is None or node.get("resource-id") == resource_id)):
                return point(node)
        controls = [(n.get("resource-id"), n.get("text")) for n in nodes
                    if n.get("class") == "android.widget.Button"]
        raise RuntimeError(f"{focused_window()} visible buttons: {controls}")

    return until("visible action " + text, locate, 20)


def tap(text, resource_id=None):
    tap_at(visible_action(text, resource_id))


def windows():
    data = adb("shell", "dumpsys", "window", "windows")
    return [chunk for chunk in re.split(r"\n\s*Window #\d+", data)
            if re.match(r"[0-9]*\s*Window\{[^\n]*Pocket companion", chunk)
            and "ty=APPLICATION_OVERLAY" in chunk]


def sprite_rect():
    for chunk in windows():
        match = re.search(r"\bframe=\[(\d+),\s*(\d+)\]\[(\d+),\s*(\d+)\]", chunk)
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


def capture_failure(output):
    def activities():
        activity = adb("shell", "dumpsys", "activity", "activities")
        resumed = [line.strip() for line in activity.splitlines()
                   if "topResumedActivity" in line or "mResumedActivity" in line]
        overlay = f"roaming service={roaming_service()}, overlay windows={len(windows())}, sprite bounds={sprite_rect()}"
        return "\n".join([focused_window(), *resumed, adb("shell", "appops", "get", APP, OP), overlay])

    if output:
        try:
            save(output, "android-roaming-failure.png")
        except (OSError, subprocess.SubprocessError) as err:
            print("Could not save failure screenshot:", err, flush=True)
    for name, capture in (("current-activity.txt", activities), ("ui-hierarchy.xml", ui_hierarchy)):
        try:
            data = capture()
            if output:
                output.mkdir(parents=True, exist_ok=True)
                (output / name).write_text(data + "\n", encoding="utf-8")
            print(f"{name}:\n{data}" if name == "current-activity.txt" or not output
                  else f"Captured {output / name}", flush=True)
        except (OSError, RuntimeError, subprocess.SubprocessError) as err:
            print(f"Could not capture {name}: {err}", flush=True)


def header_control(status="Roaming stopped", label="Pocket companions"):
    def locate():
        root = ET.fromstring(ui_hierarchy())
        for web in root.iter("node"):
            if web.get("class") != "android.webkit.WebView":
                continue
            for node in web.iter("node"):
                if node is web or node.get("enabled") != "true" or not has_extent(node):
                    continue
                names = {node.get("text", ""), node.get("content-desc", "")}
                if any(label in name and status in name for name in names):
                    return point(node)
                if node.get("clickable") == "true" and label in names:
                    if any(status in (n.get("text"),n.get("content-desc")) for n in node.iter("node")):
                        return point(node)
        return None

    return until("in-dashboard roaming control: " + status, locate, 20)


def open_app(status="Roaming stopped", label="Pocket companions"):
    adb("shell", "am", "start", "-W", "-n", COMPONENT)
    tap_at(header_control(status, label))


def overlay_allowed():
    return re.search(r"\bSYSTEM_ALERT_WINDOW:\s+allow\b", adb("shell", "appops", "get", APP, OP)) is not None


def roaming_service():
    return "ch.collarpet.familiar.RoamingService" in adb("shell", "dumpsys", "activity", "services", APP)


def settings_preference(root, label):
    parents = {child: parent for parent in root.iter() for child in parent}
    for node in root.iter("node"):
        if node.get("package") != SETTINGS or node.get("text") != label:
            continue
        while node is not None and node.get("package") == SETTINGS:
            if node.get("enabled") == "true" and node.get("clickable") == "true":
                return node
            node = parents.get(node)
    return None


def denied_app_opens_settings():
    open_app()
    tap("Open overlay settings", POSITIVE_BUTTON)
    until("system Settings opened by Digital Familiar", lambda: SETTINGS + "/" in focused_window(), 20)

    def app_or_preference():
        root = ET.fromstring(ui_hierarchy())
        preference = settings_preference(root, OVERLAY_PREFERENCE)
        if preference is not None:
            return preference, True
        app = settings_preference(root, APP_LABEL)
        if app is not None:
            return app, False
        return None

    row, is_preference = until("overlay Settings app or permission row", app_or_preference, 20)
    if not is_preference:
        tap_at(point(row))
        def preference_row():
            preference = settings_preference(ET.fromstring(ui_hierarchy()), OVERLAY_PREFERENCE)
            return (preference,) if preference is not None else None

        row, = until("Digital Familiar overlay permission row", preference_row, 20)
    print("System overlay permission preference is visible:", focused_window(), flush=True)
    assert not overlay_allowed(), "permission was granted before explicit consent"
    return row


def permit_through_settings():
    # The Settings preference owns the click; its switch widget may not be
    # exposed separately to accessibility.
    tap_at(point(denied_app_opens_settings()))
    until("application overlay granted through Settings", overlay_allowed, 15)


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
        phone.api("interface-theme", Value="dark")
        phone.api("interface-language", Value="de")
        open_app("Freilauf beendet", "Begleiter unterwegs")
        visible_action("Einblendungseinstellungen öffnen", POSITIVE_BUTTON)
        adb("shell", "input", "keyevent", "KEYCODE_BACK")
        header_control("Freilauf beendet", "Begleiter unterwegs")
        save(output, "android-roaming-header-dark.png")
        phone.api("interface-language", Value="en")
        phone.api("interface-theme", Value="light")
        header_control()
        save(output, "android-roaming-header-light.png")
        denied_app_opens_settings()
        adb("shell", "input", "keyevent", "KEYCODE_BACK")
        adb("shell", "am", "start", "-W", "-n", COMPONENT)
        until("dashboard focused after leaving Settings", lambda: APP + "/" in focused_window(), 15)
        assert not windows() and not roaming_service(), "permission denial started roaming"
        permit_through_settings()
        adb("shell", "am", "start", "-W", "-n", COMPONENT)
        assert not windows() and not roaming_service(), "consent alone started roaming"
        open_app()
        tap("Start roaming", POSITIVE_BUTTON)
        until("one companion window and an active roaming service",
              lambda: len(windows()) == 1 and roaming_service(), 25)
        header_control("Roaming active")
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
        open_app("Roaming active")
        tap("Hide companions")
        until("hide removes windows", lambda: not windows(), 10)
        open_app("Roaming hidden")
        tap("Show companions")
        until("show returns windows", lambda: len(windows()) == 1, 20)
        header_control("Roaming active")
        adb("shell", "wm", "user-rotation", "lock", "1")
        until("landscape configuration", lambda: "-land-" in adb("shell", "am", "get-config"), 20)
        until("bounded landscape overlay", lambda: len(windows()) == 1 and bounds_on_screen(height, width), 20)
        landscape_control = header_control("Roaming active")
        save(output, "android-roaming-landscape.png")
        tap_at(landscape_control)
        visible_action("Hide companions")
        adb("shell", "input", "keyevent", "KEYCODE_BACK")
        adb("shell", "wm", "user-rotation", "lock", "0")
        until("portrait configuration", lambda: "-port-" in adb("shell", "am", "get-config"), 20)
        header_control("Roaming active")

        adb("shell", "input", "keyevent", "KEYCODE_SLEEP")
        until("screen-off suspension", lambda: not windows(), 12)
        adb("shell", "input", "keyevent", "KEYCODE_WAKEUP")
        adb("shell", "wm", "dismiss-keyguard")
        until("resume after unlock", lambda: len(windows()) == 1, 20)

        adb("shell", "am", "force-stop", APP)
        phone.start()
        until("dashboard focused after launcher restart", lambda: APP + "/" in focused_window(), 15)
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
        header_control()
        print("Android API 35 verified the themed bilingual header, its three statuses, consent, a bounded window outside the app, touch outside it, rotation, screen-off, revocation and stable host custody.")
    except Exception:
        capture_failure(output)
        raise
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
