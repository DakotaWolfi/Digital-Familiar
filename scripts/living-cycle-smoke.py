#!/usr/bin/env python3
"""Exercise the local-owner POST, state quota and exact pixel repair in a real browser."""
import argparse
import json
import re
from contextlib import ExitStack
from pathlib import Path
from tempfile import TemporaryDirectory
import time

from playwright.sync_api import expect, sync_playwright
from demo import Device


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--binary", required=True, type=Path)
    parser.add_argument("--chromium")
    parser.add_argument("--firefox", action="store_true")
    parser.add_argument("--screenshots", type=Path)
    args = parser.parse_args()
    with TemporaryDirectory() as tmp, sync_playwright() as pw, ExitStack() as done:
        host = Device(Path(tmp), "Living Cycle", "desktop", [str(args.binary.resolve())])
        done.callback(host.close)
        owner = host.api("create", Name="Juniper", Value="wolf")["ID"]
        host.api("world", Value="pause-world")
        tile = host.api("world", Value="pixel-generate", Name="8", X=500, Y=700)["ID"]
        home = host.api("world", Value="build", Name="den", ID=owner, X=650, Y=740)["ID"]
        host.stop()
        store = host.path / "host.json"
        state = json.loads(store.read_text(encoding="utf-8"))
        stamp = int(time.time())
        state["Objects"][tile].update(Pixels="456789" * 64, FragmentWear={
            "Missing": "0f00000000000000", "At": stamp})
        state["FragmentColours"] = {"456789": 2}
        state["Pigments"] = [69 * 2, 103 * 2, 137 * 2]
        state["Projects"][home].update(Finished=stamp, Stage=2,
                                      Condition={"Parts": {"roof": 30, "walls": 52}, "Level": 1})
        store.write_text(json.dumps(state), encoding="utf-8")
        host.start()

        if args.firefox:
            browser = pw.firefox.launch()
        else:
            browser = pw.chromium.launch(executable_path=args.chromium, args=["--no-sandbox"])
        done.callback(browser.close)
        page = browser.new_page(viewport={"width": 950, "height": 760})
        errors = []
        page.on("pageerror", lambda error: errors.append(str(error)))
        base = host.ep["URL"]
        res = page.goto(base + "/?id=" + owner + "#key=" + host.ep["Token"])
        assert res.headers["referrer-policy"] == "same-origin"
        expect(page.locator("#vitals")).to_contain_text("Saved state")
        expect(page.locator("#resident-quota")).to_have_value("512")
        page.locator("#resident-quota").fill("384")
        page.locator("#save-resident-quota").click()
        expect(page.locator("#vitals")).to_contain_text("/ 384 KiB")
        assert host.api("config")["ResidentLimits"][owner]["StateKiB"] == 384

        reply = page.evaluate("""async () => {
          const key = sessionStorage.getItem('owner-key');
          const response = await fetch('/local', {method:'POST', mode:'same-origin',
            referrerPolicy:'no-referrer', headers:{authorization:'Bearer '+key},
            body:JSON.stringify({Action:'status'})});
          return [response.status, (await response.json()).Data.Current];
        }""")
        assert reply == [200, 1], reply

        page.locator('#home-navigation [data-page="world"]').click()
        if not page.locator("#worldview").evaluate("el => el.open"):
            page.locator("#worldview > summary").click()
        expect(page.locator("#collection-pressure")).to_contain_text("Collection pressure")
        page.locator("#worlditems").select_option(tile)
        page.locator("#world-fragment-inspect").click()
        expect(page.locator("#fragment-condition")).to_contain_text("60/64")
        restore = page.get_by_role("button", name="Restore matching pixels")
        expect(restore).to_be_enabled()
        if args.screenshots:
            args.screenshots.mkdir(parents=True, exist_ok=True)
            page.screenshot(path=args.screenshots / "fragment-restoration.png")
        restore.click()
        expect(page.locator("#fragment-condition")).to_contain_text("62/64")
        expect(restore).to_be_disabled()
        assert host.api("world", Value="inspect", Other=tile)["Pixels"] == "456789" * 64
        page.locator("#artwork-close").click()
        page.goto(base + "/?house=" + home)
        exterior = page.locator("#house-exterior")
        expect(exterior).to_have_attribute("src", re.compile(r"wear=[1-9]"))
        source = exterior.get_attribute("src")
        renders_differ = page.evaluate("""async ([wear, fresh]) => {
          const buffers = await Promise.all([wear, fresh].map(async url => {
            const response = await fetch(url);
            if (!response.ok) throw new Error('Building render failed');
            return Array.from(new Uint8Array(await response.arrayBuffer())).join(',');
          }));
          return buffers[0] !== buffers[1];
        }""", [source, re.sub(r"wear=\d+", "wear=0", source)])
        assert renders_differ
        if args.screenshots:
            exterior.screenshot(path=args.screenshots / "worn-house.png")
        assert not errors, errors
        print("Owner POST, quota setting and exact RGB partial repair passed")


if __name__ == "__main__":
    main()
