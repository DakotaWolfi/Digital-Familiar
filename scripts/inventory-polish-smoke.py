#!/usr/bin/env python3
"""Exercise the inventory and capture comparable screenshots from synthetic data."""
import argparse
from contextlib import ExitStack
import json
from pathlib import Path
import tempfile
import time

from playwright.sync_api import expect, sync_playwright
from demo import Device


def seed(host):
    host.api("world", Value="settings", Text=json.dumps({
        "Limit": 48, "Discovery": 0, "Carry": 1, "Storage": 16, "Paused": True
    }))
    a = host.api("create", Name="Aster", Value="wolf")["ID"]
    b = host.api("create", Name="Birch", Value="cat")["ID"]
    home = host.api("world", Value="build", Name="den", ID=a, X=400, Y=690)["ID"]
    away = host.api("world", Value="build", Name="den", ID=b, X=690, Y=690)["ID"]
    warehouse = host.api("world", Value="build", Name="community warehouse", ID=b, X=530, Y=710)["ID"]
    host.stop()
    store = host.path / "host.json"
    state = json.loads(store.read_bytes())
    for pid in (home, away, warehouse):
        state["Projects"][pid].update(Finished=int(time.time()), Stage=2)
    state["Projects"][away]["House"] = {"Storage": 40, "Capacity": 2, "Visitors": "owner"}
    state["Objects"] = {}

    def add(number, kind, owner=a, **extra):
        oid = f"{number:032x}"
        state["Objects"][oid] = dict(ID=oid, Kind=kind, Owner=owner, House=home, Host=host.id,
                                      State="stored", Durability=100, X=400, Y=690)
        state["Objects"][oid].update(extra)
        return oid

    shelf = add(1, "shelf", State="installed", Interior={"Room": "treasures", "X": 550, "Y": 510, "Manual": True})
    chest = add(2, "chest", State="installed", Interior={"Room": "storage", "X": 550, "Y": 460, "Manual": True})
    add(3, "stone", Interior={"Room": "storage", "X": 170, "Y": 390, "Manual": True})
    add(4, "stone", owner=b)
    for i, owner in enumerate((a, b, a, b), 5):
        add(i, "crystal", owner=owner, Shared=owner == b, ResourceOrigin="Riverside sand" if i % 2 else "Garden digging",
            Interior={"Room": "treasures", "Container": shelf, "X": 550, "Y": 510})
    add(9, "crystal", ResourceOrigin="Hillside discovery")
    add(10, "crystal", Gift=True, ResourceOrigin="A gift from a friend")
    add(11, "crystal", ResourceRarity="uncommon")
    add(12, "ball", Interior={"Room": "storage", "Container": chest, "X": 550, "Y": 460})
    store.write_text(json.dumps(state), encoding="utf-8")
    host.start()
    return home, away, warehouse, shelf, chest, b


def captures_of_companions(browser, url, output):
    page = browser.new_page(viewport={"width": 720, "height": 270}, color_scheme="light")
    page.set_content("""<!doctype html><meta charset=utf-8><style>
      body{margin:0;padding:16px;background:#f3f2eb;color:#213633;font:15px system-ui}
      main{display:grid;grid-template-columns:repeat(6,1fr);gap:8px}
      figure{margin:0;text-align:center;background:#e2ece3;border-radius:8px}
      canvas{width:100%;height:auto;display:block}figcaption{padding:5px}
    </style><main></main>""")
    page.evaluate("""async url=>{
      for(const species of ['wolf','cat'])for(const pose of ['idle','walk','greet','sleep','run','happy']){
       const figure=document.createElement('figure'),canvas=document.createElement('canvas'),caption=document.createElement('figcaption');
       canvas.width=canvas.height=128;
       const img=new Image();
       img.src=url+'/illustrated.png?mode=full&species='+species+'&pose='+pose;
       await img.decode();
       const n=img.naturalHeight,frame=pose==='idle'||pose==='sleep'?0:2;
       canvas.getContext('2d').drawImage(img,n*frame,0,n,n,0,0,128,128);
       caption.textContent=species+' · '+pose;
       figure.append(canvas,caption);document.querySelector('main').append(figure);
      }
    }""", url)
    page.locator("main").screenshot(path=output, scale="css")
    page.close()


def run(args):
    with tempfile.TemporaryDirectory() as work, sync_playwright() as pw, ExitStack() as done:
        host = Device(Path(work), "Meadow House", "desktop", [str(args.binary.resolve())])
        done.callback(host.close)
        home, vacant, warehouse, shelf, chest, traveller = seed(host)
        url, key = host.ep["URL"], "#key=" + host.ep["Token"]
        browser = pw.chromium.launch(executable_path=args.chromium, args=["--no-sandbox"])
        done.callback(browser.close)
        if args.output:
            args.output.mkdir(parents=True, exist_ok=True)
            captures_of_companions(browser, url, args.output / ("companions-before.png" if args.baseline else "companions-after.png"))
        desktop = browser.new_page(viewport={"width": 640, "height": 480}, has_touch=True, device_scale_factor=2)
        errors = []
        desktop.on("pageerror", lambda e: errors.append(str(e)))
        desktop.goto(url + "/?house=" + home + key)
        inventory = desktop.locator("section[aria-labelledby=inventory-title]")
        cards = desktop.locator("#inventory-results .inventory-card")
        crystals = cards.filter(has_text="Crystal")
        capacity = desktop.locator("#inventory-capacity")
        if args.baseline:
            expect(capacity).to_contain_text("Storage slots")
        else:
            space = host.api("world", Value="house", Other=home)["Space"]
            expect(capacity).to_contain_text(f"Building storage {space['Stored']} / {space['Storage']}")
            expect(capacity).to_contain_text(f"Furniture space {space['Footprint']} / {space['RoomSpace']}")
        expect(crystals).to_have_count(3 if args.baseline else 2)
        if args.output:
            inventory.screenshot(path=args.output / ("inventory-before.png" if args.baseline else "inventory-after.png"), scale="css")
        if args.baseline:
            assert not errors, errors
            return
        expect(crystals.filter(has_text="×6")).to_have_count(1)
        crystals.filter(has_text="×6").tap()
        members = desktop.locator("#member-list li")
        expect(members).to_have_count(6)
        expect(members.filter(has_text="Birch").first).to_contain_text("Garden digging")
        expect(members.filter(has_text="A gift from a friend")).to_contain_text("Received as gift")
        members.filter(has_text="Birch").first.get_by_role("button").press("Enter")
        expect(desktop.locator("#item-inspection")).to_contain_text("Birch")
        expect(desktop.locator("#stack-info")).to_contain_text("Material batches in this group 2")
        desktop.locator("#house-items").select_option("00000000000000000000000000000003")
        desktop.locator("#item-menu-open").tap()
        desktop.get_by_role("button", name="Pin in place").tap()
        assert next(t for t in host.api("world",Value="house",Other=home)["Items"] if t["ID"].endswith("03"))["Pinned"]
        desktop.locator("#item-menu-open").tap()
        desktop.get_by_role("button", name="Unpin", exact=True).tap()
        assert not next(t for t in host.api("world",Value="house",Other=home)["Items"] if t["ID"].endswith("03")).get("Pinned",False)
        desktop.locator(f'.room-item[data-id="{shelf}"]').tap()
        expect(desktop.locator("#inventory-container")).to_have_value(shelf)
        expect(desktop.locator("#inventory-breakdown")).to_contain_text("Items 4 · Inventory groups 1 · Container slots 4 / 8")
        expect(cards).to_have_count(1)
        expect(cards.first).to_contain_text("×4")
        cards.first.tap()
        expect(members).to_have_count(4)
        if args.output:
            inventory.screenshot(path=args.output / "shelf-after.png", scale="css")
        desktop.locator(f'.room-item[data-id="{chest}"]').tap()
        expect(desktop.locator("#inventory-container")).to_have_value(chest)
        expect(cards).to_have_count(1)
        expect(cards.first).to_contain_text("Ball")
        desktop.locator("#interior-show-stored").check()
        stored = desktop.locator(".room-storage-item").filter(has_text="Stone")
        expect(stored).to_have_count(1)
        expect(desktop.locator('.room-item[data-id="00000000000000000000000000000003"]')).to_be_visible()
        expect(desktop.locator('.room-item[data-id="00000000000000000000000000000004"]')).to_have_count(0)
        stored.tap()
        expect(desktop.locator("#inventory-container")).to_have_value("room")
        expect(desktop.locator("#interior-storage-summary")).to_contain_text("Automatically stored")
        assert desktop.evaluate("document.documentElement.scrollWidth <= innerWidth")

        phone = browser.new_page(viewport={"width": 390, "height": 810}, has_touch=True, color_scheme="dark")
        phone.on("pageerror", lambda e: errors.append(str(e)))
        host.api("interface-language", Value="de")
        phone.goto(url + "/habitat.html" + key)
        expect(phone.locator("#embedded-buildings")).to_have_text("Gebäude")
        phone.locator("#embedded-buildings").tap()
        expect(phone.locator("#buildings-title")).to_have_text("Gebäude")
        expect(phone.locator("#community-buildings .building-card")).to_have_count(3)
        homes=phone.locator("#building-group-homes")
        homes.locator("summary").tap()
        expect(homes).not_to_have_attribute("open", "")
        phone.reload()
        expect(homes.locator("summary")).to_contain_text("Private Häuser")
        expect(homes).not_to_have_attribute("open", "")
        homes.locator("summary").tap()
        expect(homes).to_have_attribute("open", "")
        assert any(warehouse in href for href in phone.locator("#community-buildings a").evaluate_all("els=>els.map(e=>e.href)"))
        if args.output:
            phone.locator("#buildings").screenshot(path=args.output / "buildings-after.png", scale="css")
        other = Device(Path(work), "Remote habitat", "portable", [str(args.binary.resolve())])
        done.callback(other.close)
        other.api("join", Invitation=host.api("invite"))
        assert host.api("migrate", ID=traveller, Target=other.id)["Ready"]
        phone.reload()
        expect(phone.locator("#community-buildings .building-card").filter(has_text="Birch").first).to_contain_text("Birch")
        phone.locator(f'#community-buildings a[href*="{vacant}"]').tap()
        expect(phone.locator("#inventory-title")).to_have_text("Haushaltsinventar")
        expect(phone.locator("#house-occupants li")).to_have_count(0)
        assert not errors, errors

        unauthenticated = browser.new_page()
        unauthorized = []
        unauthenticated.on("response", lambda r: unauthorized.append(r.status) if r.url.endswith("/local") else None)
        unauthenticated.goto(url + "/?buildings=1")
        expect(unauthenticated.locator("#community-error")).not_to_be_empty()
        expect(unauthenticated.locator("#community-buildings a")).to_have_count(0)
        assert 403 in unauthorized, unauthorized
        print("Mixed-owner stack inspection, bounded shelf/chest counts, optional room storage, German touch navigation, owner-away house access and dashboard authorization passed.")


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--binary", required=True, type=Path)
    parser.add_argument("--chromium")
    parser.add_argument("--output", type=Path)
    parser.add_argument("--baseline", action="store_true")
    run(parser.parse_args())
