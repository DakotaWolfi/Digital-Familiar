#!/usr/bin/env python3
"""Check disposable full-size previews in a phone-sized owner dashboard."""
import argparse
from pathlib import Path
import tempfile

from playwright.sync_api import expect, sync_playwright

from demo import Device


def run(args):
    with tempfile.TemporaryDirectory() as tmp, sync_playwright() as browser:
        host = Device(Path(tmp), "Connections", "desktop", [str(args.binary.resolve())])
        try:
            artist = host.api("create", Name="Jenna")["ID"]
            host.api("world", Value="pause-world")
            before = host.api("world", Value="pigment-reserves", ID=artist)
            engine=browser.chromium.launch(executable_path=args.chromium,args=["--no-sandbox"])
            page=engine.new_page(viewport={"width": 440, "height": 930})
            errors=[]
            page.on("pageerror",lambda error:errors.append(str(error)))
            page.goto(host.ep["URL"]+"/?page=settings#key="+host.ep["Token"])
            page.locator("#art-tools > summary").click()
            page.locator("#art-developer").check()
            page.locator("#art-size").select_option("1024")
            page.locator("#art-procedural").click()
            report=page.locator("#art-preview-report")
            expect(report).to_contain_text("1024 × 1024",timeout=10000)
            image=page.locator("#art-preview img")
            expect(image).to_be_visible()
            page.wait_for_function("""() => document.querySelector('#art-preview img').naturalWidth === 1024""")
            assert image.evaluate("img => img.naturalWidth===1024 && img.naturalHeight===1024 && img.width < innerWidth")
            if args.screenshots:
                args.screenshots.mkdir(parents=True,exist_ok=True)
                page.locator("#art-tools").screenshot(path=str(args.screenshots/"connections-painting-1024.png"))
            page.locator("#art-discard").click()
            expect(image).to_have_count(0)
            assert before==host.api("world",Value="pigment-reserves",ID=artist)
            page.locator("#pigment-reserve-panel > summary").click()
            expect(page.locator("#pigment-balances")).to_contain_text("Portable reserve")
            assert not errors,errors
            print("1024×1024 PNG decoded at full natural dimensions on mobile. Preview discarded with reserves unchanged.")
        finally:
            host.close()


if __name__ == "__main__":
    parser=argparse.ArgumentParser()
    parser.add_argument("--binary",type=Path,required=True)
    parser.add_argument("--chromium")
    parser.add_argument("--screenshots",type=Path)
    run(parser.parse_args())
