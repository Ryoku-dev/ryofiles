#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only
"""Kill or stop a running file job at random moments, then put it back, which is
killed too every third time and asked again.

usage: jobs-killed.py BACKEND FOLDER TOOL ARGUMENTS [ROUNDS]
FOLDER is emptied first. Every file must come back as it was, however far the job got.
"""
import json, os, random, shutil, signal, subprocess, sys, time

backend, work = map(os.path.abspath, sys.argv[1:3])
tool, args = sys.argv[3:5]
rounds = int(sys.argv[5]) if len(sys.argv) > 5 else 12
home, folder = work + "/home", work + "/home/Downloads"
env = {"PATH": os.environ["PATH"], "HOME": home, "XDG_STATE_HOME": home + "/.st"}

if os.path.isdir(work) and not os.path.isdir(home) and os.listdir(work):
    sys.exit(f"{work} holds something else")
shutil.rmtree(work, ignore_errors=True)
os.makedirs(folder)
for i in range(1500):
    path = f"{folder}/thing {i:04}.{('jpg', 'pdf', 'mp4', 'zip', 'txt', 'deb', 'part')[i % 7]}"
    with open(path, "w") as f:
        f.write(str(i))
    os.utime(path, (1.7e9 + i * 4e4,) * 2)


def snap():
    out = {}
    for at, folders, files in os.walk(folder):
        for name in folders:
            out[os.path.relpath(os.path.join(at, name), folder) + "/"] = 0
        for name in files:
            path = os.path.join(at, name)
            with open(path) as f:
                out[os.path.relpath(path, folder)] = (os.lstat(path).st_mtime_ns, f.read())
    return out


def ask(*a):
    return subprocess.run([backend, "ask", *a], env=env, capture_output=True, text=True)


random.seed(4)
before, halfway, undone, took = snap(), 0, 0, None
for n in range(rounds):
    planned = ask("call", "--folder", folder, tool, args)
    if planned.returncode:
        sys.exit(planned.stderr)
    job = planned.stdout.split()[1].rstrip(":")
    start = time.time()
    run = subprocess.Popen([backend, "ask", "apply", job], env=env, stdout=subprocess.PIPE, text=True)
    if took is None:  # the first one runs through and tells how long it takes
        run.communicate()
        took = time.time() - start
    else:
        time.sleep(random.uniform(0.01, took))
        if n % 3:  # the others run through, so that there is all of it to put back
            run.send_signal(signal.SIGKILL if n % 2 else signal.SIGTERM)
        run.communicate()
    state = json.loads(ask("show", job).stdout)["state"]
    halfway += state == "running"
    if state != "planned":
        if n % 3 == 0:
            run = subprocess.Popen([backend, "ask", "undo", job], env=env, stdout=subprocess.DEVNULL)
            time.sleep(random.uniform(0.005, took * 0.7))
            run.kill()
            run.wait()
            undone += json.loads(ask("show", job).stdout)["state"] != "back"
        back = ask("undo", job)
        while "still busy with this" in back.stdout:  # the gio of a killed job still runs
            time.sleep(0.02)
            back = ask("undo", job)
    after = snap()
    if after != before:
        print("missing", sorted(before.keys() - after.keys())[:4], "extra", sorted(after.keys() - before.keys())[:4])
        sys.exit(1)
print(f"{tool}: {rounds} rounds, {halfway} killed halfway, {undone} while put back, every file came back")
