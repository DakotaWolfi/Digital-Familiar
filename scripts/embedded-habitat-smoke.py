#!/usr/bin/env python3
"""Owner host controls and the dedicated 640 by 480 launcher view."""
import argparse
import json
from pathlib import Path
from tempfile import TemporaryDirectory

from playwright.sync_api import expect, sync_playwright

from demo import Device


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--binary", required=True)
    parser.add_argument("--chromium")
    args = parser.parse_args()
    binary = Path(args.binary).resolve()
    with TemporaryDirectory() as tmp, sync_playwright() as pw:
        root = Path(tmp)
        desk = Device(root, "Home fixture", "desktop", [str(binary)])
        peer = Device(root, "Collar Pet", "portable", [str(binary)])
        try:
            peer.api("join", Invitation=desk.api("invite"))
            peer.api("host-identity", Name="PT35", Value="portable", Target="pt35")
            desk.api("world", Value="settings", Text='{"Limit":48,"Discovery":0,"Carry":1,"Storage":16,"Autonomous":false,"Paused":true}')
            alice = desk.api("create", Name="Juniper", Value="fox")
            desk.api("create", Name="Aster")
            desk.api("create", Name="Cedar", Value="cat")
            p = desk.api("world", Value="build", ID=alice["ID"], Name="den", X=400, Y=460)
            desk.stop()
            file = desk.path / "host.json"
            state = json.loads(file.read_bytes())
            state["Projects"][p["ID"]].update(Finished=1, Stage=2)
            file.write_text(json.dumps(state))
            desk.start()
            browser = pw.chromium.launch(executable_path=args.chromium, headless=True, args=["--no-sandbox"])
            page = browser.new_page(viewport={"width": 640, "height": 480})
            errors = []
            page.on("pageerror", lambda error: errors.append(str(error)))
            page.goto(desk.ep["URL"] + "/#key=" + desk.ep["Token"])
            expect(page.locator("#cards .card")).to_have_count(3, timeout=15000)
            page.locator('#home-navigation [data-page="devices"]').click()
            page.locator("#host-directory summary").first.click()
            trust = page.locator("#trusted-host-directory li")
            expect(trust).to_contain_text("PT35")
            page.locator("#identity-name").fill("Familiar desktop")
            page.locator("#identity-save").click()
            expect(page.locator("#host")).to_contain_text("Familiar desktop")
            assert desk.api("status")["Host"]["ID"] == desk.id
            page.once("dialog", lambda dialog: dialog.accept())
            trust.get_by_role("button", name="Retire this host").click()
            expect(page.locator("#retired-host-directory")).to_contain_text(peer.id)
            assert not any(s["Host"]["ID"] == peer.id for s in desk.api("fleet")["Online"])

            page.goto(desk.ep["URL"] + "/habitat.html?mode=pt35#key=" + desk.ep["Token"])
            expect(page.locator("#embedded-resident option")).to_have_count(3, timeout=12000)
            expect(page.locator("#embedded-building")).to_contain_text("Juniper’s House")
            assert page.evaluate("document.documentElement.scrollWidth === innerWidth")
            page.locator("#embedded-resident").select_option(alice["ID"])
            page.locator("#embedded-pet").click()
            expect(page.locator("#embedded-resident")).to_contain_text("Juniper")
            assert desk.api("get", ID=alice["ID"])["Schedule"]["Activity"] == "being petted"
            page.locator("#embedded-building-open").click()
            expect(page.locator("#house-title")).to_have_text("Juniper’s House", timeout=15000)
            expect(page.locator("#house-next")).to_contain_text("Next tier materials")
            page.locator("#house-variant").select_option("3")
            page.locator("#house-variant-save").click()
            expect(page.locator("#house-exterior")).to_have_attribute("src", __import__("re").compile("variant=3"))

            page.goto(desk.ep["URL"] + "/habitat.html?mode=epaper#key=" + desk.ep["Token"])
            expect(page.locator("body")).to_have_class("embedded-habitat habitat-low")
            expect(page.locator("#embedded-building option")).to_have_count(1)
            assert not errors, errors
            browser.close()
        finally:
            peer.close()
            desk.close()
    print("PT35-sized Chromium verified host correction, retirement, non-overlay habitat, petting, house nameplates, variants and e-paper view.")


if __name__ == "__main__":
    main()
