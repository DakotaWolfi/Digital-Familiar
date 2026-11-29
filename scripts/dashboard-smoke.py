#!/usr/bin/env python3
"""Owner interaction regression at the PT35 layout and a phone viewport."""
import argparse
import contextlib
import os
from pathlib import Path
import tempfile
from playwright.sync_api import sync_playwright, expect
from demo import Device

def main():
    parser=argparse.ArgumentParser();parser.add_argument("--binary",required=True);parser.add_argument("--chromium");args=parser.parse_args()
    with tempfile.TemporaryDirectory() as tmp,sync_playwright() as pw,contextlib.ExitStack() as done:
        root=Path(tmp)
        host=Device(root,"Desk","desktop",[str(Path(args.binary).resolve())]);done.callback(host.close)
        phone=Device(root,"Phone","portable",[str(Path(args.binary).resolve())]);done.callback(phone.close)
        phone.api("join",Invitation=host.api("invite"))
        f=host.api("create",Name="Silver")["ID"]
        host.api("create",Name="Rust")
        browser=pw.chromium.launch(executable_path=args.chromium,headless=True,args=["--no-sandbox"]);done.callback(browser.close)
        for width,height in [(640,480),(390,810)]:
            if width==390: f=host.api("create",Name="Frost")["ID"]
            page=browser.new_page(viewport={"width":width,"height":height})
            errors=[];page.on("pageerror",lambda error:errors.append(str(error)))
            page.goto(host.ep["URL"]+"/?id="+f+"#key="+host.ep["Token"])
            page.wait_for_selector("#vitals dd")
            page.get_by_role("button",name="Rest",exact=True).click()
            expect(page.locator("#activitycaption")).to_contain_text("resting",timeout=16000)
            assert host.api("get",ID=f)["Schedule"]["Activity"]=="resting"
            page.get_by_text("Virtual toys and favourite spot",exact=True).click()
            page.locator("#kind").select_option("puzzle")
            page.locator("#place").click()
            page.locator("#habitat").click(position={"x":80,"y":45})
            page.wait_for_selector("#objects option",state="attached")
            page.locator("#offer").click()
            expect(page.locator("#activitycaption")).to_contain_text("thinking",timeout=16000)
            assert page.evaluate("document.documentElement.scrollWidth <= innerWidth")
            page.locator("#network summary").click()
            expect(page.locator("#netinfo")).to_contain_text("running",timeout=16000)
            page.locator("#copydiag").click()
            assert host.id not in page.locator("#exported").input_value() and host.ep["Token"] not in page.locator("#exported").input_value()
            page.locator("#destination").select_option(phone.id);page.locator("#move").click()
            expect(page.locator("#progress")).to_contain_text("released ownership",timeout=16000)
            assert phone.api("get",ID=f)["ID"]==f
            assert phone.api("return-home",ID=f)["Ready"]
            assert not errors,errors
            page.close()
        print("640×480 and 390×810: real interactions, toy placement, inspection, redacted diagnostics, destination selection and durable migration passed.")
if __name__=="__main__":main()
