#!/usr/bin/env python3
"""Check disposable full-size previews in a phone-sized owner dashboard."""
import argparse
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
from pathlib import Path
import tempfile
from threading import Thread

from playwright.sync_api import expect, sync_playwright

from demo import Device


class PreviewModel(BaseHTTPRequestHandler):
    def send_json(self, response):
        payload = json.dumps(response).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(payload)))
        self.end_headers()
        self.wfile.write(payload)

    def do_GET(self):
        if self.path == "/v1/models":
            self.send_json({"data": [{"id": "studio/art"}]})
        else:
            self.send_error(404)

    def do_POST(self):
        request = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        tokens = request["max_tokens"]
        if self.path != "/v1/chat/completions" or tokens != 1234:
            self.send_error(400)
            return
        if self.server.paintings == 0:
            content, finish = '{"title":"Sunlight","ops":[', "length"
        else:
            content = '{"title":"Sunlight","subject":"Sky","description":"I like this blue sky.","palette":["4466aa"],"ops":[{"kind":"fill","colour":0}]}'
            finish = "stop"
        self.server.paintings += 1
        self.server.requests.append(request)
        self.send_json({"choices": [{"message": {"content": content}, "finish_reason": finish}],
                        "usage": {"completion_tokens": tokens if finish == "length" else 64}})


def run(args):
    with tempfile.TemporaryDirectory() as tmp, sync_playwright() as browser, ThreadingHTTPServer(("127.0.0.1", 0), PreviewModel) as server:
        server.paintings = 0
        server.requests = []
        Thread(target=server.serve_forever, daemon=True).start()
        host = Device(Path(tmp), "Connections", "desktop", [str(args.binary.resolve())])
        try:
            artist = host.api("create", Name="Jenna")["ID"]
            host.api("world", Value="pause-world")
            config = host.api("config")
            config["Model"] = {"Engine": "lm-studio", "URL": f"http://127.0.0.1:{server.server_port}/v1",
                               "Workers": 1, "Background": True, "ReplyTokens": 512}
            host.api("configure", Settings=config)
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
            page.locator("#art-size").select_option("64")
            tokens = page.locator("#art-inference-tokens")
            expect(tokens).to_have_value("4096")
            expect(page.locator("#art-inference-timeout")).to_have_value("180")
            tokens.fill("1234")
            system_prompt = page.locator("#art-inference-system")
            default_prompt = system_prompt.input_value()
            page.locator("#art-inference-discover").click()
            page.locator("#art-inference-models").select_option("studio/art")
            expect(page.locator("#art-inference-model")).to_have_value("studio/art")
            system_prompt.fill("A clear focal subject.\nTry deep blue shadows.")
            page.locator("#art-inference-save").click()
            expect(page.locator("#notice")).to_contain_text("Artwork inference settings saved.")
            page.locator("#art-model").click()
            expect(report).to_contain_text("Procedural fallback")
            page.locator("#art-inference-debug > summary").click()
            debug = page.locator("#art-inference-report")
            expect(debug).to_contain_text("Requested output tokens1234")
            expect(debug).to_contain_text("Generated tokens1234")
            expect(debug).to_contain_text("Finish reasonlength")
            expect(debug).to_contain_text("output token limit")
            expect(page.locator("#art-inference-raw")).to_have_text('{"title":"Sunlight","ops":[')
            assert server.requests[0]["model"] == "studio/art"
            effective = page.locator("#art-inference-prompt pre")
            assert effective.all_text_contents() == [message["content"] for message in server.requests[0]["messages"]]
            page.locator("#art-inference-model").fill("manual/studio-art")
            page.locator("#art-inference-reset").click()
            expect(system_prompt).to_have_value(default_prompt)
            page.locator("#art-inference-operations").fill("6")
            page.locator("#art-size").select_option("128")
            page.locator("#art-coverage").select_option("16")
            page.locator("#art-colour").fill("#ffff00")
            with page.expect_request(lambda request: request.url.endswith("/local") and
                                     request.post_data_json.get("Action") == "local-art-preview") as regeneration:
                page.locator("#art-regenerate").click()
            parameters = regeneration.value.post_data_json
            assert (parameters["X"], parameters["Y"], parameters["Name"]) == (64, 8, "668ba0")
            expect(report).to_contain_text("LLM artwork")
            expect(report).to_contain_text("64 × 64")
            assert server.requests[1]["model"] == "manual/studio-art"
            assert server.requests[1]["messages"][0]["content"] == default_prompt
            user_prompt = server.requests[1]["messages"][1]["content"]
            assert "1–6 operations" in user_prompt and "Favourite colour: 668ba0" in user_prompt
            saved = host.api("local-art-inference-settings")
            assert saved["Model"] == "studio/art" and saved["SystemPrompt"].startswith("A clear focal subject.")
            expect(debug).to_contain_text("Generated tokens64")
            expect(debug).to_contain_text("Finish reasonstop")
            page.locator("#art-discard").click()
            expect(page.locator("#art-inference-debug")).to_be_hidden()
            expect(page.locator("#art-inference-raw")).to_be_empty()
            expect(page.locator("#art-inference-prompt")).to_be_empty()
            assert before==host.api("world",Value="pigment-reserves",ID=artist)
            page.locator("#pigment-reserve-panel > summary").click()
            expect(page.locator("#pigment-balances")).to_contain_text("Portable reserve")
            assert not errors,errors
            host.stop()
            host.start()
            assert host.api("local-art-inference-settings") == saved
            print("Verified 1024×1024 mobile previews, model discovery, prompt editing and reset, regeneration, exact effective prompts, truncated JSON diagnostics, successful model artwork, and unchanged pigment reserves.")
        finally:
            server.shutdown()
            host.close()


if __name__ == "__main__":
    parser=argparse.ArgumentParser()
    parser.add_argument("--binary",type=Path,required=True)
    parser.add_argument("--chromium")
    parser.add_argument("--screenshots",type=Path)
    run(parser.parse_args())
