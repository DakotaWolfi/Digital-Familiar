#!/usr/bin/env python3
"""Owner interaction regression at the PT35 layout and a phone viewport."""
import argparse
import contextlib
import json
import time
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
        host.api("world",Value="settings",Text='{"Limit":48,"Discovery":0,"Carry":1,"Storage":16,"Autonomous":false,"Paused":true}')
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
            prior={o["ID"] for o in (host.api("world",Value="list")["Objects"] or [])}
            page.locator("#kind").select_option("puzzle")
            page.locator("#place").click()
            page.locator("#habitat").click(position={"x":80,"y":45})
            expect(page.locator("#objects option",has_text="puzzle")).to_have_count(
                1+sum(o["Kind"]=="puzzle" for o in (host.api("world",Value="list")["Objects"] or []) if o["ID"] in prior))
            puzzle=next(o for o in (host.api("world",Value="list")["Objects"] or []) if o["Kind"]=="puzzle" and o["ID"] not in prior)
            expect(page.locator("#objects")).to_have_value(puzzle["ID"],timeout=12000)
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
            page.locator("#familiarsettings summary").first.click()
            page.locator("#editname").fill("Wölfchen 雪")
            page.locator("#renamefamiliar").click()
            expect(page.locator("#petname")).to_have_text("Wölfchen 雪",timeout=12000)
            page.locator("#paletteeditor summary").click()
            page.locator("#hex0").fill("#10df40")
            page.locator("#collar-style").select_option("cyber")
            page.locator("#collar-tag").select_option("heart")
            page.locator("#collar-hex-Primary").fill("#416899")
            page.locator("#savepalette").click()
            expect(page.locator("#notice")).to_have_text("Appearance saved.",timeout=12000)
            assert host.api("get",ID=f)["Preferences"]["digital-familiar/palette/1"][0]=="#10df40"
            collar=json.loads(host.api("get",ID=f)["Preferences"]["digital-familiar/accessories/collar/1"][0])
            assert collar["Primary"]=="#416899" and collar["Tag"]=="heart"
            page.locator("#desktop-habitat > summary").click()
            expect(page.locator("#desktop-mode")).to_have_value("primary")
            expect(page.locator("#desktop-topology")).to_contain_text("desktop companion")
            page.locator("#about summary").click()
            expect(page.locator("#buildinfo")).to_contain_text("Digital Familiar "+(Path(__file__).resolve().parents[1]/"VERSION").read_text().strip(),timeout=12000)
            assert page.get_by_role("link",name="GitHub repository").get_attribute("href")=="https://github.com/DakotaWolfi/Digital-Familiar"
            page.locator("#worldview > summary").click()
            expect(page.locator("#worldsummary")).to_contain_text("Simulation paused",timeout=12000)
            page.locator("#worldx").fill("850")
            page.locator("#worldy").fill("810")
            page.locator("#supplykind").select_option("wood")
            page.locator("#worldsupply").click()
            expect(page.locator('#worlditems').locator('option',has_text='Wood')).to_have_count(1,timeout=12000)
            wood=next(t for t in host.api("world",Value="list")["Objects"] if t["Kind"]=="wood")
            page.locator("#worlditems").select_option(wood["ID"])
            page.locator("#worldx").fill("740")
            page.locator("#worldmove").click()
            expect(page.locator("#worldmove")).to_be_enabled()
            moved=host.api("world",Value="inspect",Other=wood["ID"])
            assert moved["X"]==740
            page.locator("#worlditems").select_option(wood["ID"])
            expect(page.locator("#worlditems")).to_have_value(wood["ID"])
            with page.expect_response(lambda r: r.url.endswith("/local") and r.request.post_data_json.get("Value")=="give") as given:
                page.locator("#giveworld").click()
            result=given.value.json()
            assert not result["Error"],result["Error"]
            assert host.api("world",Value="list",ID=f)["Inventory"][0]["ID"]==wood["ID"]
            expect(page.locator("#inventory")).to_have_value(wood["ID"],timeout=12000)
            page.locator("#recipe").select_option("den")
            build=page.locator("#worldbuild")
            build.click()
            # Blueprint details also contain "Frame" before the build request
            # completes. Wait for the created project and its selection first.
            expect(build).to_be_enabled(timeout=12000)
            project=next(p for p in host.api("world",Value="list")["Projects"] if p["Owner"]==f and p["Kind"]=="den")
            expect(page.locator("#projects")).to_have_value(project["ID"],timeout=12000)
            expect(page.locator("#projectdetail")).to_contain_text("Frame",timeout=12000)
            page.locator("#buildpause").click()
            expect(page.locator("#projectdetail")).to_contain_text("paused",timeout=12000)
            assert host.api("world",Value="inspect",Other=project["ID"])["Paused"]
            page.locator("#deletefamiliar").click()
            expect(page.locator("#deletetitle")).to_contain_text("Wölfchen 雪")
            page.locator("#deleteconfirm").fill("Wrong name")
            page.locator("#deletionapply").click()
            expect(page.locator("#deleteerror")).to_contain_text("typing the current familiar name",timeout=12000)
            page.locator("#deleteconfirm").fill("Wölfchen 雪")
            page.locator("#deletionapply").click()
            expect(page.locator("#notice")).to_contain_text("A private copy was saved",timeout=12000)
            assert all(r["ID"]!=f for r in host.api("status")["Residents"])
            assert not errors,errors
            page.close()
        f=host.api("create",Name="Wölfchen",Value="fox")["ID"]
        den=host.api("world",Value="build",ID=f,Name="den",X=620,Y=740)
        assert host.api("evacuate",Value="persist")["SafeShutdown"]
        # Prime a completed structure in the disposable store. Construction
        # progress is exercised separately by the runtime fixtures.
        host.stop()
        path=host.path/"host.json"
        data=json.loads(path.read_text(encoding="utf-8"))
        data["Projects"][den["ID"]].update(Finished=int(time.time()),Stage=2)
        path.write_text(json.dumps(data),encoding="utf-8")
        host.start()
        ball=host.api("world",Value="place",Name="ball",X=600,Y=740)
        house_browser=browser.new_context(viewport={"width":640,"height":680})
        page=house_browser.new_page()
        page.goto(host.ep["URL"]+"/?house="+den["ID"]+"#key="+host.ep["Token"])
        expect(page.locator("#house-title")).to_have_text("Wölfchen’s House")
        expect(page.locator("#house-usage")).to_contain_text("0/40")
        page.locator("#house-loose").select_option(ball["ID"])
        page.locator("#house-store").click()
        expect(page.locator("#house-usage")).to_contain_text("1/40")
        expect(page.locator("#house-items")).to_have_value(ball["ID"])
        assert all(o["ID"]!=ball["ID"] for o in host.api("status")["Objects"])
        expect(page.locator("#item-inspection")).to_contain_text("Wölfchen")
        target=page.locator(f'.room-item[data-id="{ball["ID"]}"]')
        target.hover()
        expect(page.locator("#item-hover")).to_contain_text("Ball")
        target.click()
        expect(page.locator("#item-inspection")).to_contain_text("Ball")
        expect(target).to_have_attribute("aria-pressed","true")
        page.emulate_media(color_scheme="dark")
        expect(page.locator("html")).to_have_attribute("data-theme","dark")
        page.locator("#theme-choice").select_option("light")
        expect(page.locator("html")).to_have_attribute("data-theme","light")
        assert page.locator("#refresh").evaluate("""el => {
            const s=getComputedStyle(el);
            return s.color==='rgb(33, 54, 51)'&&s.backgroundColor==='rgb(255, 255, 255)';
        }""")
        second=page.context.new_page()
        second.goto(page.url)
        expect(second.locator("html")).to_have_attribute("data-theme","light")
        page.locator("#theme-choice").select_option("dark")
        expect(second.locator("html")).to_have_attribute("data-theme","dark")
        page.reload()
        expect(page.locator("html")).to_have_attribute("data-theme","dark")
        second.close()
        page.locator('.room-floor[data-room="pantry"]').scroll_into_view_if_needed()
        box=page.locator('.room-floor[data-room="pantry"]').bounding_box()
        begin=target.bounding_box()
        assert begin and box and 0<begin["y"]<680 and 0<box["y"]<680
        page.mouse.move(begin["x"]+begin["width"]/2,begin["y"]+begin["height"]/2)
        page.mouse.down()
        page.mouse.move(box["x"]+box["width"]*.64,box["y"]+box["height"]*.56,steps=12)
        page.mouse.up()
        expect(page.locator('.room-floor[data-room="pantry"]').locator(target)).to_have_count(1)
        stored=host.api("world",Value="house",Other=den["ID"])["Items"]
        assert stored[0]["Interior"]["Room"]=="pantry" and stored[0]["ID"]==ball["ID"]
        target.click(button="right")
        expect(page.locator("#interior-menu")).to_be_visible()
        page.locator("#item-room").select_option("playroom")
        page.locator("#house-arrange").click()
        page.locator("#item-menu-close").click()
        expect(page.locator('.room-floor[data-room="playroom"]').locator(target)).to_have_count(1)
        touch=browser.new_context(viewport={"width":390,"height":810},has_touch=True,is_mobile=True)
        touch_page=touch.new_page()
        touch_page.goto(host.ep["URL"]+"/?house="+den["ID"]+"#key="+host.ep["Token"])
        touched=touch_page.locator(f'.room-item[data-id="{ball["ID"]}"]')
        touched.tap()
        expect(touch_page.locator("#item-inspection")).to_contain_text("Ball")
        expect(touched).to_have_attribute("aria-pressed","true")
        touch.close()
        page.locator("#house-visitor").select_option(f)
        page.locator("#house-enter").click()
        expect(page.locator("#house-occupants")).to_contain_text("Wölfchen")
        expect(page.locator("#interior [data-resident]")).to_have_count(1)
        expect(page.locator("#house-history")).to_contain_text("Stored")
        page.get_by_role("button",name="Call outside").click()
        expect(page.locator("#house-occupants").locator("li")).to_have_count(0)
        expect(page.locator("#interior [data-resident]")).to_have_count(0)
        page.locator("#item-menu-open").click()
        page.locator("#house-take").click()
        page.locator("#item-menu-close").click()
        expect(page.locator("#house-usage")).to_contain_text("0/40")
        assert any(o["ID"]==ball["ID"] for o in host.api("status")["Objects"])
        page.close()
        house_browser.close()
        print("House inspector verified system theme, dark mode across tabs, hover and click, drag, room actions, authoritative occupancy and same-ID retrieval.")
        page=browser.new_page(viewport={"width":640,"height":480})
        errors=[];page.on("pageerror",lambda error:errors.append(str(error)))
        page.goto(host.ep["URL"]+"/?id="+f+"#key="+host.ep["Token"])
        page.locator("#mindpanel > summary").click()
        expect(page.locator("#species")).to_have_value("fox")
        page.locator("#species").select_option("cat")
        page.locator("#speechlang").select_option("de")
        page.locator("#savehistory").check()
        page.locator("#savemind").click()
        expect(page.locator("#savemind")).to_be_enabled()
        page.locator("#message").fill("Was machst du?")
        page.locator("#talk").click()
        expect(page.locator("#speech")).to_contain_text("Meine aktuelle Aktivität")
        expect(page.locator("#recentconversation")).to_contain_text("Wölfchen")
        page.get_by_text("Inference diagnostics",exact=True).click()
        page.locator("#language-test").click()
        expect(page.locator("#language-result")).to_contain_text("Meine aktuelle Aktivität")
        expect(page.locator("#diagnostic-output")).to_contain_text("Antworte ausschliesslich auf Deutsch")
        assert "Wölfchen" not in page.locator("#diagnostic-output").inner_text()
        page.locator("#providerpanel summary").click()
        page.locator("#interface-language").select_option("de")
        page.locator("#uilanguage").click()
        expect(page.locator("#refresh")).to_have_text("Aktualisieren",timeout=12000)
        expect(page.locator("#petname")).to_have_text("Wölfchen")
        assert host.api("status")["Language"]=="de"
        assert host.api("get",ID=f)["ID"]==f and not errors,errors
        page.close()
        print("Language fixture: separate interface and speech settings, species selection and asynchronous offline history passed.")
        print("640×480 and 390×810: real interactions, toy placement, inspection, redacted diagnostics, durable migration, rename, RGB preview settings, About, world editing, inventory, blueprints and confirmed deletion passed.")
if __name__=="__main__":main()
