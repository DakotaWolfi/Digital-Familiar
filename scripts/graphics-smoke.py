#!/usr/bin/env python3
"""Exercise the shared renderer and record comparison screenshots in Chromium."""
import argparse
import json
import re
import time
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
        host.api("world", Value="settings", Text=json.dumps({
            "Limit": 48, "Discovery": 0, "Carry": 1, "Storage": 16, "Autonomous": False, "Paused": True
        }))
        for i, (name, species) in enumerate(zip(("Fern", "Ochre", "Smilodon", "Mistral"), ("wolf", "fox", "sabertooth", "snow-leopard"))):
            f = host.api("create", Name=name, Value=species)
            host.api("world", Value="desktop-place", ID=f["ID"], X=180+205*i, Y=740)
        subjects = host.api("status")["Residents"]
        target = next(f for f in subjects if f["Species"] == "snow-leopard")
        host.api("world", Value="place", Name="ball", X=365, Y=850)
        host.api("world", Value="place", Name="wood", X=635, Y=865)
        host.api("world", Value="place", Name="crystal", X=510, Y=886)
        host.api("world", Value="place", Name="stone", X=838, Y=868)
        colors = [(i*4, 255-i, i) for i in range(63)] + [(255, 0, 255)]
        pixels = "".join(f"{r:02x}{g:02x}{b:02x}" for r, g, b in colors)
        pixel = host.api("world", Value="pixel-import", Name="8", Reserve=True, Text=pixels, X=955, Y=850)
        site = host.api("world", Value="build", ID=target["ID"], Name="shelter", X=835, Y=495)
        home = host.api("world", Value="build", ID=target["ID"], Name="den", X=155, Y=455)
        workshop = host.api("world", Value="build", ID=target["ID"], Name="community workshop", X=380, Y=480)
        warehouse = host.api("world", Value="build", ID=target["ID"], Name="community warehouse", X=605, Y=430)
        host.stop()
        store = host.path / "host.json"
        state = json.loads(store.read_text())
        for building in (home, workshop, warehouse):
            state["Projects"][building["ID"]].update(Finished=int(time.time()), Stage=3)
        state["Projects"][site["ID"]]["Stage"] = 1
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
        for mode, prefix in (("eco", "/illustrated.png?"), ("classic", "/palette.png?"), ("full", "/illustrated.png?")):
            host.api("graphics", Value=mode)
            page.locator("#refresh").click()
            expect(page.locator("#graphics-quality")).to_have_value(mode)
            for species in SPECIES:
                page.locator("#newspecies").select_option(species)
                preview = page.locator("#create-preview")
                expect(preview).to_have_attribute("src", re.compile("^"+re.escape(prefix)))
                preview.evaluate("element => element.decode()")
                if args.output and mode != "eco":
                    for size in (80, 160):
                        preview.evaluate("(img, size) => { img.width = img.height = size; }", size)
                        shot = preview.screenshot(scale="css")
                        portraits[size, mode, species] = shot
            habitat = browser.new_page(viewport={"width": 640, "height": 480}, device_scale_factor=2, reduced_motion="reduce")
            habitat.goto(url + "/habitat.html#key=" + host.ep["Token"])
            expect(habitat.locator("#embedded-resident option")).to_have_count(4)
            assert habitat.evaluate("document.documentElement.scrollWidth <= innerWidth")
            canvas = habitat.locator("#embedded-world")
            assert canvas.evaluate("""(canvas, fragment) => {
              const c=canvas.getContext('2d'), dpi=canvas.width/640;
              const left=Math.round(28+fragment.x*584/1000-12), top=Math.round(44+fragment.y*218/1000-12);
              return fragment.colors.every((expected,i) => {
                const x=Math.floor((left+(i%8)*3+1)*dpi),y=Math.floor((top+Math.floor(i/8)*3+1)*dpi);
                const [r,g,b,a]=c.getImageData(x,y,1,1).data;
                return a===255&&r===expected[0]&&g===expected[1]&&b===expected[2];
              });
            }""", dict(x=pixel["X"], y=pixel["Y"], colors=colors)), mode
            selector = habitat.locator("#embedded-building")
            selector.select_option(warehouse["ID"])
            expect(selector).to_have_attribute("title", "Community Warehouse")
            hit = canvas.bounding_box()
            habitat.mouse.move(hit["x"]+(28+605*584/1000)*hit["width"]/640, hit["y"]+(44+430*218/1000)*hit["height"]/305)
            expect(canvas).to_have_attribute("title", "Community Warehouse")
            if args.output and mode != "eco":
                habitat.wait_for_timeout(650)
                habitat.screenshot(path=args.output / (mode+".png"), scale="css")
            habitat.close()

        page.goto(url + "/?id=" + target["ID"])
        expect(page.locator("#petname")).to_have_text("Mistral")
        page.locator('#home-navigation [data-page="settings"]').click()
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
        expect(page.locator("#display-settings > summary")).to_have_text("Appearance and language")
        assert not errors, errors

        if args.output:
            for size, name in ((80, "species"), (160, "species-enlarged")):
                comparison_sheet(portraits, size, args.output / (name+".png"))
        print("Graphics modes, live species previews, reduced motion, bilingual switching, 640×480 layout, full building name and all 64 fragment colors passed.")


def comparison_sheet(portraits, size, output):
    from PIL import Image, ImageDraw, ImageFont

    margin, gutter = 18, 8
    width, height = (size*2 + 24), size + 47
    sheet = Image.new("RGB", (3*width+2*margin, 3*height+70), "#f6f1e7")
    labels = ImageDraw.Draw(sheet)
    font = ImageFont.load_default(size=13)
    for i, species in enumerate(SPECIES):
        x, y = margin+(i % 3)*width, 52+(i//3)*height
        labels.text((x+1, y), species.replace("-", " ").title(), fill="#1e3c36", font=font)
        for j, mode in enumerate(("classic", "full")):
            dx = x+j*(size+gutter)
            portrait = Image.open(BytesIO(portraits[size, mode, species])).convert("RGB")
            # CSS clipping can include one extra edge pixel when the page
            # places a portrait at a fractional vertical coordinate.
            assert all(size <= pixels <= size+1 for pixels in portrait.size), portrait.size
            portrait = portrait.crop((0, 0, size, size))
            sheet.paste(portrait, (dx, y+20))
            labels.text((dx+2, y+size+23), "Classic" if j == 0 else "Illustrated Full", fill="#43534a", font=font)
    labels.text((margin, 16), f"Digital Familiar · {size} x {size} px per portrait", fill="#1e3c36", font=ImageFont.load_default(size=19))
    sheet.save(output, optimize=True)


if __name__ == "__main__":
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--binary", required=True, type=Path)
    p.add_argument("--chromium")
    p.add_argument("--output", type=Path)
    args = p.parse_args()
    if args.output:
        args.output.mkdir(parents=True, exist_ok=True)
    run(args)
