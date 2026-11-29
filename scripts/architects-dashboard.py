#!/usr/bin/env python3
"""Exercise the overview and project helper picker against a running local host."""
import argparse
from pathlib import Path
from tempfile import TemporaryDirectory

from playwright.sync_api import expect, sync_playwright

from demo import Device


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--binary", required=True)
    parser.add_argument("--chromium")
    args = parser.parse_args()
    with TemporaryDirectory() as tmp, sync_playwright() as pw:
        host = Device(Path(tmp), "Household", "desktop", [str(Path(args.binary).resolve())])
        try:
            host.api("world", Value="settings", Text='{"Limit":48,"Discovery":0,"Carry":1,"Storage":16,"Autonomous":false,"Paused":true}')
            builder = host.api("create", Name="Aster", Value="fox")
            helper = host.api("create", Name="Bramble", Value="cat")
            extra = host.api("create", Name="Cedar", Value="dragon")
            host.api("palette", ID=builder["ID"], Hosts=["#124baf"] * 7, Text='{"Style":"classic","Tag":"heart","Primary":"#ff0099","Secondary":"#665577","Buckle":"#eac577","Glow":"#66e4db"}')
            host.api("interface-language", Value="de")
            p = host.api("world", Value="build", ID=builder["ID"], Name="den", X=480, Y=700)
            browser = pw.chromium.launch(executable_path=args.chromium, args=["--no-sandbox"])
            for width, height, ratio in [(1000, 680, 1), (640, 480, 1.25), (390, 810, 2)]:
                page = browser.new_page(viewport={"width": width, "height": height}, device_scale_factor=ratio)
                page.add_init_script("localStorage.setItem('familiar-language','de')")
                page.goto(host.ep["URL"] + "/#key=" + host.ep["Token"])
                errors = []
                page.on("pageerror", lambda e: errors.append(str(e)))
                expect(page.locator("#cards .card")).to_have_count(3, timeout=15000)
                expect(page.locator("#cards .card .portrait")).to_have_count(3)
                row = page.locator("#cards .card").filter(has_text="Aster")
                expect(row.locator(".where")).to_contain_text("Lebt hier")
                img = row.locator("img")
                expect(img).to_have_js_property("naturalWidth", 32)
                expect(img).to_have_js_property("naturalHeight", 32)
                assert img.evaluate("""image => {
                  const src=new URL(image.src), c=document.createElement('canvas');
                  c.width=c.height=32;
                  const ctx=c.getContext('2d');
                  ctx.drawImage(image,0,0);
                  const rgba=ctx.getImageData(0,0,32,32).data;
                  let fur=false,collar=false;
                  for(let i=0;i<rgba.length;i+=4){
                    fur ||= rgba[i]===18 && rgba[i+1]===75 && rgba[i+2]===175 && rgba[i+3]===255;
                    collar ||= rgba[i]===255 && rgba[i+1]===0 && rgba[i+2]===153 && rgba[i+3]===255;
                  }
                  return fur && collar && src.searchParams.get('species')==='fox' &&
                    getComputedStyle(image).imageRendering==='pixelated';
                }""")
                page.locator("#theme-choice").select_option("dark")
                attr = row.locator("img").element_handle()
                row.locator("input").check()
                row.locator("select").select_option(host.id)
                row.locator("select").blur()
                page.wait_for_timeout(5400)
                assert img.evaluate("(image,prior)=>image===prior", attr)
                expect(row.locator("input")).to_be_checked()
                expect(row.locator("select")).to_have_value(host.id)
                assert page.evaluate("document.documentElement.scrollWidth <= innerWidth")
                assert not errors, errors
                page.close()
            page = browser.new_page(viewport={"width": 640, "height": 480})
            page.goto(host.ep["URL"] + "/?id=" + builder["ID"] + "&world=1#key=" + host.ep["Token"])
            page.locator("#projects").select_option(p["ID"])
            choices = page.locator("#build-helper-choices")
            expect(choices.locator("img")).to_have_count(2)
            for f in (helper, extra):
                choices.locator(f'input[value="{f["ID"]}"]').check()
            choices.locator("input").last.blur()
            page.wait_for_timeout(4100)
            expect(choices.locator("input:checked")).to_have_count(2)
            page.locator("#cooperate").click()
            expect(choices.locator("input:disabled")).to_have_count(2)
            project = next(x for x in host.api("world", Value="list")["Projects"] if x["ID"] == p["ID"])
            assert set(project["Helpers"]) == {helper["ID"], extra["ID"]}
            browser.close()
        finally:
            host.close()
    print("Overview crop, customised pixels and collar, German status, themes and refresh; two local helper portraits, stable selection and persisted invitations.")


if __name__ == "__main__":
    main()
