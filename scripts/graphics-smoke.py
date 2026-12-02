#!/usr/bin/env python3
"""Exercise the shared renderer and record comparison screenshots in Chromium."""
import argparse
import re
from contextlib import ExitStack
from io import BytesIO
from pathlib import Path
import tempfile

from playwright.sync_api import expect, sync_playwright
from demo import Device

SPECIES = ("wolf", "fox", "cat", "dragon", "sabertooth", "snow-leopard", "panther", "cheetah", "dog")


def run(args):
    with tempfile.TemporaryDirectory() as tmp, sync_playwright() as pw, ExitStack() as done:
        host = Device(Path(tmp), "Willow Workshop", "desktop", [str(args.binary.resolve())])
        done.callback(host.close)
        for i, (name, species) in enumerate(zip(("Fern", "Ochre", "Smilodon", "Mistral"), ("wolf", "fox", "sabertooth", "snow-leopard"))):
            f = host.api("create", Name=name, Value=species)
            host.api("world", Value="desktop-place", ID=f["ID"], X=180+205*i, Y=740)
        subjects = host.api("status")["Residents"]
        target = next(f for f in subjects if f["Species"] == "snow-leopard")
        host.api("world", Value="place", Name="ball", X=365, Y=850)
        host.api("world", Value="place", Name="wood", X=635, Y=865)
        host.api("world", Value="build", ID=target["ID"], Name="den", X=550, Y=510)
        # Stage a real finished building alongside the construction site.
        import json
        import time
        workshop = host.api("world", Value="build", ID=target["ID"], Name="workbench", X=210, Y=460)
        host.stop()
        store = host.path / "host.json"
        state = json.loads(store.read_text())
        state["Projects"][workshop["ID"]].update(Finished=int(time.time()), Stage=3)
        store.write_text(json.dumps(state), encoding="utf-8")
        host.start()

        browser = pw.chromium.launch(executable_path=args.chromium, args=["--no-sandbox"])
        done.callback(browser.close)
        page = browser.new_page(viewport={"width": 640, "height": 480}, device_scale_factor=2)
        errors = []
        page.on("pageerror", lambda e: errors.append(str(e)))
        url = host.ep["URL"]
        start = "/#key=" + host.ep["Token"]
        page.goto(url + start)
        expect(page.locator("html")).to_have_attribute("data-graphics", "eco")
        expect(page.locator("#newspecies option")).to_have_count(len(SPECIES))

        portraits = {}
        for mode, prefix in (("classic", "/palette.png?"), ("full", "/illustrated.png?")):
            host.api("graphics", Value=mode)
            page.locator("#refresh").click()
            expect(page.locator("#graphics-quality")).to_have_value(mode)
            for species in SPECIES:
                page.locator("#newspecies").select_option(species)
                preview = page.locator("#create-preview")
                expect(preview).to_have_attribute("src", re.compile("^"+re.escape(prefix)))
                preview.evaluate("element => element.decode()")
                if args.output:
                    portraits[mode, species] = preview.screenshot(scale="css")
            if args.output:
                habitat = browser.new_page(viewport={"width": 640, "height": 480}, device_scale_factor=2, reduced_motion="reduce")
                habitat.goto(url + "/habitat.html#key=" + host.ep["Token"])
                expect(habitat.locator("#embedded-resident option")).to_have_count(4)
                habitat.wait_for_timeout(500 if mode == "classic" else 1100)
                assert habitat.evaluate("document.documentElement.scrollWidth <= innerWidth")
                habitat.screenshot(path=args.output / (mode+".png"), scale="css")
                habitat.close()

        page.goto(url + "/?id=" + target["ID"])
        expect(page.locator("#petname")).to_have_text("Mistral")
        page.locator("#display-settings > summary").click()
        page.locator("#graphics-motion").check()
        expect(page.locator("#graphics-motion")).to_be_checked()
        page.locator("#interface-language").select_option("de")
        page.locator("#uilanguage").click()
        expect(page.locator("#display-settings > summary")).to_have_text("Darstellung und Sprache")
        expect(page.locator("#graphics-quality option:checked")).to_have_text("Illustration (detailliert)")
        expect(page.locator("#petname")).to_have_text("Mistral")
        assert page.evaluate("document.documentElement.scrollWidth <= innerWidth")
        assert host.api("get", ID=target["ID"])["ID"] == target["ID"]
        assert host.api("status")["ReducedMotion"]
        page.locator("#interface-language").select_option("en")
        page.locator("#uilanguage").click()
        expect(page.locator("#display-settings > summary")).to_have_text("Display and language")
        assert not errors, errors

        if args.output:
            from PIL import Image, ImageDraw, ImageFont
            sheet = Image.new("RGB", (850, 370), "#f6f1e7")
            labels = ImageDraw.Draw(sheet)
            font = ImageFont.load_default(size=13)
            for i, species in enumerate(SPECIES):
                x = 14+(i % 5)*167
                y = 52+(i//5)*156
                for j, mode in enumerate(("classic", "full")):
                    image = Image.open(BytesIO(portraits[mode, species])).convert("RGB")
                    image = image.resize((76, 76), Image.Resampling.LANCZOS)
                    sheet.paste(image, (x+j*79, y+20))
                    labels.text((x+3+j*79, y+100), "Classic" if j == 0 else "Illustrated", fill="#43534a", font=font)
                labels.text((x+2, y), species.replace("-", " ").title(), fill="#1e3c36", font=font)
            labels.text((16, 16), "Digital Familiar · Species previews", fill="#1e3c36", font=ImageFont.load_default(size=19))
            sheet.save(args.output / "species.png", optimize=True)
        print("Graphics modes, live species previews, reduced motion, bilingual switching and 640×480 layout passed.")


if __name__ == "__main__":
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--binary", required=True, type=Path)
    p.add_argument("--chromium")
    p.add_argument("--output", type=Path)
    args = p.parse_args()
    if args.output:
        args.output.mkdir(parents=True, exist_ok=True)
    run(args)
