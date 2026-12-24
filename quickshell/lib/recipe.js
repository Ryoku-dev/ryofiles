// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// A recipe is a few steps for the chosen files, kept under a name. The same
// flow runs twice: on a made-up disk to show what will happen, and on the real
// one through the operations the window already has. No Qt here, so the rules
// can be tested with Node. A step that runs a program does not exist.
var most = 12;
var kinds = ["rename", "shrink", "copy", "move", "zip", "extract", "trash"];
var sizes = [1280, 1920, 2560];
var range = { longest: [16, 8192], quality: [40, 95], start: [0, 99999] };
var unders = ["", "month", "year"];
var letters = ["", "lower", "upper", "title"];
var pictureEnds = ["jpg", "jpeg", "png", "gif", "bmp", "webp"];

// ── reading what somebody wrote ──

function _text(value, longest) { return typeof value === "string" && value.length <= longest && !/[\u0000-\u001f\u007f]/.test(value); }
function _whole(value, bounds) { return Number.isInteger(value) && value >= bounds[0] && value <= bounds[1]; }

// A folder by its whole path, cleaned; "" when it cannot be one.
function folder(value) {
    if (!_text(value, 4096) || value.charAt(0) !== "/") return "";
    const parts = value.split("/").filter(part => part !== "");
    return parts.some(part => part === "." || part === "..") ? "" : "/" + parts.join("/");
}
// Where a step puts things: a whole path, "." for the folder each file lies in,
// or "./Name" for a folder beside it, so that a kept recipe works in any folder.
function target(value) {
    if (value === ".") return value;
    if (typeof value === "string" && value.slice(0, 2) === "./") return value.length > 2 && nameOf(value.slice(2)) ? value : "";
    return folder(value);
}
// A name for one file: no slash, no control sign.
function nameOf(value) { return _text(value, 200) && value.indexOf("/") < 0 && value.trim() === value && value !== "." && value !== ".."; }

var _fail = {};
function _field(raw, key, fallback, ok) {
    if (raw[key] === undefined) return fallback;
    return ok(raw[key]) ? raw[key] : _fail;
}

// One step as it may be kept, or null when it is not one.
function step(raw) {
    if (!raw || typeof raw !== "object" || Array.isArray(raw)) return null;
    let out;
    switch (raw.do) {
    case "rename":
        out = { do: "rename",
            pattern: _field(raw, "pattern", "{name}", value => _text(value, 200) && value.trim() !== ""),
            find: _field(raw, "find", "", value => _text(value, 200)),
            into: _field(raw, "into", "", value => _text(value, 200)),
            exact: _field(raw, "exact", false, value => typeof value === "boolean"),
            letters: _field(raw, "letters", "", value => letters.indexOf(value) >= 0),
            start: _field(raw, "start", 1, value => _whole(value, range.start)) };
        break;
    case "shrink":
        out = { do: "shrink",
            longest: _field(raw, "longest", 1920, value => _whole(value, range.longest)),
            quality: _field(raw, "quality", 82, value => _whole(value, range.quality)) };
        break;
    case "copy":
    case "move": {
        const to = raw.to === undefined ? _fail : target(raw.to) || _fail;
        out = { do: raw.do, to: to, under: _field(raw, "under", "", value => unders.indexOf(value) >= 0) };
        break;
    }
    case "zip":
        out = { do: "zip", name: _field(raw, "name", "", value => value === "" || nameOf(value)) };
        break;
    case "extract":
    case "trash":
        out = { do: raw.do };
        break;
    default:
        return null;
    }
    return Object.keys(out).some(key => out[key] === _fail) ? null : out;
}

// A new step of this kind with the usual settings; where is the folder it puts things into.
function fresh(kind, where) { return step({ do: kind, to: target(where) || "." }); }

// What a kept recipe holds: { steps, dropped }. A step that is not understood
// is dropped and counted, so the pane can say so; the rest still works.
function read(data) {
    const list = data && Array.isArray(data.steps) ? data.steps : [];
    const steps = [];
    let dropped = data && data.steps !== undefined && !Array.isArray(data.steps) ? 1 : 0;
    for (const raw of list) {
        const one = steps.length < most ? step(raw) : null;
        if (one) steps.push(one); else dropped++;
    }
    return { steps: steps, dropped: dropped };
}
// the steps as they are kept: nothing the window added for itself
function clean(steps) { return read({ steps: steps }).steps; }
// the steps of a draft, each whole; one that cannot be is marked, so the flow stops there
function whole(steps) { return steps.map(raw => step(raw) || { do: raw && kinds.indexOf(raw.do) >= 0 ? raw.do : "trash", broken: true }); }
function same(a, b) { return JSON.stringify(clean(a)) === JSON.stringify(clean(b)); }

// a step that has its own idea of a new name for each file
function usesDates(steps) {
    return steps.some(one => (one.do === "copy" || one.do === "move") && (one.under === "month" || one.under === "year") || one.do === "rename" && String(one.pattern).indexOf("{date}") >= 0);
}
function shrinkable(name) { return pictureEnds.indexOf(String(name).slice(String(name).lastIndexOf(".") + 1).toLowerCase()) >= 0 && String(name).lastIndexOf(".") > 0; }

// ── the same flow on a made-up disk and on the real one ──

function _base(path) { return path.slice(path.lastIndexOf("/") + 1); }
function _dir(path) { const at = path.lastIndexOf("/"); return at <= 0 ? "/" : path.slice(0, at); }
function _join(where, name) { return (where === "/" ? "" : where) + "/" + name; }
function _item(path, kind, mod, src, own) { return { path: path, name: _base(path), folder: _dir(path), kind: kind, mod: mod, src: src, own: own }; }

// The day a file lies under: 2026-12 or 2026. Local time, as the rest of the window has it.
function stamp(seconds, under) {
    const day = new Date(seconds * 1000), month = String(day.getMonth() + 1).padStart(2, "0");
    return under === "year" ? String(day.getFullYear()) : day.getFullYear() + "-" + month;
}

var _ends = [".tar.gz", ".tar.xz", ".tar.zst", ".tar.bz2", ".tgz", ".zip"];
// An archive without the ends that make it one, as the backend cuts it.
function archiveStem(name) {
    const lower = name.toLowerCase();
    for (const end of _ends) if (lower.endsWith(end) && name.length > end.length) return name.slice(0, name.length - end.length);
    const dot = name.lastIndexOf(".");
    return dot > 0 ? name.slice(0, dot) : name;
}
// what a new archive is called when the reader gave no name
function zipName(step, items) {
    const text = step.name.trim();
    if (text !== "") return /\.(zip|tar\.gz)$/.test(text) ? text : text + ".zip";
    const whole = items.length === 1 ? items[0].name.replace(/(.)\.[^.]{1,5}$/, "$1") : _base(items[0].folder) || "Archive";
    return whole + ".zip";
}
// the backend lands an archive or a folder under " (2)" when its name is taken
function _numbered(name, there, folderLike) {
    if (!there[name]) return name;
    const stem = folderLike ? name : archiveStem(name), end = name.slice(stem.length);
    for (let n = 2; ; n++) if (!there[stem + " (" + n + ")" + end]) return stem + " (" + n + ")" + end;
}

function _series(list, one, done) {
    let at = 0;
    function loop(first) {
        let failure = first, again = true;
        while (again) {
            if (failure || at >= list.length) return done(failure || null);
            again = false;
            let inside = true;
            one(list[at], at++, next => {
                if (inside) { again = true; failure = next; } else loop(next);
            });
            inside = false;
        }
    }
    loop(null);
}

function _bad(message, code) { return { message: message || "Operation failed", code: code || "" }; }

// The path an operation answered with, or null when that is not one.
function _answer(result) { return typeof result === "string" && result.charAt(0) === "/" ? result : null; }

// host: { names, conflict, simulated, taken(folder), run(command, fields, done(ok, result, code, message)), stopped() }
// steps work on what the step before left. Every success is told to `told`
// for the history: told(kind, item, step).
function flow(draft, files, host, told, finished) {
    const steps = whole(draft);
    const state = { items: files.map((file, i) => _item(file.path, file.kind, file.mod, [i], true)), loc: files.map(file => ({ path: file.path, trashed: false })), notes: [], made: {} };
    const note = (at, code, more) => state.notes.push(Object.assign({ step: at, code: code }, more || {}));
    const dayOf = path => { const one = state.items.find(item => item.path === path); return one && one.mod || 0; };

    // each distinct folder once, and each made at most once for the whole run
    function ensure(at, where, done) {
        if (state.made[where]) return done(null);
        state.made[where] = true;
        if (host.stopped()) return done({ stopped: true });
        host.run("createFolder", { path: _dir(where), name: _base(where) }, (ok, result, code, message) => {
            if (ok) { told("create", { path: where, command: "createFolder" }, at); note(at, "made", { folder: where }); return done(null); }
            done(code === "exists" ? null : _bad(message, code));
        });
    }
    function everyFolder(at, wanted, done) { _series(wanted, (where, i, next) => ensure(at, where, next), done); }

    // run one operation on each of these, one after another
    function each(list, one, done) {
        _series(list, (item, i, next) => {
            if (host.stopped()) return next({ stopped: true });
            if (host.part) host.part(i, list.length);
            one(item, i, next);
        }, done);
    }

    function renaming(at, one, done) {
        const items = state.items, rows = host.names.plan(items.map(item => ({ path: item.path, name: item.name, kind: item.kind, linkKind: "" })),
            one, where => host.listing(where), dayOf);
        const wrong = rows.filter(row => row.state !== "" && row.state !== "same").length;
        if (wrong) {
            note(at, "rename-clash", { count: wrong });
            return done(host.simulated ? null : _bad("The new names do not fit"));
        }
        const wanted = rows.map((row, i) => ({ item: items[i], next: row.next })).filter((row, i) => rows[i].state === "");
        if (!wanted.length) { note(at, "rename-same"); return done(null); }
        if (host.stopped()) return done({ stopped: true });
        host.run("renameAll", { paths: wanted.map(row => row.item.path), names: wanted.map(row => row.next) }, (ok, result, code, message) => {
            if (!ok) return done(_bad(message, code));
            if (!Array.isArray(result) || result.length !== wanted.length || !result.every(_answer)) return done(_bad());
            wanted.forEach((row, i) => {
                told("rename", { from: row.item.path, to: result[i] }, at);
                Object.assign(row.item, _item(result[i], row.item.kind, row.item.mod, row.item.src, row.item.own));
                if (row.item.own) state.loc[row.item.src[0]].path = result[i];
            });
            done(null);
        });
    }

    function shrinking(at, one, done) {
        const pictures = state.items.filter(item => item.kind === "image" && shrinkable(item.name));
        if (!pictures.length) { note(at, "no-picture"); return done(null); }
        if (pictures.length < state.items.length) note(at, "passes", { count: state.items.length - pictures.length });
        const out = state.items.slice();
        each(pictures, (item, i, next) => {
            host.run("shrink", { path: item.path, longest: one.longest, quality: one.quality }, (ok, result, code, message) => {
                const path = ok ? _answer(result) : null;
                if (!path) return next(_bad(ok ? "" : message, code));
                told("shrink", { from: item.path, to: path, fields: { path: item.path, longest: one.longest, quality: one.quality } }, at);
                out[out.indexOf(item)] = _item(path, "image", item.mod, item.src, false);
                next(null);
            });
        }, failure => { state.items = out; done(failure); });
    }

    function placing(at, one, done) {
        const move = one.do === "move", out = state.items.slice();
        const wanted = [];
        let undated = 0;
        const folders = [], need = where => { if (folders.indexOf(where) < 0) folders.push(where); };
        for (const item of state.items) {
            const base = one.to === "." ? item.folder : one.to.charAt(0) === "." ? _join(item.folder, one.to.slice(2)) : one.to;
            let where = base;
            if (one.under !== "") {
                if (item.mod > 0) where = _join(base, stamp(item.mod, one.under)); else undated++;
            }
            if (move && where === item.folder) note(at, "there", { name: item.name });
            else {
                if (base !== item.folder) need(base);
                if (where !== item.folder) need(where);
                wanted.push({ item: item, where: where });
            }
        }
        if (undated) note(at, "undated", { count: undated });
        everyFolder(at, folders, failure => {
            if (failure) return done(failure);
            each(wanted, (row, i, next) => {
                const fields = move ? { path: row.item.path, target: row.where, conflict: "keep-both", noCrossDevice: true } : { path: row.item.path, target: row.where, conflict: "keep-both" };
                host.run(one.do, fields, (ok, result, code, message) => {
                    const path = ok ? _answer(result) : null;
                    if (!path) return next(_bad(ok ? "" : message, code));
                    told(one.do, { from: row.item.path, to: path }, at);
                    if (_base(path) !== row.item.name) note(at, "taken", { from: row.item.name, to: _base(path) });
                    const at2 = out.indexOf(row.item);
                    if (move) {
                        out[at2] = _item(path, row.item.kind, row.item.mod, row.item.src, row.item.own);
                        if (row.item.own) state.loc[row.item.src[0]].path = path;
                    } else out[at2] = _item(path, row.item.kind, row.item.mod, row.item.src, false);
                    next(null);
                });
            }, failure2 => { state.items = out; done(failure2); });
        });
    }

    function zipping(at, one, done) {
        const items = state.items;
        if (!items.length) return done(null);
        const name = zipName(one, items), target = items[0].folder;
        if (host.stopped()) return done({ stopped: true });
        host.run("compress", { paths: items.map(item => item.path), name: name, target: target }, (ok, result, code, message) => {
            const path = ok ? _answer(result) : null;
            if (!path) return done(_bad(ok ? "" : message, code));
            told("compress", { from: items[0].path, to: path, fields: { paths: items.map(item => item.path), name: name, target: target } }, at);
            if (_base(path) !== name) note(at, "taken", { from: name, to: _base(path) });
            state.items = [_item(path, "archive", Math.max.apply(null, items.map(item => item.mod)), [].concat.apply([], items.map(item => item.src)), false)];
            done(null);
        });
    }

    function extracting(at, done) {
        const archives = state.items.filter(item => item.kind === "archive");
        if (!archives.length) { note(at, "no-archive"); return done(null); }
        if (archives.length < state.items.length) note(at, "passes", { count: state.items.length - archives.length });
        const out = state.items.slice();
        each(archives, (item, i, next) => {
            host.run("extract", { path: item.path, target: item.folder }, (ok, result, code, message) => {
                const path = ok ? _answer(result) : null;
                if (!path) return next(_bad(ok ? "" : message, code));
                told("extract", { from: item.path, to: path, fields: { path: item.path, target: item.folder } }, at);
                out[out.indexOf(item)] = _item(path, "dir", item.mod, item.src, false);
                next(null);
            });
        }, failure => { state.items = out; done(failure); });
    }

    function trashing(at, done) {
        const wanted = state.loc.map((there, i) => ({ there: there, i: i })).filter(row => !row.there.trashed);
        if (!wanted.length) { note(at, "nothing"); return done(null); }
        each(wanted, (row, i, next) => {
            host.run("trash", { path: row.there.path }, (ok, result, code, message) => {
                const path = ok ? _answer(result) : null;
                if (!path) return next(_bad(ok ? "" : message, code));
                told("trash", { from: row.there.path, to: path }, at);
                row.there.trashed = true;
                state.items = state.items.filter(item => !(item.own && item.src[0] === row.i));
                next(null);
            });
        }, done);
    }

    let at = 0;
    function next() {
        if (at >= steps.length) return finished({ ok: true, failed: -1, state: state });
        const here = at++, one = steps[here];
        const over = failure => {
            if (!failure) return next();
            finished({ ok: false, failed: here, stopped: !!failure.stopped, message: failure.message || "", code: failure.code || "", state: state });
        };
        if (host.stopped()) return over({ stopped: true });
        if (host.begin) host.begin(here);
        if (one.broken) { note(here, "incomplete"); return over(host.simulated ? null : _bad("This step is not finished")); }
        if (!state.items.length && one.do !== "trash") { note(here, "nothing"); return over(null); }
        if (one.do === "rename") renaming(here, one, over);
        else if (one.do === "shrink") shrinking(here, one, over);
        else if (one.do === "copy" || one.do === "move") placing(here, one, over);
        else if (one.do === "zip") zipping(here, one, over);
        else if (one.do === "extract") extracting(here, over);
        else trashing(here, over);
    }
    next();
}

// ── the made-up disk of the preview ──

function _simulate(taken, asked, tools) {
    const dirs = {};
    // what is in a folder; null where there is none
    function dir(where) {
        if (dirs[where]) return dirs[where];
        const known = taken(where), made = { exists: known !== null, names: {} };
        if (known === undefined) asked[where] = true;
        for (const name of known || []) made.names[name] = true;
        return dirs[where] = made;
    }
    const gone = (code, text) => ({ ok: false, code: code, message: text });
    const list = {
        createFolder: f => {
            const parent = dir(f.path), here = _join(f.path, f.name);
            if (!parent.exists) return gone("bad_target", "Choose a folder");
            if (dir(here).exists || parent.names[f.name]) return gone("exists", "Something with that name is already there");
            dir(here).exists = true;
            parent.names[f.name] = true;
            return { ok: true, result: here };
        },
        copy: f => {
            const there = dir(f.target), name = _base(f.path);
            if (!there.exists) return gone("bad_target", "Choose a folder");
            const kept = there.names[name] ? tools.conflict.suggestName(name, Object.keys(there.names)) : name;
            there.names[kept] = true;
            return { ok: true, result: _join(f.target, kept) };
        },
        shrink: f => {
            const here = dir(_dir(f.path)), name = _base(f.path), dot = name.lastIndexOf(".");
            let out = name.slice(0, dot) + " " + f.longest + ".jpg";
            if (here.names[out]) out = tools.conflict.suggestName(out, Object.keys(here.names));
            here.names[out] = true;
            return { ok: true, result: _join(_dir(f.path), out) };
        },
        compress: f => {
            const there = dir(f.target);
            if (!there.exists) return gone("bad_target", "Choose a folder");
            const kept = _numbered(f.name, there.names, false);
            there.names[kept] = true;
            return { ok: true, result: _join(f.target, kept) };
        },
        extract: f => {
            const there = dir(f.target);
            if (!there.exists) return gone("bad_target", "Choose a folder");
            const kept = _numbered(archiveStem(_base(f.path)), there.names, true);
            there.names[kept] = true;
            return { ok: true, result: _join(f.target, kept) };
        },
        trash: f => {
            delete dir(_dir(f.path)).names[_base(f.path)];
            return { ok: true, result: "/trash/" + _base(f.path) };
        },
        renameAll: f => {
            const result = f.paths.map((path, i) => _join(_dir(path), f.names[i]));
            f.paths.forEach(path => { delete dir(_dir(path)).names[_base(path)]; });
            result.forEach(path => { dir(_dir(path)).names[_base(path)] = true; });
            return { ok: true, result: result };
        }
    };
    list.move = f => {
        const done = list.copy(f);
        if (done.ok) delete dir(_dir(f.path)).names[_base(f.path)];
        return done;
    };
    return {
        names: tools.names, conflict: tools.conflict, simulated: true,
        listing: where => Object.keys(dir(where).names),
        stopped: () => false,
        run: (command, fields, done) => {
            const one = list[command](fields);
            done(one.ok, one.result, one.code, one.message);
        }
    };
}

// What will happen to these files: { rows, notes, blocked, asked, waiting, ... }.
// taken(folder) is what is in a folder: its names, null for none, undefined
// when that is not known yet (then it is in `asked`). files: { path, name,
// kind, mod }, mod the day it changed or undefined when that is not known yet.
// tools: { names, conflict }, the modules of the window's own.
function plan(steps, files, taken, tools) {
    const asked = {}, host = _simulate(taken, asked, tools);
    const waiting = usesDates(steps) && files.some(file => file.mod === undefined);
    const rows = files.map((file, i) => ({ index: i, path: file.path, name: file.name, kind: file.kind, after: "", folder: file.path.slice(0, file.path.lastIndexOf("/")) || "/", fate: "", via: "", made: false, trashed: false }));
    let result = null;
    flow(steps, files.map(file => Object.assign({}, file, { mod: file.mod || 0 })), host, () => {}, over => { result = over; });
    const state = result.state, notes = state.notes.slice();
    if (!result.ok) notes.push({ step: result.failed, code: "stuck", message: result.message });
    for (const item of state.items) {
        for (const i of item.src) {
            const row = rows[i];
            if (item.src.length > 1) { row.fate = "packed"; row.via = item.name; } else row.after = item.name;
            row.folder = item.folder;
            row.made = !item.own;
        }
    }
    state.loc.forEach((there, i) => {
        if (there.trashed) rows[i].trashed = true;
        else if (rows[i].after === "" && rows[i].fate === "") { rows[i].after = _base(there.path); rows[i].folder = _dir(there.path); }
    });
    const blocked = notes.some(one => one.code === "rename-clash" || one.code === "stuck" || one.code === "incomplete");
    return { rows: rows, notes: notes, blocked: blocked, waiting: waiting, asked: Object.keys(asked), count: files.length,
        ready: files.length > 0 && !blocked && !waiting && steps.length > 0 };
}

// Runs the steps on the real disk. The host brings the operations: its run
// sends one to the backend. told(kind, item) hears of each thing that was done
// as it happens, so a step that fails halfway leaves its work in the history.
function execute(steps, files, host, told, finished) { flow(steps, files, host, told, finished); }

// What was done, as the parts of one history entry: [{ kind, items }], oldest first.
function parts(done) {
    const out = [];
    for (const one of done) {
        const last = out[out.length - 1];
        // one step, one part: what a later step did to the same file is undone first
        if (last && last.at === one.at && last.kind === one.kind && one.kind !== "create") last.items.push(one.item);
        else out.push({ at: one.at, kind: one.kind, items: [one.item] });
    }
    return out.map(part => ({ kind: part.kind, items: part.items }));
}

// The starting three for a reader who has kept none. small: the name of the folder for smaller pictures.
function starters(small) {
    return [
        { key: "small", steps: [{ do: "shrink", longest: 1920, quality: 82 }, { do: "move", to: target("./" + small) || ".", under: "" }] },
        { key: "pack", steps: [{ do: "zip", name: "" }, { do: "trash" }] },
        { key: "month", steps: [{ do: "move", to: ".", under: "month" }] }
    ];
}

if (typeof module !== "undefined" && module.exports)
    module.exports = { most: most, kinds: kinds, sizes: sizes, range: range, unders: unders, letters: letters, step: step, read: read, clean: clean, same: same,
        fresh: fresh, folder: folder, target: target, nameOf: nameOf, usesDates: usesDates, shrinkable: shrinkable, stamp: stamp, archiveStem: archiveStem, zipName: zipName,
        flow: flow, plan: plan, execute: execute, parts: parts, starters: starters };
