#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

"""
Press folders while the tiles of another one are still loading.

Drives one Ryofiles backend over its stdio protocol against a mount that is
slow on purpose (tests/slowdisk.c), and asks what the window asks for a folder
full of folder tiles: one look at each folder on screen, up to three covers for
every look, and the picture headers of the images. Then it presses folders
while that flood is still running and prints how long each press waited for its
listing, which is the wait the owner of a spinning USB disk feels.

usage: slowdrive.py BACKEND MOUNT [REPORT]
env:   SLOW_ROOT     folder inside the mount to open first (photos)
       SLOW_FLOODS   folder tiles to decorate before pressing (20)
       SLOW_CARDS    covers asked for each look (3)
       SLOW_PRESSES  folders to press (5)
       SLOW_STEP     seconds between presses (1.0)
       SLOW_BOUND    a press must be answered within this (1.0 s)
"""

import json
import os
import subprocess
import sys
import threading
import time

FLOODS = int(os.environ.get("SLOW_FLOODS", "20"))
CARDS = int(os.environ.get("SLOW_CARDS", "3"))
PRESSES = int(os.environ.get("SLOW_PRESSES", "5"))
DROPS = os.environ.get("SLOW_DROPS", "1") != "0"
STEP = float(os.environ.get("SLOW_STEP", "1.0"))
BOUND = float(os.environ.get("SLOW_BOUND", "1.0"))
CARDS_WAIT = float(os.environ.get("SLOW_CARDS_WAIT", "90"))
ROOT = os.environ.get("SLOW_ROOT", "photos")
SHAPES = int(os.environ.get("SLOW_SHAPES", "256"))
TILES = int(os.environ.get("SLOW_TILES", "14"))


class Backend:
    """One backend process, line delimited JSON, replies matched by id."""

    def __init__(self, path, env):
        self.p = subprocess.Popen([path], stdin=subprocess.PIPE,
                                  stdout=subprocess.PIPE, env=env, bufsize=0)
        self.next_id = 1
        self.lock = threading.Lock()
        self.wait = {}
        self.sent = {}
        self.dead = threading.Event()
        threading.Thread(target=self._read, daemon=True).start()

    def _read(self):
        for line in self.p.stdout:
            row = json.loads(line)
            with self.lock:
                told = self.wait.pop(row.get("id"), None)
                at = self.sent.pop(row.get("id"), None)
            if told:
                try:
                    told(row, at)
                except Exception as why:  # never lose the read loop
                    print("callback failed:", why)
        self.dead.set()

    def send(self, cmd, cb=None, **fields):
        with self.lock:
            rid = self.next_id
            self.next_id += 1
            self.wait[rid] = cb
            self.sent[rid] = time.monotonic()
        line = {"id": rid, "cmd": cmd}
        line.update(fields)
        self.p.stdin.write((json.dumps(line) + "\n").encode())
        self.p.stdin.flush()
        return rid

    def call(self, cmd, **fields):
        got = []
        self.send(cmd, lambda row, at: got.append(row), **fields)
        while not got:
            if self.dead.is_set():
                raise SystemExit("backend stopped before answering " + cmd)
            time.sleep(0.002)
        return got[0]


def flood(app, folders, pictures, marks, counts, asked, limit=None):
    """Ask for what the tiles on screen show: looks, their covers, headers."""
    for folder in folders[:limit or FLOODS]:
        app.send("peekFolder", path=folder, tile=True,
                 cb=lambda row, at, f=folder: covers(app, row, marks, counts, asked, f))
    for start in range(0, len(pictures), SHAPES):
        app.send("shapes", paths=pictures[start:start + SHAPES], tile=True,
                 cb=lambda row, at: counts["shapes"].append(time.monotonic()))


def note_text(counts, at):
    counts["texts"].append(at)


def note_thumb(counts, path, row, at, folder=None, here=None):
    if row.get("code") == "cancelled":
        counts["tdrops"].append(at)
        return
    counts["thumbs"].append((path, row.get("ok", False), at))
    if here is not None:
        here["covers"].append(at)
    if not row.get("ok") and len(counts["why"]) < 3:
        counts["why"].append("%s: %s %s" % (path, row.get("code"), row.get("error")))


def covers(app, row, marks, counts, asked, folder):
    if not row.get("ok"):
        if row.get("code") == "cancelled":
            counts["drops"].append(time.monotonic())
            return
        counts["peeks"].append((folder, False, time.monotonic()))
        return
    cards = [card["path"] for card in (row["result"].get("cards") or []) if isinstance(card, dict)][:CARDS]
    counts["peeks"].append((folder, True, time.monotonic()))
    here = marks.setdefault(folder, {"peek": time.monotonic(), "covers": [], "asked": len(cards)})
    here["peek"] = time.monotonic()
    here["asked"] = len(cards)
    for path in cards:
        asked.append(path)
        app.send("thumbnail", path=path, size=256, priority=1,
                 cb=lambda back, at, p=path, f=folder: note_thumb(counts, p, back, at, f, here))


def main():
    app_path, mount = sys.argv[1], sys.argv[2]
    report = sys.argv[3] if len(sys.argv) > 3 else "/tmp/slowdrive.txt"
    root = mount.rstrip("/") + "/" + ROOT
    app = Backend(app_path, dict(os.environ))
    app.call("startPath", path=os.path.expanduser("~"))

    counts = {"peeks": [], "thumbs": [], "shapes": [], "texts": [], "why": [], "drops": [], "tdrops": []}
    marks = {}
    asked = []
    began = time.monotonic()
    row = app.call("listDir", path=root)
    if not row.get("ok"):
        raise SystemExit("no folder at " + root + ": " + str(row.get("error")))
    entries = row["result"]["entries"]
    folders = [entry["path"] for entry in entries if entry["kind"] == "dir"]
    pictures = [entry["path"] for entry in entries
                if entry["kind"] == "image"]
    print("opened %s: %d folder tiles, %d pictures, listing in %.2f s"
          % (root, len(folders), len(pictures), time.monotonic() - began))
    start = time.monotonic()
    flood(app, folders, pictures, marks, counts, asked)

    # Press folders at fixed times while that flood is still running, the way
    # the owner presses on the drive that is still thinking.
    presses = []

    def press(step):
        aim = folders[step]
        at = time.monotonic()
        if DROPS:
            # what the window sends when the reader leaves a folder
            app.send("cancel", cancelKind="thumbnail")
            app.send("cancel", cancelKind="decor")
        answer = app.call("listDir", path=aim)
        took = time.monotonic() - at
        ok = answer.get("ok", False)
        rows = answer["result"]["entries"] if ok else []
        presses.append((aim, took, ok))
        print("press %d at %5.1f s: %s -> %s in %.2f s"
              % (step + 1, at - start, os.path.basename(aim),
                 "%d entries" % len(rows) if ok else "FAILED " + str(answer.get("error")), took))
        if not ok:
            return
        # what the tiles of the folder that is on screen ask for: previews of the
        # pictures, the first lines of the texts, the shapes of the pictures
        vis = [entry["path"] for entry in rows if entry["kind"] in ("image", "video")][:TILES]
        here = marks.setdefault("tiles:" + aim, {"peek": at, "covers": [], "asked": len(vis)})
        for path in vis:
            asked.append(path)
            app.send("thumbnail", path=path, size=256, priority=0,
                     cb=lambda back, later, p=path, h=here: note_thumb(counts, p, back, later, aim, h))
        for entry in [row for row in rows if row["kind"] == "text"][:8]:
            app.send("readText", path=entry["path"], lines=24, tile=True,
                     cb=lambda back, later: note_text(counts, later))
        shown[step] = (aim, at, ["tiles:" + aim])
        flood(app, [entry["path"] for entry in rows if entry["kind"] == "dir"],
              [entry["path"] for entry in rows if entry["kind"] == "image"],
              marks, counts, asked, limit=min(4, FLOODS))

    threads = []
    shown = {}
    for step in range(min(PRESSES, len(folders))):
        time.sleep(STEP)
        t = threading.Thread(target=press, args=(step,))
        t.start()
        threads.append(t)
    for t in threads:
        t.join()

    # How long the tiles of the folder that is on screen take to fill: this is what
    # the owner watched, the previews of each folder arriving one by one.
    cards = None
    if shown:
        aim, pressed, keys = shown[max(shown)]

        def filled():
            here = [key for key in keys if key in marks]
            got = sum(len(marks[key]["covers"]) for key in here)
            want = sum(marks[key]["asked"] for key in here)
            return len(here) == len(keys) and here and got >= want, got, want

        while time.monotonic() < pressed + CARDS_WAIT and not filled()[0]:
            time.sleep(0.05)
        _, got, want = filled()
        last = max([max(marks[key]["covers"], default=marks[key]["peek"]) for key in keys if key in marks] or [0])
        cards = (os.path.basename(aim), len(keys), got, want, max(0.0, last - pressed))
        print("cards of the folder pressed last (%s): %d looks, %d of %d covers in %.1f s"
              % cards[:5])

    print("looks dropped on leaving: %d, covers dropped: %d"
          % (len(counts["drops"]), len(counts["tdrops"])))
    peeks = sorted(at for _, _, at in counts["peeks"])
    thumbs = sorted(at for _, ok, at in counts["thumbs"] if ok)
    worst = max((took for _, took, ok in presses if ok), default=0.0)
    print("looks answered: %d/%d, last at %.1f s"
          % (len(peeks), min(FLOODS, len(folders)), peeks[-1] - start if peeks else 0))
    print("covers answered: %d of %d asked, last at %.1f s"
          % (len(thumbs), len(asked), thumbs[-1] - start if thumbs else 0))
    print("first lines answered: %d, shapes answered: %d, last first line at %.1f s"
          % (len(counts["texts"]), len(counts["shapes"]), max(counts["texts"], default=start) - start))
    for why in counts["why"]:
        print("  cover failed:", why)
    print("worst press %.2f s, bound %.2f s" % (worst, BOUND))
    with open(report, "w") as out:
        for path, took, ok in presses:
            out.write("press %s %.3f %s\n" % (path, took, "ok" if ok else "failed"))
        out.write("looks %d covers %d worst %.3f bound %.3f\n"
                  % (len(peeks), len(thumbs), worst, BOUND))
        if cards:
            out.write("cards %s looks %d covers %d of %d in %.3f\n" % cards)
        out.write("firsts %d shapes %d cancelled %d\n"
                  % (len(counts["texts"]), len(counts["shapes"]),
                     len(counts["drops"]) + len(counts["tdrops"])))
    try:
        app.p.stdin.close()
        app.p.wait(timeout=10)
    except Exception:
        app.p.kill()
    if worst > BOUND:
        print("SLOW: a press waited longer than %.2f s" % BOUND)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
