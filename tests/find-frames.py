#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

"""Draw the frames of a closing find bar from the notes tests/FindLag.qml leaves.

    tests/find-frames.py OLDLOG NEWLOG OUTDIR

OLDLOG and NEWLOG are the files tests/find-lag.sh wrote; either may be "-" when
there is nothing to compare yet. Every shape and way in them gets one picture: the
frames of the closing, the old ones above the new ones, five to a row. The window is
drawn from the numbers, since these runs have no real screen: the bar, the sheet it
grows into, the rows in it and the files behind.
"""
import os
import re
import sys
from PIL import Image, ImageDraw, ImageFont

SAMPLE = re.compile(
    r"(?P<t>\d+) bar (?P<w>\d+)x(?P<h>\d+) want (?P<want>\d+) sheet (?P<sheet>[\d.]+|-)"
    r"(?:/(?P<pose>[\d.]+))? rows (?P<hits>-?\d+)/(?P<shown>-?\d+)\S* at (?P<at>-?\d+)"
    r" open (?P<open>\d)(?P<ask>A?) entries (?P<entries>\d+) tiles (?P<tiles>\d+)"
)
WINDOW = (1000, 700)
SCALE = 0.4
INK = (232, 234, 240)
DIM = (150, 155, 170)
PAPER = (26, 28, 33)
SHEET = (44, 48, 58)
BAR = (58, 64, 78)
FILE = (70, 76, 92)
ROW = (120, 170, 255)


def run(path):
    """the runs of one log, keyed by files/shape/way, each a list of samples"""
    runs, pend = {}, None
    for line in open(path, errors="ignore"):
        hit = re.search(r"LAG (\S+)/(\S+) files=(\d+)", line)
        if hit:
            pend = "%s-%s-%s" % (hit.group(3), hit.group(1), hit.group(2))
            continue
        if "MOVEMENT" in line and pend:
            frames = []
            for part in line.split("|"):
                got = SAMPLE.search(part)
                if got:
                    frames.append(got.groupdict())
            if frames:
                runs[pend] = frames
            pend = None
    return runs


def font(size):
    for way in ("/usr/share/fonts/TTF/DejaVuSans.ttf", "/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf"):
        if os.path.exists(way):
            return ImageFont.truetype(way, size)
    return ImageFont.load_default()


SMALL = font(11)
LARGE = font(14)


def frame(s, label):
    """one note of the movement, drawn as the window it describes"""
    wid, hei = int(WINDOW[0] * SCALE), int(WINDOW[1] * SCALE)
    img = Image.new("RGB", (wid, hei), PAPER)
    pen = ImageDraw.Draw(img)
    files = max(0, int(s["entries"]))
    side, gap = 26, 8
    cols = max(1, (wid - 24) // (side + gap))
    for n in range(min(files, cols * 5)):
        x = 12 + (n % cols) * (side + gap)
        y = 12 + (n // cols) * (side + gap + 14)
        pen.rectangle([x, y, x + side, y + side], fill=FILE)
        pen.text((x, y + side + 2), "f%d" % (n + 1), fill=DIM, font=SMALL)
    bar_w = max(20, int(int(s["w"]) * SCALE))
    bar_h = max(6, int(int(s["h"]) * SCALE))
    bx = (wid - bar_w) // 2
    by = hei - bar_h - 6
    pen.rectangle([bx, by, bx + bar_w, by + bar_h], fill=BAR, outline=INK)
    # the sheet stands above the bar, and its rows fade with it
    shown = int(s["shown"])
    if s["sheet"] != "-" and (shown > 0 or float(s["at"]) > 1 or int(s["hits"]) > 0):
        tall = max(bar_h, int(float(s["sheet"]) * SCALE))
        sy = by - tall
        pen.rectangle([bx - 6, sy, bx + bar_w + 6, by - 2], fill=SHEET, outline=INK)
        fade = max(0.0, min(1.0, int(s["at"]) / 100.0))
        for n in range(min(shown, 8)):
            ry = sy + 10 + n * 13
            if ry > by - 8:
                break
            tone = tuple(int(SHEET[i] + (ROW[i] - SHEET[i]) * fade) for i in range(3))
            pen.rounded_rectangle([bx, ry, bx + bar_w, ry + 9], radius=3, fill=tone)
    pen.text((6, 2), label, fill=INK, font=SMALL)
    return img


def sheet(key, old, new, out):
    marks = 10
    def pick(frames):
        if not frames:
            return []
        n = len(frames)
        if n <= marks:
            return frames
        return [frames[i] for i in sorted({round(k * (n - 1) / (marks - 1)) for k in range(marks)})]
    rows = [pick(old), pick(new)]
    wide = max(len(rows[0]), len(rows[1]), 1)
    fw, fh = int(WINDOW[0] * SCALE), int(WINDOW[1] * SCALE)
    img = Image.new("RGB", (wide * (fw + 8) + 16, 2 * (fh + 26) + 40), (16, 17, 20))
    pen = ImageDraw.Draw(img)
    pen.text((10, 8), key + "  the closing, one note every 50 ms", fill=INK, font=LARGE)
    names = ["before", "after"]
    for r, frames in enumerate(rows):
        top = 30 + r * (fh + 30)
        pen.text((10, top - 16), names[r] if frames else names[r] + " (no run)", fill=DIM, font=SMALL)
        for c, s in enumerate(frames):
            left = 10 + c * (fw + 8)
            img.paste(frame(s, "%sms o%s%s" % (s["t"], s["open"], s["ask"])), (left, top))
            pen.text((left, top + fh + 2),
                     "rows %s/%s at %s" % (s["hits"], s["shown"], s["at"]), fill=DIM, font=SMALL)
    img.save(out)
    return out


def main():
    old = run(sys.argv[1]) if len(sys.argv) > 1 and sys.argv[1] != "-" else {}
    new = run(sys.argv[2]) if len(sys.argv) > 2 and sys.argv[2] != "-" else {}
    out = sys.argv[3] if len(sys.argv) > 3 else "/var/tmp/ov-pi/out/slowdrive/frames"
    os.makedirs(out, exist_ok=True)
    wrote = 0
    for key in sorted(set(old) | set(new)):
        print(sheet(key, old.get(key, []), new.get(key, []), os.path.join(out, key + ".png")))
        wrote += 1
    print("find-frames.py: %d pictures from %d before and %d after runs" % (wrote, len(old), len(new)))


if __name__ == "__main__":
    main()
