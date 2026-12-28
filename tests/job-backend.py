#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only
"""The backend of job.sh: the real one, with the four job messages answered here.

The window is what is tested, so a job is a file views/<id>.json as jobView would
answer it, and doing it is renaming those files. `ryofiles-backend apply ID` does
what a yes in the bubble would do, and `back ID` what its Put back would.
"""
import json, os, subprocess, sys, threading, time

here = os.path.dirname(os.path.abspath(__file__))
views = os.path.join(here, "views")


def view(name):
    with open(os.path.join(views, name + ".json"), encoding="utf-8") as f:
        return json.load(f)


def apply(plan, back=False):
    made = []
    for mark in plan["marks"]:
        old = mark["path"]
        name = mark.get("name") or os.path.basename(old)
        if mark["do"] == "rename":
            new = os.path.join(os.path.dirname(old), name)
        elif mark["do"] == "move":
            made.append(os.path.join(plan["folder"], mark["into"]))
            new = os.path.join(made[-1], name)
        elif mark["do"] == "trash":
            new = os.path.join(here, "trash", name)
        else:  # a smaller copy
            new = os.path.join(plan["folder"], name)
            if back and os.path.exists(new):
                os.remove(new)
            elif not back:
                with open(new, "w", encoding="utf-8") as f:
                    f.write("smaller")
            continue
        if back:
            old, new = new, old
        os.makedirs(os.path.dirname(new), exist_ok=True)
        os.rename(old, new)
    if back:
        for folder in set(made):
            try:
                if any(m.get("isNew") and os.path.join(plan["folder"], m["into"]) == folder for m in plan["marks"]):
                    os.rmdir(folder)
            except OSError:
                pass


if sys.argv[1:2] in (["apply"], ["back"]):
    apply(view(sys.argv[2]), sys.argv[1] == "back")
    sys.exit()

real = subprocess.Popen([os.path.join(here, "real")], stdin=subprocess.PIPE, stdout=subprocess.PIPE)
lock = threading.Lock()


def say(line):
    with lock:
        sys.stdout.buffer.write(line)
        sys.stdout.buffer.flush()


def answers():
    for line in real.stdout:
        say(line)


threading.Thread(target=answers, daemon=True).start()


def reply(request, result):
    say((json.dumps({"id": request["id"], "ok": True, "result": result}) + "\n").encode())


def again(request):
    """Redo as the real one does it: a new plan that is told of like any other."""
    old, new = view(request["name"]), request["name"] + "2"

    def tell(state):
        with open(os.path.join(views, new + ".tmp"), "w", encoding="utf-8") as f:
            json.dump(dict(old, id=new, state=state), f)
        os.replace(os.path.join(views, new + ".tmp"), os.path.join(views, new + ".json"))
        say((json.dumps({"id": 0, "event": "job", "job": new, "state": state}) + "\n").encode())

    tell("planned")
    time.sleep(1.5 if request["name"] == "PART" else 0.4)
    tell("running")
    apply(old)
    if request["name"] == "PART":  # stopped after one of two
        reply(request, {"ok": False, "code": "failed", "said": "Stopped. 1 smaller copy made", "id": new})
    else:
        reply(request, {"ok": True, "code": "", "said": "Done again", "id": new})
    tell("done")


killed = False  # asked for a second time it is
lost = ""  # the job after which the next listing dies with the backend, once
for line in sys.stdin.buffer:
    request = json.loads(line)
    cmd = request.get("cmd", "")
    if not cmd.startswith("job"):
        if lost and cmd == "listDir":
            open(os.path.join(here, lost), "w").close()
            real.kill()
            os._exit(1)
        real.stdin.write(line)
        real.stdin.flush()
        continue
    with open(os.path.join(here, "asked"), "ab") as log:
        log.write(line)
    if cmd == "jobAsk" and [os.path.basename(path) for path in request.get("paths", [])] == ["report.pdf"]:
        reply(request, {"status": "missing", "said": "Ask is not here"})
    elif cmd == "jobAsk":
        reply(request, {"status": "open", "said": ""})
        say(b'{"id":0,"event":"job","job":"ASKED","state":"planned"}\n')
    elif cmd == "jobCrash":  # the yes came while there was no backend
        done = view(request["name"])
        apply(done)
        with open(os.path.join(views, request["name"] + ".json"), "w", encoding="utf-8") as f:
            json.dump(dict(done, state="done"), f)
        os._exit(1)
    elif cmd == "jobView":
        said = view(request["name"])
        if request["name"] == "KILLED" and killed:
            said["state"] = "halted"
        killed = killed or request["name"] == "KILLED"
        lost = request["name"] if request["name"] in ("LOST", "AWAY") and not os.path.exists(os.path.join(here, request["name"])) else ""
        reply(request, said)
    elif cmd == "jobUndo":
        if request["name"] == "SLOW":
            time.sleep(1.5)
        apply(view(request["name"]), back=True)
        reply(request, {"ok": True, "code": "", "said": "Put back", "undone": len(view(request["name"])["marks"])})
    elif cmd == "jobAgain":
        threading.Thread(target=again, args=(request,), daemon=True).start()
real.stdin.close()
real.wait()
