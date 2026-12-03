#!/usr/bin/env python3
"""Exercise gallery navigation, rendering and pigment confirmation on a touch viewport."""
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
        host = Device(Path(tmp), "Colour House", "desktop", [str(args.binary.resolve())])
        done.callback(host.close)
        owner = host.api("create", Name="Iris", Value="cat")["ID"]
        host.api("world", Value="pause-world")
        gallery = host.api("world", Value="build", Name="community gallery", ID=owner, X=400, Y=690)["ID"]
        host.stop()
        store = host.path / "host.json"
        state = json.loads(store.read_text())
        state["Projects"][gallery].update(Finished=int(time.time()), Stage=2)
        objects = state.setdefault("Objects", {})
        tiles = []
        for i in range(12):
            oid = f"show-tile-{i:02}"
            objects[oid] = dict(ID=oid, Kind="pixel", State="stored", House=gallery, Host=host.id,
                                Pixels=f"{i*16:02x}80b0" * 64, PixelSize=8)
            tiles.append(oid)
        for oid, gift in (("normal", False), ("protected", True)):
            objects[oid] = dict(ID=oid, Kind="pixel", Name=oid.title(), State="stored", House=gallery, Owner=owner,
                                Pixels="ffffff" * 64, PixelSize=8, Gift=gift)
        objects["original"] = dict(ID="original", Kind="painting", Name="Morning light", State="stored", House=gallery,
                                   Owner=owner, Pixels="bc8051"*256, PixelSize=16, CraftedBy="Iris")
        state["Artworks"] = {
            "show": dict(ID="show", House=gallery, Owner=owner, Name="Twelve colours", Exhibition=True,
                         Fragments=tiles, Columns=4, Rows=3, Artists=[owner]),
            "canvas": dict(ID="canvas", House=gallery, Owner=owner, Name="Morning light", Exhibition=True,
                           Painting="original", Artists=[owner]),
        }
        store.write_text(json.dumps(state), encoding="utf-8")
        host.start()

        browser = pw.chromium.launch(executable_path=args.chromium, args=["--no-sandbox"])
        done.callback(browser.close)
        page = browser.new_page(viewport={"width": 390, "height": 810}, has_touch=True, device_scale_factor=2)
        errors = []
        page.on("pageerror", lambda error: errors.append(str(error)))
        page.goto(host.ep["URL"] + "/?house=" + gallery + "#key=" + host.ep["Token"])
        expect(page.locator("#inventory-title")).to_be_visible()
        page.get_by_text("Storage by category", exact=True).tap()
        expect(page.locator("#storage-pools")).to_contain_text("Artwork and fragments")
        page.locator("#house-gallery > summary").tap()
        works = page.locator("#artwork-gallery .gallery-card")
        mosaic = works.filter(has_text="Twelve colours")
        mosaic.get_by_role("button", name="Inspect artwork").tap()
        expect(page.locator("#artwork-preview canvas")).to_have_count(12)
        assert page.locator("#artwork-preview").evaluate("(el) => getComputedStyle(el).gridTemplateColumns.split(' ').length") == 4
        page.locator("#artwork-close").tap()
        works.filter(has_text="Morning light").get_by_role("button", name="Put painting away").tap()
        tucked = works.filter(has_text="Morning light")
        expect(tucked.get_by_role("button", name="Display painting")).to_be_enabled()
        tucked.get_by_role("button", name="Display painting").tap()
        expect(works.filter(has_text="Morning light").get_by_role("button", name="Inspect artwork")).to_be_visible()

        fragments = page.locator("#fragment-gallery .gallery-card")
        assert fragments.filter(has_text="Protected").get_by_role("button", name="Recycle fragment into pigments").count() == 0
        trash = fragments.filter(has_text="Normal").get_by_role("button", name="Recycle fragment into pigments")
        page.once("dialog", lambda dialog: dialog.dismiss())
        trash.tap()
        expect(trash).to_be_visible()
        page.once("dialog", lambda dialog: dialog.accept())
        trash.tap()
        expect(trash).to_have_count(0)
        view = host.api("world", Value="house", Other=gallery)
        assert view["Pigments"] == [16320, 16320, 16320]
        assert view["Space"]["Stored"] == 14
        assert page.evaluate("document.documentElement.scrollWidth <= innerWidth")
        assert not errors, errors
        print("Phone gallery, rectangular previews, reversible exhibition, protected gift, explicit recycle and exact pigment balance passed.")


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--binary", required=True, type=Path)
    parser.add_argument("--chromium")
    run(parser.parse_args())
