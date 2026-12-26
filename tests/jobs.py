#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only
"""The five jobs from the command line, on folders made here, with the real gio.

Independent of the Go tests: it only knows the contract. For each job: ask, read the plan,
do it, check the tree is exactly what the plan said, undo, check the tree is what it was.
usage: jobs.py BACKEND WORKDIR
"""
import hashlib, json, os, shutil, stat, subprocess, sys, time, zipfile

backend, work = map(os.path.abspath, sys.argv[1:3])
real_trash = os.path.expanduser("~/.local/share/Trash/files")
trash_before = sorted(os.listdir(real_trash)) if os.path.isdir(real_trash) else []
home = os.path.join(work, "home")
failed = []

def env():
    keep = {k: v for k, v in os.environ.items() if k in ("PATH", "LANG", "TZ")}
    return keep | {"HOME": home, "XDG_STATE_HOME": home + "/.local/state", "XDG_DATA_HOME": home + "/.local/share",
                   "XDG_CACHE_HOME": home + "/.cache", "XDG_CONFIG_HOME": home + "/.config",
                   "XDG_RUNTIME_DIR": work + "/run"}

def run(*args, ctx=None, ok=True, timeout=600):
    e = env()
    if ctx: e["RYOKU_ASK_CONTEXT"] = json.dumps(ctx)
    p = subprocess.run([backend, "ask", *args], env=e, capture_output=True, text=True, timeout=timeout)
    if ok and p.returncode: print("   ", args, "->", p.returncode, p.stdout[-600:], p.stderr[-600:])
    return p

def snap(root):
    """name -> (kind, mode, mtime, content), folders without their time (it moves with what is in them)"""
    out = {}
    for d, dirs, files in os.walk(root):
        for n in dirs + files:
            p = os.path.join(d, n); s = os.lstat(p); r = os.path.relpath(p, root)
            if stat.S_ISLNK(s.st_mode): out[r] = ("link", os.readlink(p))
            elif stat.S_ISDIR(s.st_mode): out[r] = ("dir", s.st_mode)
            else: out[r] = ("file", s.st_mode, s.st_mtime_ns, hashlib.sha256(open(p, "rb").read()).hexdigest())
    return out

def check(name, good, more=""):
    print(("ok    " if good else "WRONG ") + name + ("" if good else "  " + str(more)[:900]))
    if not good: failed.append(name)

def write(path, data=b"x", when=None):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path, "wb") as f: f.write(data if isinstance(data, bytes) else data.encode())
    if when: os.utime(path, (when, when))

def last(p):
    try: return json.loads(p.stdout.strip().splitlines()[-1])
    except Exception: return {}

def ids(): 
    d = home + "/.local/state/ryofiles/jobs"
    return {f[:-5] for f in os.listdir(d) if f.endswith(".json")} if os.path.isdir(d) else set()

def plan(tool, args, folder, chosen=()):
    old, before = ids(), snap(folder)
    more = [x for c in chosen for x in ("--chosen", c)]
    p = run("call", "--folder", folder, *more, tool, json.dumps(args))
    new = ids() - old
    check(f"{tool} {json.dumps(args)[:60]}: asking changes nothing", snap(folder) == before)
    if len(new) != 1:
        check(f"{tool}: gives one plan", False, p.stdout + p.stderr); return None
    said = run("show", new.pop())
    print("      " + p.stdout.strip().replace("\n", "\n      ")[:900])
    return json.loads(said.stdout)

def expected(before, folder, changes):
    tree = dict(before); rel = lambda p: os.path.relpath(p, folder)
    gone, come = [], {}
    for c in changes:
        if c["do"] in ("rename", "move"):
            for r in [r for r in tree if r == rel(c["path"]) or r.startswith(rel(c["path"]) + "/")]:
                come[rel(c["to"]) + r[len(rel(c["path"])):]] = tree[r]; gone.append(r)
        elif c["do"] == "trash":
            gone += [r for r in tree if r == rel(c["path"]) or r.startswith(rel(c["path"]) + "/")]
        elif c["do"] == "folder": come[rel(c["to"])] = "new folder"
        elif c["do"] == "make": come[rel(c["to"])] = ("made", c["most"])
    for r in gone: del tree[r]
    return tree | come

def whole(tool, args, folder, chosen=()):
    before = snap(folder)
    told = plan(tool, args, folder, chosen)
    if not told: return None
    p = run("apply", told["id"]); end = last(p)
    check(f"{tool}: done", p.returncode == 0 and end.get("ok") is True, p.stdout + p.stderr)
    after, want = snap(folder), expected(before, folder, told["changes"])
    same = after.keys() == want.keys()
    for r, w in want.items():
        if r not in after: continue
        if w == "new folder": same &= after[r][0] == "dir"
        elif w[0] == "made": same &= after[r][0] == "file" and os.path.getsize(os.path.join(folder, r)) <= w[1]
        else: same &= after[r] == w
    check(f"{tool}: the folder is exactly what the plan said", same,
          {"not planned": sorted(after.keys() - want.keys())[:8], "missing": sorted(want.keys() - after.keys())[:8]})
    p2 = run("apply", told["id"], ok=False)
    check(f"{tool}: a plan works once", p2.returncode != 0 and snap(folder) == after)
    p = run("undo", end.get("undo", told["id"])); end = last(p)
    check(f"{tool}: put back", p.returncode == 0 and end.get("ok") is True, p.stdout + p.stderr)
    back = snap(folder)
    check(f"{tool}: every file is as it was", back == before,
          {"extra": sorted(back.keys() - before.keys())[:8], "missing": sorted(before.keys() - back.keys())[:8],
           "other": [r for r in before if r in back and back[r] != before[r]][:8]})
    return told

def ffmpeg(*args): subprocess.run(["ffmpeg", "-v", "error", "-y", *args], check=True)

def main():
    shutil.rmtree(work, ignore_errors=True); os.makedirs(home); os.makedirs(work + "/run", mode=0o700)
    day = lambda *d: time.mktime((*d, 12, 0, 0, 0, 0, -1))

    print("\n1 rename"); f = home + "/Pictures/Trip"
    for i, d in enumerate([(2026, 7, 14), (2026, 7, 14), (2026, 7, 15), (2026, 8, 2)]):
        write(f"{f}/DSC{i:03}.jpg", f"photo {i}", day(*d))
    write(f + "/IMG_20250101_101500.jpg", "named", day(2026, 9, 9)); write(f + "/Straße ü.jpg", "uml", day(2026, 7, 14))
    write(f + "/notes.txt", "n", day(2026, 7, 20)); os.symlink("notes.txt", f + "/link.txt")
    whole("files_rename", {"pattern": "{date} {name}"}, f)
    whole("files_rename", {"pattern": "Trip {n}", "order": "date"}, f, [f"{f}/DSC{i:03}.jpg" for i in range(4)])
    whole("files_rename", {"names": [{"file": "DSC000.jpg", "name": "DSC001.jpg"}, {"file": "DSC001.jpg", "name": "DSC000.jpg"}]}, f)

    print("\n2 sort"); f = home + "/Downloads"
    for n in ["a.jpg", "b.png", "film.mp4", "film.srt", "song.mp3", "letter.pdf", "sheet.xlsx", "tool.AppImage", "pack.zip", "odd.xyz", "half.iso.part"]:
        write(f"{f}/{n}", n, day(2026, 6, 3))
    write(f + "/Pictures/a.jpg", "another a", day(2026, 1, 1)); write(f + "/project/src/x.jpg", "x"); write(f + "/project/.git/HEAD", "h")
    whole("files_sort", {"by": "kind"}, f); whole("files_sort", {"by": "month"}, f)
    whole("files_sort", {"groups": [{"folder": "Paper", "match": ["*.pdf", "*.xlsx"]}]}, f)

    print("\n3 trash"); f = home + "/Documents"; big = os.urandom(2 << 20)
    write(f + "/report.pdf", big, day(2025, 1, 1)); write(home + "/Downloads/report (1).pdf", big, day(2026, 1, 1)); write(f + "/report copy.pdf", big, day(2026, 2, 1))
    write(f + "/old/deep/file.txt", "deep"); write(f + "/keep.txt", "k")
    told = whole("files_trash", {"what": ["copies"]}, f)
    if told: check("copies: the first one stays", [os.path.basename(c["path"]) for c in told["changes"]] == ["report copy.pdf"], told["changes"])
    told = whole("files_trash", {"what": ["copies"], "folder": "~"}, f)
    whole("files_trash", {"files": ["old", "keep.txt"]}, f)

    print("\n4 smaller"); f = home + "/Videos"; os.makedirs(f, exist_ok=True)
    ffmpeg("-f", "lavfi", "-i", "testsrc2=s=1280x720:r=30:d=8", "-f", "lavfi", "-i", "sine=d=8", "-c:v", "libx264", "-crf", "12", "-c:a", "aac", f + "/clip.mp4")
    ffmpeg("-f", "lavfi", "-i", "testsrc2=s=4000x3000:d=1", "-frames:v", "1", "-vf", "noise=alls=60:allf=t", "-q:v", "1", f + "/photo.jpg")
    whole("files_smaller", {"to_mb": 1}, f, [f + "/clip.mp4", f + "/photo.jpg"])

    print("\n5 find"); f = home
    with zipfile.ZipFile(home + "/Documents/brief.docx", "w") as z:
        z.writestr("word/document.xml", "<w:document><w:body><w:p><w:r><w:t>Steuererklärung für 2024</w:t></w:r></w:p></w:body></w:document>")
    inside = {"words": ["steuererklarung"], "inside": True}; old = ids()
    p = run("call", "--folder", home, "files_find", json.dumps(inside)); new = ids() - old
    check("documents are asked about first", "brief.docx" not in p.stdout and len(new) == 1, p.stdout + p.stderr)
    check("and opened after the yes", last(run("apply", new.pop())).get("again") is True)
    for args, want in [(inside, "brief.docx"), ({"words": ["letter"], "kind": "document"}, "letter.pdf"), ({"kind": "film", "words": []}, "clip.mp4")]:
        before = snap(f); p = run("call", "--folder", f, "files_find", json.dumps(args))
        check(f"files_find {args}", want in p.stdout, p.stdout + p.stderr)
    for tool, args in [("files_look", {}), ("files_space", {"folder": "~"})]:
        p = run("call", "--folder", home + "/Downloads", tool, json.dumps(args)); check(tool, p.returncode == 0 and len(p.stdout) < 6000, p.stdout + p.stderr)
        print("      " + p.stdout.strip().replace("\n", "\n      ")[:1500])

    print("\n6 what must not happen"); f = home + "/Pictures/Trip"
    told = plan("files_rename", {"pattern": "X {n}"}, f)
    if told:
        write(f + "/DSC002.jpg", "changed since"); before = snap(f); p = run("apply", told["id"], ok=False)
        check("a changed file: nothing is done, and it says stale", p.returncode != 0 and last(p).get("code") == "stale" and snap(f) == before, p.stdout)
        run("drop", told["id"]); check("a dropped plan is gone", run("apply", told["id"], ok=False).returncode != 0)
    for tool, args in [("files_trash", {"files": ["/etc/hosts"]}), ("files_trash", {"files": ["../../../../etc/hosts"]}), ("files_trash", {"files": [home + "/Documents"]}),
                       ("files_trash", {"files": ["~"]}), ("files_sort", {"folder": home + "/Downloads/project", "by": "kind"}),
                       ("files_rename", {"names": [{"file": "DSC000.jpg", "name": "../out.jpg"}]}), ("files_sort", {"by": "kind", "folder": "/etc"}),
                       ("files_trash", {"files": [home + "/.config"]}), ("files_rename", {"patern": "x"})]:
        old = ids(); p = run("call", "--folder", f, tool, json.dumps(args), ok=False)
        check(f"refused: {tool} {json.dumps(args).replace(home, '~')}", ids() == old, p.stdout)
        print("      " + p.stdout.strip()[:200].replace(home, "~"))
    for bad in ["../../x", "", "nope", "p_" + "a" * 100]:
        check(f"no such plan: {bad[:12]!r}", run("apply", bad, ok=False).returncode != 0)

    print("\n7 over the protocol")
    calls = [{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": {"protocolVersion": "2025-06-18", "capabilities": {}, "clientInfo": {"name": "t", "version": "1"}}},
             {"jsonrpc": "2.0", "method": "notifications/initialized"}, {"jsonrpc": "2.0", "id": 2, "method": "tools/list"},
             {"jsonrpc": "2.0", "id": 3, "method": "tools/call", "params": {"name": "files_rename", "arguments": {"pattern": "Z {n}"}}}]
    e = env() | {"RYOKU_ASK_CONTEXT": json.dumps({"where": "Trip", "data": {"folder": f, "selected": ["DSC000.jpg", "DSC001.jpg"]}})}
    p = subprocess.run([backend, "ask", "mcp"], input="".join(json.dumps(c) + "\n" for c in calls), env=e, capture_output=True, text=True, timeout=60)
    got = {m.get("id"): m for m in map(json.loads, p.stdout.splitlines())}
    tools = got.get(2, {}).get("result", {}).get("tools", [])
    check("tools are listed, at most 8, all only read", 0 < len(tools) <= 8 and all(t["annotations"]["readOnlyHint"] is True and t["name"].startswith("files_") for t in tools), tools)
    say = got.get(3, {}).get("result", {}).get("structuredContent", {}).get("plan", {})
    check("a plan as the contract wants it", {"id", "title", "yes", "rows", "total", "note", "drawn"} <= say.keys() and say.get("total") == 2 and len(say["title"]) <= 80, got.get(3))
    print("      tokens of tools and instructions, about:", len(json.dumps(got.get(2)) + json.dumps(got.get(1))) // 4)

    now = sorted(os.listdir(real_trash)) if os.path.isdir(real_trash) else []
    check("the real Trash was not touched", now == trash_before)
    print(f"\n{len(failed)} wrong" + "".join("\n  " + x for x in failed)); sys.exit(bool(failed))

main()
