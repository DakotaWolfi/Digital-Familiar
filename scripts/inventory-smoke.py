#!/usr/bin/env python3
"""Exercise the household dashboard with a real headless host and touch events."""
import argparse
import json
from pathlib import Path
import tempfile
import time
from contextlib import ExitStack

from playwright.sync_api import expect, sync_playwright
from demo import Device


def run(args):
    with tempfile.TemporaryDirectory() as tmp, sync_playwright() as pw, ExitStack() as done:
        host = Device(Path(tmp), "Willow Hollow", "desktop", [str(args.binary.resolve())])
        done.callback(host.close)
        owner = host.api("create", Name="Kira", Value="wolf")["ID"]
        host.api("world", Value="settings", Text=json.dumps({
            "Limit": 48, "Discovery": 0, "Carry": 1, "Storage": 16, "Autonomous": False, "Paused": True
        }))
        home = host.api("world", Value="build", Name="den", ID=owner, X=400, Y=690)["ID"]
        host.stop()
        store = host.path / "host.json"
        state = json.loads(store.read_text())
        state["Projects"][home].update(Finished=int(time.time()), Stage=2)
        store.write_text(json.dumps(state), encoding="utf-8")
        host.start()

        def store_item(kind):
            obj = host.api("world", Value="place", Name=kind, X=420, Y=710)
            host.api("world", Value="house-store", Other=home, Target=obj["ID"])
            return obj["ID"]

        for _ in range(7):
            store_item("wood")
        for _ in range(4):
            store_item("component")
        for kind in ("stone", "cloth", "ball", "decoration", "decoration", "decoration"):
            store_item(kind)
        shelf = store_item("shelf")
        host.api("world", Value="house-install", Other=home, Target=shelf, X=550, Y=550)
        colors = [(i*4, 255-i*3, i*3) for i in range(63)] + [(255, 0, 255)]
        reverse = list(reversed(colors))
        for pattern in (colors, reverse, [(255-r, b, g) for r, g, b in colors]):
            fragment = host.api("world", Value="pixel-import", Name="8", Reserve=True,
                Text="".join("%02x%02x%02x" % tuple(rgb) for rgb in pattern), X=505, Y=780)
            host.api("world", Value="house-store", Other=home, Target=fragment["ID"])
        expected_first = {
            f["ID"]: f["Pixels"] for f in host.api("world", Value="house", Other=home)["Items"]
            if f["Kind"] == "pixel"
        }
        auth = "#key=" + host.ep["Token"]
        browser = pw.chromium.launch(executable_path=args.chromium, args=["--no-sandbox"])
        done.callback(browser.close)
        if args.output:
            args.output.mkdir(parents=True, exist_ok=True)

        for width, height in ((640, 480), (390, 810)):
            page = browser.new_page(viewport={"width": width, "height": height}, has_touch=True, device_scale_factor=2)
            errors = []
            page.on("pageerror", lambda e: errors.append(str(e)))
            host.api("interface-language", Value="en")
            page.goto(host.ep["URL"] + "/" + auth)
            page.locator('#home-navigation [data-page="buildings"]').tap()
            page.locator("#community-panel > summary").tap()
            page.get_by_role("link", name="Open house").tap()
            expect(page.locator("#inventory-capacity")).to_contain_text("Furniture space 2 / 8")
            assert page.evaluate("document.documentElement.scrollWidth <= innerWidth")
            page.locator("#inventory-category").select_option("materials")
            page.locator("#inventory-sort").select_option("quantity")
            expect(page.locator("#inventory-results .inventory-card").first).to_contain_text("×7")
            page.locator("#inventory-view").select_option("list")
            page.locator("#inventory-results .inventory-card").first.tap()
            page.locator("#stack-quantity").fill("3")
            page.locator("#stack-split").tap()
            expect(page.locator("#inventory-results .inventory-quantity")).to_have_count(2)
            page.locator("#stack-merge").tap()
            expect(page.locator("#inventory-results .inventory-quantity")).to_have_count(1)
            page.locator("#inventory-filter").fill("cloth")
            expect(page.locator("#inventory-results .inventory-card")).to_have_count(1)
            page.locator("#inventory-filter").fill("")
            page.locator("#inventory-category").select_option("")
            page.locator("#inventory-view").select_option("grid")
            expect(page.locator("#inventory-results .inventory-card",has_text="Decoration")).to_have_count(1)
            expect(page.locator("#inventory-results .inventory-card",has_text="Decoration")).to_contain_text("×3")
            expect(page.locator("#house-items option",has_text="Decoration")).to_have_count(3)
            if args.output and width == 640:
                inventory = page.locator("section[aria-labelledby=inventory-title]")
                inventory.screenshot(path=args.output / "inventory-640.png", scale="css")
            page.locator("#interior-edit").check()
            expect(page.locator("#interior")).to_have_attribute("data-edit", "true")
            page.locator("#house-gallery > summary").tap()
            gallery = page.locator("#fragment-gallery .gallery-card")
            expect(gallery).to_have_count(3)
            raw = expected_first[sorted(expected_first)[0]]
            sample = """(cv,raw) => {
              const c=cv.getContext('2d'), n=cv.width/8;
              return Array.from({length:64},(_,i)=> {
                const px=c.getImageData(Math.floor((i%8+.5)*n),Math.floor((Math.floor(i/8)+.5)*n),1,1).data;
                return px[3]===255&&[...px.slice(0,3)].map(v=>v.toString(16).padStart(2,'0')).join('')===raw.slice(i*6,i*6+6);
              }).every(Boolean);
            }"""
            assert gallery.first.locator("canvas").evaluate(sample, raw)
            gallery.first.get_by_role("button", name="Show pixel fragment").tap()
            expect(page.locator("#artwork-dialog")).to_be_visible()
            assert page.locator("#artwork-preview canvas").evaluate(sample, raw)
            page.locator("#artwork-close").tap()
            gallery.nth(0).locator("input").check()
            gallery.nth(1).locator("input").check()
            page.locator("#artwork-name").fill("Willow windows")
            page.locator("#artwork-create").tap()
            expect(page.locator("#artwork-gallery")).to_contain_text("Willow windows")
            expect(page.locator(".interior-artwork")).to_contain_text("Willow windows")
            if args.output and width == 390:
                page.locator("#house-gallery").screenshot(path=args.output / "gallery-phone.png", scale="css")
            page.get_by_role("button", name="Disassemble mosaic and keep fragments").tap()
            expect(page.locator("#artwork-gallery .gallery-card")).to_have_count(0)
            assert all(expected_first[t["ID"]] == t["Pixels"] for t in host.api("world", Value="house", Other=home)["Items"] if t["Kind"] == "pixel")

            host.api("interface-language", Value="de")
            page.reload()
            expect(page.locator("#inventory-title")).to_have_text("Haushaltsinventar")
            expect(page.locator("#interior-title")).to_have_text("Grundriss")
            page.locator("#inventory-category").select_option("artwork")
            page.locator("#inventory-results .inventory-card").first.tap()
            expect(page.locator("#item-pixel")).to_have_text("Pixelfragment ansehen")
            page.locator("#theme-choice").select_option("dark")
            expect(page.locator("html")).to_have_attribute("data-theme", "dark")
            assert host.api("status")["Theme"] == "dark"
            assert not errors, errors
            page.close()

        host.api("interface-language", Value="en")
        embedded = browser.new_page(viewport={"width": 640, "height": 480}, has_touch=True)
        embedded.goto(host.ep["URL"] + "/habitat.html" + auth)
        canvas = embedded.locator("#embedded-world")
        expect(embedded.locator("#embedded-building option")).to_have_count(1)
        embedded.locator("#embedded-building").select_option(home)
        rect = canvas.bounding_box()
        canvas.tap(position={"x": (28+400*.584)*rect["width"]/640, "y": (44+690*.218)*rect["height"]/305-8})
        expect(embedded.locator("#embedded-building")).to_have_value(home)
        embedded.locator("#embedded-building-open").tap()
        expect(embedded.locator("#inventory-title")).to_be_visible()
        print("Touch navigation at 640×480 and 390×810, stacks, physical layout mode, all 64 stored pixels, gallery disassembly, theme and German controls passed.", flush=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--binary", required=True, type=Path)
    parser.add_argument("--chromium")
    parser.add_argument("--output", type=Path)
    run(parser.parse_args())
