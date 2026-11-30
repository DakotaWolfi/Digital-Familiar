#!/usr/bin/env python3
"""Optional in-process extension for the installed FMI Printstation StationCore."""
from collections import deque
import json
import os
from pathlib import Path
import re
import tempfile
import textwrap
from time import monotonic

from escpos import feed_and_cut
from station_core import StationCore

HEADINGS = {
    "postcard": "HABITAT POSTCARD",
    "certificate": "VIRTUAL PROJECT CERTIFICATE",
    "note": "PERSONAL NOTE",
    "portrait": "FAMILIAR PORTRAIT",
    "mosaic": "HABITAT MOSAIC",
    "test": "FAMILIAR PRINTER TEST",
}


def print_job(args):
    if not isinstance(args, dict) or set(args) - {"id", "kind", "name", "text", "rows"}:
        raise ValueError("unsupported novelty fields")
    job_id, kind = args.get("id"), args.get("kind")
    if not isinstance(job_id, str) or not re.fullmatch(r"[a-f0-9]{32}", job_id):
        raise ValueError("invalid novelty ID")
    if not isinstance(kind, str) or kind not in HEADINGS:
        raise ValueError("unknown novelty template")
    for key, limit in (("name", 50), ("text", 128)):
        value = args.get(key)
        if not isinstance(value, str) or not re.fullmatch(r"[ -~]{0,%d}" % limit, value):
            raise ValueError("invalid printable text")
    rows = args.get("rows", [])
    if not isinstance(rows, list) or len(rows) > 16 or any(
        not isinstance(row, str) or not re.fullmatch(r"[.#]{1,16}", row) for row in rows
    ):
        raise ValueError("invalid monochrome artwork")
    if rows and kind not in ("mosaic", "portrait"):
        raise ValueError("artwork requires a matching template")
    return job_id, dict(args)


def receipt(job, feed_mm):
    title = HEADINGS[job["kind"]]
    body = [
        "DIGITAL FAMILIAR SOUVENIR",
        "NOT A SAFETY TEST REPORT",
        "KEIN PRUEFBERICHT",
        "",
        title,
        *textwrap.wrap(job["name"], 40),
        "",
        *textwrap.wrap(job["text"], 40),
    ]
    if job.get("rows"):
        body.extend(["", *(row.replace(".", " ") for row in job["rows"])])
    return b"\x1b@" + ("\n".join(body) + "\n\n").encode("ascii") + feed_and_cut(max(45, feed_mm))


class FamiliarStationCore(StationCore):
    def __init__(self, *args, **kwargs):
        super().__init__(*args, **kwargs)
        self.familiar_enabled = os.environ.get("FMI_ENABLE_FAMILIAR_NOVELTY") == "1"
        self.familiar_pending = None
        self.familiar_reports = deque(maxlen=8)
        self.familiar_seen_file = Path(self.db).with_suffix(".familiar-novelty.json")
        self.familiar_seen = self.read_seen()

    def read_seen(self):
        try:
            with self.familiar_seen_file.open("rb") as stream:
                data = json.loads(stream.read(8192))
            if not isinstance(data, list) or len(data) > 128 or any(
                not isinstance(x, str) or not re.fullmatch(r"[a-f0-9]{32}", x) for x in data
            ):
                raise ValueError("invalid duplicate ledger")
            return data
        except FileNotFoundError:
            return []
        except (ValueError, OSError):
            self.familiar_enabled = False
            return []

    def reserve(self, job_id):
        # Commit before dispatch. An uncertain result after a crash is dropped.
        updated = (self.familiar_seen + [job_id])[-128:]
        path = self.familiar_seen_file
        fd, name = tempfile.mkstemp(prefix=".familiar-print-", dir=path.parent)
        try:
            with os.fdopen(fd, "w", encoding="ascii") as file:
                json.dump(updated, file)
                file.flush()
                os.fsync(file.fileno())
            os.replace(name, path)
            directory = os.open(path.parent, os.O_RDONLY | os.O_DIRECTORY)
            try:
                os.fsync(directory)
            finally:
                os.close(directory)
        finally:
            if os.path.exists(name):
                os.unlink(name)
        self.familiar_seen = updated

    def familiar_service(self):
        if not self.familiar_enabled or self.config["professional"]:
            return "disabled"
        if self.draft is not None or "printer" in self.jobs or self.familiar_pending or self.familiar_reports:
            return "busy"
        return "ready"

    def command(self, request, source="local"):
        op = request.get("op") if isinstance(request, dict) else ""
        if op not in ("familiar.novelty.status", "familiar.novelty.submit"):
            return super().command(request, source)
        with self.lock:
            state = self.familiar_service()
            if op == "familiar.novelty.status":
                return {"ok": True, "result": state}
            if state != "ready":
                return {"ok": False, "result": state}
            try:
                job_id, job = print_job(request.get("args"))
                if job_id in self.familiar_seen:
                    return {"ok": False, "result": "duplicate"}
                self.reserve(job_id)
            except (ValueError, OSError):
                return {"ok": False, "result": "rejected"}
            self.familiar_pending = (monotonic() + 3, job)
            return {"ok": True, "result": "queued"}

    def queue_print(self, ident, confirmed, *, test=False):
        # Safety reports displace a waiting souvenir. An already-spooling
        # physical receipt cannot be preempted, so preserve the next report.
        if confirmed is not True:
            return super().queue_print(ident, confirmed, test=test)
        self.familiar_pending = None
        active = self.jobs.get("printer")
        if active and active[0] in ("novelty", "familiar") and not test:
            self.get_report(ident)
            if ident in self.familiar_reports or len(self.familiar_reports) >= self.familiar_reports.maxlen:
                raise ValueError("Druckauftrag wartet bereits oder Warteschlange voll.")
            self.familiar_reports.append(ident)
            self.print_note = "Sicherheitsbericht folgt nach dem laufenden Beleg."
            return None
        return super().queue_print(ident, confirmed, test=test)

    def tick(self):
        super().tick()
        with self.lock:
            if "printer" in self.jobs:
                return
            if self.familiar_reports:
                ident = self.familiar_reports.popleft()
                super().queue_print(ident, True)
                return
            if not self.familiar_pending:
                return
            due, job = self.familiar_pending
            if monotonic() > due + 20 or self.draft is not None or self.config["professional"] or not self.familiar_enabled:
                self.familiar_pending = None
                return
            if monotonic() >= due:
                self.familiar_pending = None
                self.job("printer", "novelty", self.sender, *self.endpoint(), receipt(job, self.config["feed_mm"]))


if __name__ == "__main__":
    import station_service
    station_service.StationCore = FamiliarStationCore
    station_service.main()
