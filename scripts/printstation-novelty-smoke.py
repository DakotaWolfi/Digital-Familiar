#!/usr/bin/env python3
"""Run the optional extension against the installed StationCore with a mock sender."""
import argparse
import os
from pathlib import Path
import sys
import tempfile
from threading import Event
import time
from types import SimpleNamespace


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--station-root", required=True, type=Path)
    args = parser.parse_args()
    sys.path.insert(0, str(args.station_root.resolve()))
    sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "packaging" / "printstation"))
    import familiar_station as extension
    from benning_receiver import ReceiverStatus
    from slogan_store import SloganStore
    from station import simulate

    sent = []
    block = Event()
    block.set()
    started = Event()

    def sender(host, port, data):
        sent.append(data)
        started.set()
        if not block.wait(3):
            raise RuntimeError("fixture sender timeout")

    def state(core):
        return core.command({"op": "familiar.novelty.status"})["result"]

    def submit(core, job):
        return core.command({"op": "familiar.novelty.submit", "args": job})

    def force_due(core):
        core.familiar_pending = (time.monotonic() - 1, core.familiar_pending[1])
        core.tick()

    def finish(core):
        end = time.monotonic() + 4
        while "printer" in core.jobs and time.monotonic() < end:
            core.tick()
            time.sleep(.01)
        assert "printer" not in core.jobs

    with tempfile.TemporaryDirectory() as directory:
        path = Path(directory)

        def station():
            receiver = SimpleNamespace(mode="usb", status=ReceiverStatus("waiting", source="usb"), close=lambda: None)
            core = extension.FamiliarStationCore(
                path / "reports.sqlite3", receiver=receiver, cache=SloganStore(path / "slogans.sqlite3"),
                config_path=path / "settings.json", sender=sender,
            )
            core.get_report = lambda ident: simulate(f"SIM-{ident}", "Verified test fixture", language="en")
            return core

        os.environ.pop("FMI_ENABLE_FAMILIAR_NOVELTY", None)
        off = station()
        try:
            assert state(off) == "disabled"
        finally:
            off.close()

        os.environ["FMI_ENABLE_FAMILIAR_NOVELTY"] = "1"
        core = station()
        active = {"id": "b" * 32, "kind": "mosaic", "name": "Aster", "text": "Habitat fixture", "rows": ["#..", ".#."]}
        try:
            assert state(core) == "ready"
            assert not submit(core, dict(active, text="A\x1b@"))["ok"]
            assert not submit(core, dict(active, raw="not supported"))["ok"]

            waiting = dict(active, id="a" * 32)
            assert submit(core, waiting)["ok"]
            core.queue_print(123, True)
            finish(core)
            assert len(sent) == 1 and b"NOT A SAFETY TEST REPORT" not in sent[0]
            assert not submit(core, waiting)["ok"]

            started.clear()
            block.clear()
            assert submit(core, active)["ok"]
            force_due(core)
            assert started.wait(2) and state(core) == "busy"
            core.queue_print(124, True)
            assert list(core.familiar_reports) == [124]
            block.set()
            finish(core)
            assert len(sent) == 3 and b"NOT A SAFETY TEST REPORT" in sent[1] and b"NOT A SAFETY TEST REPORT" not in sent[2]
            core.draft = {"stage": "review"}
            assert state(core) == "busy" and not submit(core, dict(active, id="c" * 32))["ok"]
            core.draft = None
        finally:
            block.set()
            core.close()

        recovered = station()
        try:
            assert not submit(recovered, active)["ok"] and len(sent) == 3
        finally:
            recovered.close()
    print("Real StationCore with mock sender verified disabled default, safe text/art, report priority, busy rejection and restart deduplication.")


if __name__ == "__main__":
    main()
