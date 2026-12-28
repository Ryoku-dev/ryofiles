#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Ryofiles contributors
# SPDX-License-Identifier: GPL-3.0-only

"""
How fast Ryofiles is beside the best others: one command, one table.

usage: speed.py FOLDER ROW[,ROW...] [--back NAME=BACKEND]... [--tools DIR]
                [--runs 10] [--cold] [--other FOLDER] [--json FILE] [--only NAME,...]

Everything is made in FOLDER by this script and taken away again. Each run of a
row goes through all tools in turns, so a busy moment hits all of them; the
table says medians and the load. A backend is one process that lives through
the row, as the window keeps it, and its time is from the request to the reply;
the others are timed from start to exit with their output read. --cold drops
the caches before every run and needs root, so it is for a VM of its own.
--other is a folder on another disk, for the rows that cross one.
"""

import argparse
import json
import os
import random
import shutil
import statistics
import subprocess
import sys
import time

WORDS = """amber basin cedar delta ember fjord grove harbor island jasper kettle lantern meadow
north orchard pepper quarry river saddle timber umbra valley willow yonder zephyr invoice report
holiday photo draft letter budget summer winter music score""".split()
NEEDLE = "zanzibar"


class Backend:
    def __init__(self, path, home):
        env = {"PATH": "/usr/bin", "HOME": home, "LANG": "C.UTF-8", "XDG_RUNTIME_DIR": home,
               "RYOFILES_SLOW_MOUNT": os.environ.get("RYOFILES_SLOW_MOUNT", "")}
        self.p = subprocess.Popen([path], stdin=subprocess.PIPE, stdout=subprocess.PIPE, env=env)
        self.id = 0

    def ask(self, cmd, **fields):
        """The answer, and the seconds until the first line that carried a result."""
        self.id += 1
        line = json.dumps({"id": self.id, "cmd": cmd, **fields}).encode() + b"\n"
        start, first = time.perf_counter(), None
        self.p.stdin.write(line)
        self.p.stdin.flush()
        mark = b'{"id":%d,' % self.id
        while True:
            got = self.p.stdout.readline()
            now = time.perf_counter() - start
            if not got:
                sys.exit("the backend died")
            if first is None and b'"event":"found"' in got:
                first = now
            if got.startswith(mark):
                row = json.loads(got)
                if not row["ok"]:
                    sys.exit(f"{cmd} failed: {row.get('error')}")
                return row.get("result"), now, first or now

    def peak(self):
        with open(f"/proc/{self.p.pid}/status") as f:
            return next(int(x.split()[1]) // 1024 for x in f if x.startswith("VmHWM"))

    def end(self):
        self.p.stdin.close()
        self.p.wait()


class Failed(Exception):
    """Another tool gave up. Its column goes, the table stays."""


def run(argv, env=None):
    """Seconds until exit, seconds until the first byte, and the lines it wrote."""
    start, first = time.perf_counter(), None
    p = subprocess.Popen(argv, stdout=subprocess.PIPE, stderr=subprocess.PIPE, env=env)
    out = b""
    while chunk := os.read(p.stdout.fileno(), 1 << 20):
        first = first or time.perf_counter() - start
        out += chunk
    err = p.stderr.read()
    p.wait()
    took = time.perf_counter() - start
    if p.returncode:
        raise Failed(f"{argv[0]} failed ({p.returncode}): {err.decode()[-400:]}")
    return took, first or took, out.count(b"\n")


# --- the made-up files ----------------------------------------------------

def make_tree(root, folders, files, seed=1):
    """Folders up to eight deep with empty files, and seven names to be found."""
    rng, dirs = random.Random(seed), [root]
    os.makedirs(root)
    for n in range(folders):
        up = dirs[int(len(dirs) * rng.random() ** 0.7)]
        if up.count("/") - root.count("/") > 7:
            up = root
        path = f"{up}/{rng.choice(WORDS)} {n}"
        os.mkdir(path)
        dirs.append(path)
    for n in range(files):
        name = f"{rng.choice(WORDS)}-{rng.choice(WORDS)}-{n}{rng.choice(['.txt', '.jpg', '.pdf', '.go', '', '.mp3'])}"
        os.mknod(f"{dirs[int(len(dirs) * rng.random())]}/{name}")
    for n in range(7):
        os.mknod(f"{dirs[(n * 7919 + 13) % len(dirs)]}/My Zanzibar {n}.txt")


def make_texts(root, count, seed=2):
    """Notes and code of about 8 KB, a needle in twenty of them, some packed files."""
    rng = random.Random(seed)
    base = " ".join(rng.choice(WORDS) for _ in range(300000)).encode()
    for n in range(count):
        if n % 40 == 0:
            folder = f"{root}/{n // 1000}/{n // 40}"
            os.makedirs(folder)
        at, size = rng.randrange(len(base) - 70000), min(60000, int(rng.lognormvariate(8.6, 0.8)))
        text = base[at:at + size].replace(b" ", b"\n", size // 400)
        if n % (count // 20) == 7:
            text += b"\nthe road to ZanZibar\n"
        with open(f"{folder}/note-{n}.txt", "wb") as f:
            f.write(text)
    os.makedirs(f"{root}/packed")
    for n in range(100):
        with open(f"{root}/packed/{n}.bin", "wb") as f:
            f.write(b"\0\1" + os.urandom(1 << 20))


def make_many(root, folders, files, seed=3):
    rng = random.Random(seed)
    noise = os.urandom(1 << 20)
    for n in range(files):
        folder = f"{root}/{(n % folders) // 50}/{n % folders}"
        os.makedirs(folder, exist_ok=True)
        size, at = min(60000, int(rng.lognormvariate(7.6, 1.1))), rng.randrange(900000)
        with open(f"{folder}/{rng.choice(WORDS)}-{n}", "wb") as f:
            f.write(noise[at:at + size])


def make_mixed(root, total, seed=4):
    rng, n = random.Random(seed), 0
    noise = os.urandom(32 << 20)
    while total > 0:
        size = min(total, 200 << 20, int(rng.lognormvariate(11.5, 2.2)))
        folder = f"{root}/{rng.choice(WORDS)}/{n % 60}"
        os.makedirs(folder, exist_ok=True)
        with open(f"{folder}/{n}.dat", "wb") as f:
            left = size
            while left > 0:
                left -= f.write(noise[:left])
        total, n = total - size, n + 1


def make_big(root, size):
    os.makedirs(root)
    noise = os.urandom(64 << 20)
    with open(f"{root}/film.mkv", "wb") as f:
        for _ in range(size // len(noise)):
            f.write(noise)


def make_flat(root, count, seed=5):
    rng = random.Random(seed)
    os.makedirs(root)
    for n in range(count):
        os.mknod(f"{root}/{rng.choice(WORDS)} {rng.choice(WORDS)} {n}{rng.choice(['.txt', '.jpg', '.pdf', ''])}")


# --- the rows -------------------------------------------------------------

class Yazi:
    """yazi copies with its own code, so it is driven in a terminal of its own: yank, go, paste."""

    def __init__(self, yazi, ya, home):
        import pty
        import fcntl
        import struct
        import termios
        self.ya, self.env = ya, {"PATH": "/usr/bin", "HOME": home, "TERM": "xterm-256color", "LANG": "C.UTF-8",
                                 "XDG_RUNTIME_DIR": home, "YAZI_LOG": ""}
        self.pid, self.fd = pty.fork()
        if self.pid == 0:
            os.execve(yazi, [yazi, "--client-id", "77", home], self.env)
        fcntl.ioctl(self.fd, termios.TIOCSWINSZ, struct.pack("HHHH", 40, 120, 0, 0))
        os.set_blocking(self.fd, False)
        self.wait(1.5)

    def wait(self, seconds):
        """Read what it draws, or it stands still with a full terminal."""
        import select
        end = time.perf_counter() + seconds
        while (left := end - time.perf_counter()) > 0:
            if select.select([self.fd], [], [], left)[0]:
                try:
                    got = os.read(self.fd, 1 << 16)
                except OSError:
                    return
                if b"\x1b[c" in got or b"\x1b[0c" in got:
                    os.write(self.fd, b"\x1b[?62;22c")

    def tell(self, *what):
        subprocess.run([self.ya, "emit-to", "77", *what], env=self.env, check=True)

    def copy(self, source, target, arrived):
        self.tell("escape")
        self.tell("reveal", source)
        self.wait(0.5)
        self.tell("yank")
        self.tell("cd", target)
        self.wait(0.5)
        start = time.perf_counter()
        self.tell("paste")
        while not arrived():
            self.wait(0.002)
            if time.perf_counter() - start > 120:
                sys.exit("yazi: nothing arrived")
        return time.perf_counter() - start

    def end(self):
        import signal
        os.kill(self.pid, signal.SIGTERM)
        os.waitpid(self.pid, 0)
        os.close(self.fd)


class Bench:
    def __init__(self, a):
        self.a, self.root = a, os.path.abspath(a.folder)
        self.home = getattr(a, "home", "") or f"{self.root}/speed-home"
        os.makedirs(self.home, exist_ok=True)
        self.scale = a.scale
        self.counted = False
        self.table = []

    def tool(self, name):
        path = f"{self.a.tools}/{name}" if self.a.tools else ""
        return path if os.path.exists(path) else shutil.which(name)

    def data(self, name, make, *args):
        # the numbers belong to the name, or a small trial's files pass for the real ones
        path = f"{self.root}/{name}-{'-'.join(map(str, args))}"
        if not os.path.exists(path + "/done"):
            shutil.rmtree(path, ignore_errors=True)
            make(path + "/all", *args)
            os.mknod(path + "/done")
            os.sync()
        return path + "/all"

    def chill(self):
        os.sync()
        with open("/proc/sys/vm/drop_caches", "w") as f:
            f.write("3")

    def row(self, name, ours, others, clean=None, after=None, before=None):
        """ours(backend) and each of others give (seconds, seconds to the first, count)."""
        counted, self.counted = self.counted, False
        backs = {n: Backend(p, self.home) for n, p in self.a.backs}
        jobs = {n: (lambda b=b: ours(b)) for n, b in backs.items()}
        jobs.update({n: (lambda v=v: v() if callable(v) else run(v)) for n, v in others.items() if v})
        if self.a.only:
            jobs = {n: j for n, j in jobs.items() if n in self.a.only}
        got, loads = {n: [] for n in jobs}, []
        for turn in range(self.a.runs + (0 if self.a.cold else 1)):
            order = list(jobs)
            order = order[turn % len(order):] + order[:turn % len(order)]
            for n in order:
                self.turn = n
                if before:
                    before()
                if self.a.cold:
                    self.chill()
                loads.append(os.getloadavg()[0])
                try:
                    took = jobs[n]()
                except Failed as why:
                    print(f"\n{name}: {n} left out: {why}")
                    del jobs[n], got[n]
                    if clean:
                        clean(False)
                    continue
                late = 0
                if after:
                    late = after()
                if clean:
                    clean()
                # the first warm turn only fills the caches
                if self.a.cold or turn:
                    got[n].append((took[0], took[1], took[2], took[0] + late))
        if counted and len({r[-1][2] for r in got.values()}) > 1:
            print(f"\n{name}: NOT THE SAME: {({n: r[-1][2] for n, r in got.items()})}")
        for n, b in backs.items():
            peak = b.peak()
            b.end()
            if n in got:
                got[n].append(peak)
        self.told(name + (" cold" if self.a.cold else ""), got, backs, loads)

    def told(self, name, got, backs, loads):
        print(f"\n{name}   load {statistics.median(loads):.0f} ({min(loads):.0f} to {max(loads):.0f})")
        print(f"  {'':14}{'median':>10}{'best':>10}{'worst':>10}{'first':>10}{'on disk':>10}  count  memory")
        lines = []
        for n, runs in got.items():
            peak = f"{runs.pop()} MB" if n in backs else ""
            all_ = [r[0] * 1000 for r in runs]
            lines.append((statistics.median(all_), min(all_), max(all_), statistics.median(r[1] for r in runs) * 1000,
                          statistics.median(r[3] for r in runs) * 1000, runs[-1][2], peak, n, runs))
        for med, best, worst, first, disk, count, peak, n, runs in sorted(lines, key=lambda x: x[0]):
            print(f"  {n:14}{med:9.1f} {best:9.1f} {worst:9.1f} {first:9.1f} {disk:9.1f} {count:6}  {peak}", flush=True)
            self.table.append({"row": name, "tool": n, "median": med, "best": best, "worst": worst, "first": first,
                               "disk": disk, "count": count, "peak": peak, "load": statistics.median(loads),
                               "all": [round(r[0] * 1000, 2) for r in runs]})

    # finding
    def tree(self):
        return self.data("speed-tree", make_tree, int(15000 * self.scale), int(165000 * self.scale))

    def find(self, query=NEEDLE):
        tree, fd = self.tree(), self.tool("fd")
        self.counted = True

        def ours(b):
            got, took, first = b.ask("search", path=tree, query=query, showHidden=True)
            return took, first, len(got["entries"])
        self.row(f"find '{query}' in {int(180000 * self.scale)} names", ours, {
            "fd": [fd, "-uu", "-i", "-F", query, tree] if query == NEEDLE else [fd, "-uu", "-i", "-F", "--max-results", "500", query, tree],
            "fd -j1": [fd, "-uu", "-i", "-F", "-j1", query, tree] if query == NEEDLE else None,
            "GNU find": ["find", tree, "-iname", f"*{query}*"] if query == NEEDLE else None,
        })

    def findmany(self):
        self.find("lantern")

    def content(self):
        texts, rg = self.data("speed-texts", make_texts, int(30000 * self.scale)), self.tool("rg")
        self.counted = True

        def ours(b):
            got, took, first = b.ask("search", path=texts, content=NEEDLE, showHidden=True)
            return took, first, len(got["entries"])
        self.row(f"find '{NEEDLE}' in {int(30000 * self.scale)} texts", ours, {
            "rg": [rg, "-uu", "-i", "-F", "-l", NEEDLE, texts],
            "rg -j1": [rg, "-uu", "-i", "-F", "-l", "-j1", NEEDLE, texts],
            "GNU grep": ["grep", "-r", "-i", "-F", "-l", "-I", NEEDLE, texts],
        })

    # copying
    def copying(self, name, source, target, move=False):
        os.makedirs(target, exist_ok=True)
        base = os.path.basename(source)
        there, count = f"{target}/{base}", sum(len(f) for _, _, f in os.walk(source))
        fd = os.open(target, os.O_RDONLY)
        import ctypes
        libc = ctypes.CDLL(None)
        work = f"{os.path.dirname(source)}/speed-from/{base}" if move else source

        def before():
            os.makedirs(os.path.dirname(work), exist_ok=True)
            if not os.path.exists(work):
                subprocess.run(["cp", "-a", source, work], check=True)
            os.sync()

        def settle():
            start = time.perf_counter()
            libc.syncfs(fd)
            return time.perf_counter() - start

        def clean(whole=True):
            if not whole:
                shutil.rmtree(there, ignore_errors=True)
                return
            found = sum(len(f) for _, _, f in os.walk(there))
            if found != count:
                have = {os.path.relpath(f"{at}/{f}", there) for at, _, fs in os.walk(there) for f in fs}
                want = {os.path.relpath(f"{at}/{f}", source) for at, _, fs in os.walk(source) for f in fs}
                lost = sorted(want - have)[:3]
                print(f"\n{name}: {self.turn}: {found} files of {count} listed; missing {lost}, "
                      f"by name there: {[os.path.exists(f'{there}/{x}') for x in lost]}, not asked for {sorted(have - want)[:3]}", flush=True)
                self.short = getattr(self, "short", 0) + 1
            if move and os.path.exists(work):
                sys.exit(f"{name}: the original is still there")
            shutil.rmtree(there)
            os.sync()

        def ours(b):
            _, took, first = b.ask("move" if move else "copy", path=work, target=target)
            return took, first, count

        def other(*argv, env=None):
            return lambda: run(list(argv), env)[:2] + (count,)
        uu, gnu = self.tool("coreutils"), "/usr/bin/" + ("mv" if move else "cp")
        if move:
            others = {"GNU mv": other(gnu, work, target), "uutils mv": other(uu, "mv", work, target)}
        else:
            others = {
                "GNU cp": other(gnu, "-a", source, target),
                "uutils cp": other(uu, "cp", "-a", source, target),
                "xcp": other(self.tool("xcp"), "-r", "--no-progress", source, target),
                "cpz": other(self.tool("cpz"), source, there),
                "rsync": other(self.tool("rsync"), "-a", source, target),
            }
            if self.a.yazi and (yazi := self.tool("yazi")):
                y = Yazi(yazi, self.tool("ya"), self.home)
                entries = sum(len(d) + len(f) for _, d, f in os.walk(source)) + 1
                size = sum(os.stat(f"{at}/{f}").st_size for at, _, fs in os.walk(source) for f in fs)

                def yazi():
                    free = os.statvfs(target)

                    def arrived():
                        now = os.statvfs(target)
                        if free.f_ffree - now.f_ffree < entries:
                            return False
                        return count > 5000 or size == sum(os.stat(f"{at}/{f}").st_size for at, _, fs in os.walk(there) for f in fs)
                    return y.copy(source, target, arrived), 0, count
                others["yazi"] = yazi
        self.row(name, ours, others, clean=clean, after=settle, before=before if move else os.sync)
        os.close(fd)
        shutil.rmtree(f"{os.path.dirname(source)}/speed-from", ignore_errors=True)

    def many(self):
        return self.data("speed-many", make_many, int(2000 * self.scale), int(20000 * self.scale))

    def mixed(self):
        return self.data("speed-mixed", make_mixed, int((600 << 20) * self.scale))

    def big(self):
        return self.data("speed-big", make_big, int((1 << 30) * self.scale))

    def copymany(self):
        self.copying("copy 20,000 small files", self.many(), f"{self.root}/speed-to")

    def copymixed(self):
        self.copying("copy a mixed 600 MB", self.mixed(), f"{self.root}/speed-to")

    def copybig(self):
        self.copying("copy one file of 1 GB", self.big(), f"{self.root}/speed-to")

    def acrossmany(self):
        self.copying("copy 20,000 small files to another disk", self.many(), f"{self.a.other}/speed-to")

    def acrossbig(self):
        self.copying("copy one file of 1 GB to another disk", self.big(), f"{self.a.other}/speed-to")

    def movemany(self):
        self.copying("move 20,000 small files to another disk", self.many(), f"{self.a.other}/speed-to", True)

    def movebig(self):
        self.copying("move one file of 1 GB to another disk", self.big(), f"{self.a.other}/speed-to", True)

    # deleting
    def delete(self):
        source, trash = self.many(), f"{self.home}/.local/share/Trash"
        os.makedirs(f"{trash}/files", exist_ok=True)
        os.makedirs(f"{trash}/info", exist_ok=True)
        os.chmod(trash, 0o700)
        there = f"{trash}/files/old"

        def before():
            subprocess.run(["cp", "-a", source, there], check=True)
            os.sync()

        def ours(b):
            _, took, first = b.ask("deleteTrashItem", path=there)
            return took, first, 0

        def clean(whole=True):
            if whole and os.path.exists(there):
                sys.exit("delete: something stayed")
        self.row("delete 20,000 files of the Trash for good", ours, {
            "GNU rm": ["/usr/bin/rm", "-rf", there],
            "uutils rm": [self.tool("coreutils"), "rm", "-rf", there],
            "rmz": [self.tool("rmz"), there],
        }, clean=clean, before=before)

    # listing
    def listing(self, count):
        flat, env = self.data("speed-flat", make_flat, count), {"LC_ALL": "C.UTF-8", "PATH": "/usr/bin"}

        def ours(b):
            got, took, first = b.ask("listDir", path=flat)
            return took, first, len(got["entries"])
        self.row(f"list {count} names", ours, {
            "fd -d1": [self.tool("fd"), "-uu", "-d1", ".", flat],
            "GNU ls -U": lambda: run(["/usr/bin/ls", "-U", "-p", flat], env),
            "GNU ls": lambda: run(["/usr/bin/ls", "-p", flat], env),
            "uutils ls": lambda: run([self.tool("coreutils"), "ls", "-p", flat], env),
        })

    def list1k(self):
        self.listing(1000)

    def list20k(self):
        self.listing(20000)

    def list200k(self):
        self.listing(200000)

    # sizes
    def size(self):
        tree = self.tree()

        def ours(b):
            got, took, first = b.ask("folderSize", paths=[tree])
            return took, first, got["sizes"][0]["files"]

        def space(b):
            got, took, first = b.ask("space", path=tree)
            return took, first, got["files"]
        others = {
            "GNU du": ["/usr/bin/du", "-s", tree],
            "uutils du": [self.tool("coreutils"), "du", "-s", tree],
            "dust": [self.tool("dust"), "-n1", "-P", tree],
            "dua": [self.tool("dua"), "a", tree],
        }
        self.row(f"size of {int(180000 * self.scale)} names (header)", ours, others)
        self.row(f"size of {int(180000 * self.scale)} names (what fills it)", space, others)


def main():
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    p.add_argument("folder")
    p.add_argument("rows")
    p.add_argument("--back", action="append", default=[])
    p.add_argument("--tools", default="")
    p.add_argument("--runs", type=int, default=10)
    p.add_argument("--scale", type=float, default=1)
    p.add_argument("--cold", action="store_true")
    p.add_argument("--other", default="")
    p.add_argument("--json", default="")
    p.add_argument("--only", default="")
    p.add_argument("--home", default="", help="a home for the backend, when FOLDER cannot be written to")
    p.add_argument("--yazi", action="store_true", help="copy with yazi too; ext4 only, it tells the end by the free inodes")
    a = p.parse_args()
    a.backs = [tuple(x.split("=", 1)) for x in a.back]
    a.only = [x for x in a.only.split(",") if x]
    bench = Bench(a)
    for row in a.rows.split(","):
        getattr(bench, row)()
    if a.json:
        with open(a.json, "a") as f:
            for line in bench.table:
                f.write(json.dumps(line) + "\n")


if __name__ == "__main__":
    main()
