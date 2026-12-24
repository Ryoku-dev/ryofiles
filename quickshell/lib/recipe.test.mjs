// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

import assert from "node:assert/strict";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const recipe = require("./recipe.js");
const names = require("./names.js");
const conflict = require("./conflict.js");
const tools = { names, conflict };
const kept = require("./kept.js");

// ── reading what somebody wrote ──
const good = [{ do: "rename", pattern: "Trip {n}", find: "IMG", into: "", exact: false, letters: "lower", start: 3 },
    { do: "shrink", longest: 1280, quality: 60 }, { do: "copy", to: "/a/b", under: "year" }, { do: "move", to: "/a/c//d/", under: "month" },
    { do: "zip", name: "Pictures" }, { do: "extract" }, { do: "trash" }];
let read = recipe.read({ steps: good });
assert.equal(read.dropped, 0);
assert.deepEqual(read.steps.map(one => one.do), recipe.kinds);
assert.equal(read.steps[3].to, "/a/c/d", "a path is tidied");
assert.deepEqual(recipe.read({ steps: [{ do: "shrink" }] }).steps, [{ do: "shrink", longest: 1920, quality: 82 }], "what is missing is the usual");
assert.deepEqual(recipe.read({ steps: [{ do: "rename" }] }).steps[0], { do: "rename", pattern: "{name}", find: "", into: "", exact: false, letters: "", start: 1 });

// a new step is whole, and a copy starts in the folder asked for
for (const kind of recipe.kinds) assert.equal(recipe.fresh(kind, "/a/b").do, kind);
assert.deepEqual(recipe.fresh("copy", "/a/b/"), { do: "copy", to: "/a/b", under: "" });
assert.deepEqual(recipe.fresh("move", "nonsense"), { do: "move", to: ".", under: "" });
assert.equal(recipe.fresh("move", "./New folder").to, "./New folder");
assert.equal(recipe.fresh("run", "/a"), null);

// a step that is not understood is dropped, the others stay, and it is counted
const broken = [{ do: "format" }, null, 5, "trash", [], { do: "shrink", longest: 15 }, { do: "shrink", longest: 8193 }, { do: "shrink", longest: 1920.5 },
    { do: "shrink", longest: "1920" }, { do: "shrink", quality: 39 }, { do: "shrink", quality: 96 }, { do: "move" }, { do: "move", to: "relative/dir" },
    { do: "move", to: "/a/../b" }, { do: "copy", to: "/a", under: "week" }, { do: "zip", name: "a/b" }, { do: "zip", name: "x\u0000y" }, { do: "zip", name: ".." },
    { do: "rename", pattern: "a\nb" }, { do: "rename", pattern: "  " }, { do: "rename", letters: "shout" }, { do: "rename", start: -1 }, { do: "rename", exact: 1 },
    { do: "rename", find: "x".repeat(201) }, { do: "trash" }];
read = recipe.read({ steps: broken });
assert.deepEqual(read.steps, [{ do: "trash" }]);
assert.equal(read.dropped, broken.length - 1);
for (const odd of [null, undefined, 5, "x", [], {}, { steps: "trash" }, { steps: {} }]) assert.deepEqual(recipe.read(odd).steps, []);
assert.equal(recipe.read({ steps: "trash" }).dropped, 1);
assert.equal(recipe.read({ steps: {} }).dropped, 1);
// no step that runs a program, however it is asked for
for (const kind of ["run", "exec", "shell", "command", "open", "script"])
    assert.equal(recipe.step({ do: kind, command: "rm -rf /", run: "x" }), null, kind);
// nothing the window added for itself is kept
assert.deepEqual(recipe.clean([{ do: "trash", id: 7, open: true }]), [{ do: "trash" }]);
assert.ok(recipe.same([{ do: "trash", id: 1 }], [{ do: "trash" }]) && !recipe.same([{ do: "trash" }], []));
// there is an end to the steps
assert.equal(recipe.read({ steps: new Array(20).fill({ do: "trash" }) }).steps.length, recipe.most);
assert.equal(recipe.read({ steps: new Array(20).fill({ do: "trash" }) }).dropped, 8);
// it comes back from the kept file as it went
const list = kept.add([], "recipe", "Web", { steps: good }, 0).list;
assert.deepEqual(recipe.read(kept.parse(kept.text(list))[0].data).steps, recipe.read({ steps: good }).steps);

assert.equal(recipe.folder("/a/b/"), "/a/b");
assert.equal(recipe.folder("/"), "/");
assert.equal(recipe.folder("a"), "");
// beside the files is one name, never a way out of their folder
assert.deepEqual([".", "./Small", "/a//b/", "./", "./.", "./..", "./a/b", "../a", "./ a", "a", 5].map(recipe.target), [".", "./Small", "/a/b", "", "", "", "", "", "", "", ""]);
assert.equal(recipe.folder("/a\n"), "");
assert.ok(recipe.shrinkable("A.JPG") && recipe.shrinkable("a.b.webp") && !recipe.shrinkable("a.avif") && !recipe.shrinkable("jpg") && !recipe.shrinkable("a.svg"));
assert.ok(recipe.usesDates([{ do: "move", to: "/a", under: "month" }]) && recipe.usesDates([{ do: "rename", pattern: "{date}" }]) && !recipe.usesDates([{ do: "trash" }]));

// ── a disk to try it on ──
function disk(tree) {
    const dirs = { "/": {} }, back = {};
    const put = (path, kind, mod) => {
        const at = path.lastIndexOf("/"), parent = at <= 0 ? "/" : path.slice(0, at);
        if (!dirs[parent]) put(parent, "dir");
        dirs[parent][path.slice(at + 1)] = { kind, mod };
        if (kind === "dir") dirs[path] = dirs[path] || {};
    };
    for (const [path, kind] of Object.entries(tree)) put(path, kind || "text", 1);
    const base = path => path.slice(path.lastIndexOf("/") + 1), dir = path => path.lastIndexOf("/") <= 0 ? "/" : path.slice(0, path.lastIndexOf("/"));
    const join = (where, name) => (where === "/" ? "" : where) + "/" + name;
    const calls = [];
    const host = {
        names, conflict, simulated: false, calls, stop: false, failOn: null,
        listing: where => Object.keys(dirs[where] || {}),
        taken: where => dirs[where] ? Object.keys(dirs[where]) : null,
        stopped: () => host.stop,
        run(command, fields, done) {
            calls.push(command);
            if (host.failOn === command) return done(false, null, "operation_failed", "Operation failed");
            const answer = (ok, result, code, message) => done(ok, result, code, message);
            const take = (path, to) => {
                const entry = dirs[dir(path)][base(path)];
                delete dirs[dir(path)][base(path)];
                dirs[to.where][to.name] = entry;
                if (entry.kind === "dir") { dirs[join(to.where, to.name)] = dirs[path]; delete dirs[path]; }
            };
            if (command === "createFolder") {
                if (!dirs[fields.path]) return answer(false, null, "bad_target", "Choose a folder");
                if (dirs[fields.path][fields.name]) return answer(false, null, "exists", "Something with that name is already there");
                put(join(fields.path, fields.name), "dir");
                return answer(true, join(fields.path, fields.name));
            }
            if (command === "copy" || command === "move") {
                const name = base(fields.path), there = dirs[fields.target];
                if (!there) return answer(false, null, "bad_target", "Choose a folder");
                let kept = name;
                if (there[name]) {
                    if (fields.conflict !== "keep-both") return answer(false, null, "exists", "Something with that name is already there");
                    kept = conflict.suggestName(name, Object.keys(there));
                }
                if (command === "copy") there[kept] = { ...dirs[dir(fields.path)][name] };
                else take(fields.path, { where: fields.target, name: kept });
                return answer(true, join(fields.target, kept));
            }
            if (command === "shrink") {
                const name = base(fields.path), here = dirs[dir(fields.path)];
                let out = name.slice(0, name.lastIndexOf(".")) + " " + fields.longest + ".jpg";
                if (here[out]) out = conflict.suggestName(out, Object.keys(here));
                here[out] = { kind: "image", mod: 1 };
                return answer(true, join(dir(fields.path), out));
            }
            if (command === "compress") {
                const there = dirs[fields.target];
                let out = fields.name;
                for (let n = 2; there[out]; n++) out = recipe.archiveStem(fields.name) + " (" + n + ")" + fields.name.slice(recipe.archiveStem(fields.name).length);
                there[out] = { kind: "archive", mod: 1 };
                return answer(true, join(fields.target, out));
            }
            if (command === "extract") {
                const there = dirs[fields.target];
                let out = recipe.archiveStem(base(fields.path));
                const stem = out;
                for (let n = 2; there[out]; n++) out = stem + " (" + n + ")";
                put(join(fields.target, out), "dir");
                return answer(true, join(fields.target, out));
            }
            if (command === "trash") {
                delete dirs[dir(fields.path)][base(fields.path)];
                return answer(true, "/trash/" + base(fields.path));
            }
            if (command === "renameAll") {
                const result = fields.paths.map((path, i) => join(dir(path), fields.names[i]));
                const moved = fields.paths.map(path => dirs[dir(path)][base(path)]);
                fields.paths.forEach(path => delete dirs[dir(path)][base(path)]);
                for (let i = 0; i < result.length; i++) {
                    if (dirs[dir(result[i])][base(result[i])]) return answer(false, null, "exists", "Something with that name is already there");
                    dirs[dir(result[i])][base(result[i])] = moved[i];
                }
                return answer(true, result);
            }
            return answer(false, null, "unknown_command", "unknown command");
        }
    };
    host.tree = () => Object.keys(dirs).sort().map(where => Object.keys(dirs[where]).sort().map(name => join(where, name))).flat().filter((path, i, all) => all.indexOf(path) === i);
    return host;
}
const files = (...list) => list.map(([path, kind, mod]) => ({ path, name: path.slice(path.lastIndexOf("/") + 1), kind: kind || "text", mod }));
const stamp = (y, m, d) => Date.UTC(y, m - 1, d, 12) / 1000;
function run(steps, chosen, host) {
    const done = [];
    let result = null;
    recipe.execute(steps, chosen, host, (kind, item, at) => done.push({ kind, item, at }), over => { result = over; });
    return { result, parts: recipe.parts(done), done };
}
function plan(steps, chosen, host) { return recipe.plan(steps, chosen, where => host.taken(where), tools); }

// ── a step for each kind, and the preview agrees with what happens ──
const pictures = () => disk({ "/p/a.jpg": "image", "/p/b.png": "image", "/p/c.txt": "text", "/p/old.zip": "archive", "/q": "dir" });
const chosen = () => files(["/p/a.jpg", "image", 1], ["/p/b.png", "image", 1], ["/p/c.txt", "text", 1]);
for (const [what, steps] of [
    ["rename", [{ do: "rename", pattern: "Trip {n}" }]],
    ["rename then move", [{ do: "rename", pattern: "x {name}" }, { do: "move", to: "/q", under: "" }]],
    ["shrink", [{ do: "shrink", longest: 1280, quality: 70 }]],
    ["shrink then move", [{ do: "shrink", longest: 1920, quality: 82 }, { do: "move", to: "/p/Small", under: "" }]],
    ["copy", [{ do: "copy", to: "/q", under: "" }]],
    ["copy into its own folder", [{ do: "copy", to: "/p", under: "" }]],
    ["move", [{ do: "move", to: "/q", under: "" }]],
    ["move to a new folder", [{ do: "move", to: "/q/New", under: "" }]],
    ["zip", [{ do: "zip", name: "" }]],
    ["zip named", [{ do: "zip", name: "Pics" }]],
    ["zip then trash", [{ do: "zip", name: "" }, { do: "trash" }]],
    ["trash", [{ do: "trash" }]],
    ["rename, zip, trash", [{ do: "rename", pattern: "{name} 2" }, { do: "zip", name: "S" }, { do: "trash" }]],
    ["move under month", [{ do: "move", to: "/q", under: "month" }]],
    ["copy under year", [{ do: "copy", to: "/q", under: "year" }]]
]) {
    const host = disk({ "/p/a.jpg": "image", "/p/b.png": "image", "/p/c.txt": "text", "/q": "dir" });
    const some = files(["/p/a.jpg", "image", stamp(2026, 12, 3)], ["/p/b.png", "image", stamp(2025, 1, 9)], ["/p/c.txt", "text", stamp(2026, 12, 20)]);
    const before = host.tree();
    const shown = plan(steps, some, host);
    assert.deepEqual(host.tree(), before, what + ": the preview writes nothing");
    assert.equal(shown.blocked, false, what);
    const live = run(steps, some, host);
    assert.equal(live.result.ok, true, what + " " + JSON.stringify(live.result));
    // the real disk and the made-up one end with the same names
    const made = live.result.state;
    const actual = made.loc.map((there, i) => there.trashed ? "trash:" + some[i].name : null);
    const finals = made.items.map(item => item.path);
    const predicted = shown.rows.filter(row => row.fate === "packed" || !row.trashed).map(row => row.fate === "packed" ? row.folder + "/" + row.via : row.folder + "/" + row.after);
    assert.deepEqual(Array.from(new Set(predicted)).sort(), finals.slice().sort(), what + ": " + JSON.stringify(shown.rows));
    assert.deepEqual(shown.rows.filter(row => row.trashed).length, actual.filter(Boolean).length, what + " trash");
}

// a picture is made smaller beside itself, the first one stays, what is no picture goes through
{
    const host = pictures();
    const out = run([{ do: "shrink", longest: 1920, quality: 82 }], chosen(), host);
    assert.deepEqual(host.tree().filter(path => path.startsWith("/p/")), ["/p/a 1920.jpg", "/p/a.jpg", "/p/b 1920.jpg", "/p/b.png", "/p/c.txt", "/p/old.zip"]);
    assert.deepEqual(out.result.state.items.map(item => item.name), ["a 1920.jpg", "b 1920.jpg", "c.txt"]);
    // run again: the free name rule
    run([{ do: "shrink", longest: 1920, quality: 82 }], files(["/p/a.jpg", "image", 1]), host);
    assert.ok(host.tree().includes("/p/a 1920 (1).jpg"));
    const shown = plan([{ do: "shrink", longest: 1920, quality: 82 }], files(["/p/a.jpg", "image", 1]), host);
    assert.equal(shown.rows[0].after, "a 1920 (2).jpg");
    assert.ok(shown.rows[0].made);
}

// the notes of the preview
{
    const host = pictures();
    const text = plan([{ do: "shrink", longest: 1920, quality: 82 }], files(["/p/c.txt", "text", 1]), host);
    assert.deepEqual(text.notes.map(note => note.code), ["no-picture"]);
    assert.equal(text.ready, true, "nothing to do is not an error");
    assert.deepEqual(plan([{ do: "shrink", longest: 1920, quality: 82 }], chosen(), host).notes.map(note => [note.code, note.count]), [["passes", 1]]);
    assert.deepEqual(plan([{ do: "extract" }], chosen(), host).notes.map(note => note.code), ["no-archive"]);
    const archive = plan([{ do: "extract" }], files(["/p/old.zip", "archive", 1]), host);
    assert.deepEqual([archive.rows[0].after, archive.rows[0].folder], ["old", "/p"]);
    // a name that is taken becomes another one
    const same = disk({ "/p/a.jpg": "image", "/q/a.jpg": "image" });
    const taken = plan([{ do: "copy", to: "/q", under: "" }], files(["/p/a.jpg", "image", 1]), same);
    assert.deepEqual(taken.notes.map(note => [note.code, note.from, note.to]), [["taken", "a.jpg", "a (1).jpg"]]);
    assert.equal(taken.rows[0].after, "a (1).jpg");
    // a move that stays where it is does nothing
    assert.deepEqual(plan([{ do: "move", to: "/p", under: "" }], files(["/p/a.jpg", "image", 1]), same).notes.map(note => note.code), ["there"]);
    // an archive with a taken name
    const packed = disk({ "/p/a.jpg": "image", "/p/p.zip": "archive" });
    assert.equal(plan([{ do: "zip", name: "p" }], files(["/p/a.jpg", "image", 1]), packed).rows[0].after, "p (2).zip");
    // named after the folder, or the single file
    assert.equal(plan([{ do: "zip", name: "" }], files(["/p/a.jpg", "image", 1], ["/p/b.png", "image", 1]), disk({ "/p/a.jpg": "image", "/p/b.png": "image" })).rows[0].via, "p.zip");
    assert.equal(plan([{ do: "zip", name: "" }], files(["/p/a.jpg", "image", 1]), disk({ "/p/a.jpg": "image" })).rows[0].after, "a.zip");
    // names that do not fit hold the run back
    const clash = plan([{ do: "rename", pattern: "same" }], files(["/p/a.jpg", "image", 1], ["/p/b.png", "image", 1]), pictures());
    const word = plan([{ do: "rename", pattern: "k" }], files(["/p/a.jpg", "image", 1]), disk({ "/p/a.jpg": "image", "/p/k.jpg": "image" }));
    assert.equal(word.blocked, true);
    assert.equal(word.ready, false);
    assert.deepEqual(word.notes.map(note => note.code), ["rename-clash"]);
    assert.equal(clash.blocked, false, "many files are counted, so they differ");
    // a folder that cannot be made holds it back, and says which step
    const lost = plan([{ do: "move", to: "/nothing/here", under: "" }], chosen(), pictures());
    assert.equal(lost.blocked, true);
    assert.deepEqual(lost.notes.filter(note => note.code === "stuck").map(note => [note.step, note.message]), [[0, "Choose a folder"]]);
    // no files, no steps
    assert.equal(plan([{ do: "trash" }], [], host).ready, false);
    assert.equal(plan([], chosen(), host).ready, false);
    // dates not known yet
    const dated = plan([{ do: "move", to: "/q", under: "month" }], files(["/p/a.jpg", "image", undefined]), host);
    assert.equal(dated.waiting, true);
    assert.equal(dated.ready, false);
    // a folder nobody read yet is asked for
    const asked = recipe.plan([{ do: "move", to: "/far", under: "" }], files(["/p/a.jpg", "image", 1]), where => where === "/p" ? ["a.jpg"] : undefined, tools);
    assert.ok(asked.asked.includes("/far"));
    assert.equal(asked.blocked, false);
}

// the days a file lies under
assert.equal(recipe.stamp(stamp(2026, 12, 3), "month"), "2026-12");
assert.equal(recipe.stamp(stamp(2026, 1, 15), "month"), "2026-01");
assert.equal(recipe.stamp(stamp(2026, 12, 3), "year"), "2026");
{
    const host = disk({ "/p/a.jpg": "image", "/p/b.png": "image", "/q": "dir" });
    const out = run([{ do: "move", to: "/q", under: "month" }], files(["/p/a.jpg", "image", stamp(2026, 12, 3)], ["/p/b.png", "image", stamp(2026, 11, 3)]), host);
    assert.ok(out.result.ok);
    assert.deepEqual(host.tree().filter(path => path.startsWith("/q")).sort(), ["/q", "/q/2026-11", "/q/2026-11/b.png", "/q/2026-12", "/q/2026-12/a.jpg"]);
    // the folders that were made are told of, before the files that went in
    assert.deepEqual(out.parts.map(part => part.kind), ["create", "create", "move"]);
    assert.deepEqual(out.parts[0].items, [{ path: "/q/2026-12", command: "createFolder" }]);
    // a folder that is there is not made again
    const again = run([{ do: "move", to: "/q", under: "month" }], files(["/q/2026-11/b.png", "image", stamp(2026, 12, 3)]), host);
    assert.ok(again.result.ok);
    assert.deepEqual(again.parts.map(part => part.kind), ["move"]);
    // a file without a day goes in beside, and the preview says so
    const nameless = plan([{ do: "move", to: "/q", under: "year" }], files(["/p/a.jpg", "image", 0]), disk({ "/p/a.jpg": "image", "/q": "dir" }));
    assert.deepEqual(nameless.notes.map(note => [note.code, note.count]), [["undated", 1]]);
}

// nothing is overwritten: a taken name is kept beside
{
    const host = disk({ "/p/a.jpg": "image", "/q/a.jpg": "image" });
    const out = run([{ do: "move", to: "/q", under: "" }], files(["/p/a.jpg", "image", 1]), host);
    assert.ok(out.result.ok);
    assert.deepEqual(host.tree().filter(path => path.startsWith("/q/")), ["/q/a (1).jpg", "/q/a.jpg"]);
}

// ── one Undo takes all of it back: the parts are what each step did, in order ──
{
    const host = disk({ "/p/a.jpg": "image", "/p/b.png": "image", "/q": "dir" });
    const out = run([{ do: "rename", pattern: "r {name}" }, { do: "shrink", longest: 1920, quality: 82 }, { do: "move", to: "/q", under: "" }, { do: "zip", name: "z" }, { do: "trash" }],
        files(["/p/a.jpg", "image", 1], ["/p/b.png", "image", 1]), host);
    assert.ok(out.result.ok, JSON.stringify(out.result));
    assert.deepEqual(out.parts.map(part => part.kind), ["rename", "shrink", "move", "compress", "trash"]);
    assert.deepEqual(out.parts[0].items, [{ from: "/p/a.jpg", to: "/p/r a.jpg" }, { from: "/p/b.png", to: "/p/r b.png" }]);
    assert.deepEqual(out.parts[1].items.map(item => item.to), ["/p/r a 1920.jpg", "/p/r b 1920.jpg"]);
    assert.deepEqual(out.parts[2].items.map(item => item.to), ["/q/r a 1920.jpg", "/q/r b 1920.jpg"]);
    // the originals were renamed, so they are trashed under their new names
    assert.deepEqual(out.parts[4].items.map(item => item.from), ["/p/r a.jpg", "/p/r b.png"]);
    assert.deepEqual(host.tree().filter(path => path.startsWith("/p/") || path.startsWith("/q/")), ["/q/r a 1920.jpg", "/q/r b 1920.jpg", "/q/z.zip"]);
    // the same file moved twice is one part for each step
    const twice = run([{ do: "move", to: "/q", under: "" }, { do: "move", to: "/p", under: "" }], files(["/p/a.jpg", "image", 1]), disk({ "/p/a.jpg": "image", "/q": "dir" }));
    assert.deepEqual(twice.parts.map(part => part.items.map(item => item.from + ">" + item.to)), [["/p/a.jpg>/q/a.jpg"], ["/q/a.jpg>/p/a.jpg"]]);
}

// ── a step that fails ends it: what was done stays, and it is told which ──
{
    const host = disk({ "/p/a.jpg": "image", "/p/b.png": "image", "/q": "dir" });
    host.failOn = "compress";
    const out = run([{ do: "move", to: "/q", under: "" }, { do: "zip", name: "z" }, { do: "trash" }], files(["/p/a.jpg", "image", 1], ["/p/b.png", "image", 1]), host);
    assert.equal(out.result.ok, false);
    assert.equal(out.result.failed, 1);
    assert.equal(out.result.message, "Operation failed");
    assert.deepEqual(out.parts.map(part => part.kind), ["move"]);
    assert.ok(!host.calls.includes("trash"), "nothing after it ran");
    assert.deepEqual(host.tree().filter(path => path.startsWith("/q/")), ["/q/a.jpg", "/q/b.png"]);
    // a reply that is no path is a failure too
    const odd = disk({ "/p/a.jpg": "image" });
    const run2 = odd.run;
    odd.run = (command, fields, done) => command === "trash" ? done(true, { path: "/x" }) : run2(command, fields, done);
    assert.equal(run([{ do: "trash" }], files(["/p/a.jpg", "image", 1]), odd).result.ok, false);
}

// a stop leaves the work done and ends before the next one
{
    const host = disk({ "/p/a.jpg": "image", "/p/b.png": "image", "/q": "dir" });
    const first = host.run;
    host.run = (command, fields, done) => { first(command, fields, done); if (command === "move") host.stop = true; };
    const out = run([{ do: "move", to: "/q", under: "" }, { do: "trash" }], files(["/p/a.jpg", "image", 1], ["/p/b.png", "image", 1]), host);
    assert.equal(out.result.ok, false);
    assert.equal(out.result.stopped, true);
    assert.deepEqual(out.parts.map(part => [part.kind, part.items.length]), [["move", 1]]);
    assert.ok(host.tree().includes("/p/b.png"));
}

// many files take no stack
{
    const many = [], tree = { "/q": "dir" };
    for (let i = 0; i < 6000; i++) { tree["/p/" + i + ".txt"] = "text"; many.push(["/p/" + i + ".txt", "text", 1]); }
    const host = disk(tree);
    const shown = plan([{ do: "move", to: "/q", under: "" }, { do: "zip", name: "" }], files(...many), host);
    assert.equal(shown.rows.length, 6000);
    assert.equal(shown.rows[5999].via, "q.zip");
}

// the three to begin with all read back whole
for (const one of recipe.starters("Small")) assert.equal(recipe.read({ steps: one.steps }).dropped, 0, one.key);
assert.equal(recipe.starters("Small")[0].steps[1].to, "./Small");

// beside the files means the folder of each of them, in whichever folder the recipe runs
{
    const host = disk({ "/a/1.txt": "text", "/b/2.txt": "text", "/b/Small": "dir" });
    const shown = plan([{ do: "move", to: "./Small", under: "" }], files(["/a/1.txt", "text", 1], ["/b/2.txt", "text", 1]), host);
    assert.deepEqual(shown.rows.map(row => row.folder), ["/a/Small", "/b/Small"]);
    assert.deepEqual(shown.notes.filter(note => note.code === "made").map(note => note.folder), ["/a/Small"]);
    const month = plan([{ do: "move", to: ".", under: "month" }], files(["/a/1.txt", "text", 1e9]), host);
    assert.deepEqual([month.rows[0].folder, month.notes.length], ["/a/2001-09", 1]);
    assert.deepEqual(plan([{ do: "move", to: ".", under: "" }], files(["/a/1.txt", "text", 1]), host).notes.map(note => note.code), ["there"]);
}

console.log("ok recipe");
