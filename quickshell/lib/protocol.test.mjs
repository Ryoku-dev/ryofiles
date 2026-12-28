// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const { apiVersion, validatePingResult, validateJobAskResult, validateJobViewResult, parseLine, validateListResult, validateSearchResult, validateWatchResult, validateStatResult, validateFolderSizeResult, validateStartPathResult, validateCancelResult, validatePauseResult, validateResumeResult, validateThumbnailResult, validateMediaInfoResult, validateReadTextResult, validateArchiveResult, validateSpaceResult, validateCopiesResult, validateAlikeResult, validateGitStatusResult, validateGitDiffResult, validateGitDoneResult, validateGitBranchesResult, validateLookResult, validateEditTextResult, validateSaveTextResult, validateInkTextResult, validatePeekResult, validateShapesResult, validateOverviewResult, validateDevicesResult, validateDeviceActionResult, validateAppsForResult, validatePermissionsResult, validateClipboardStateResult, validateClipboardResult, kinds, validatorFor, requestFits, maxRequestCodeUnits, isStaleListing, trashLocation } = require("./protocol.js");

function check(name, fn) {
    fn();
    console.log(`ok ${name}`);
}

const go = name => readFileSync(new URL("../../backend/" + name, import.meta.url), "utf8");

check("the window and the backend carry the same number", () => {
    assert.equal(Number(/const apiVersion = (\d+)/.exec(go("model.go"))[1]), apiVersion);
    assert.deepEqual(validatePingResult({ pong: true, api: 7 }), { api: 7 });
    assert.deepEqual(validatePingResult({ pong: true }), { api: 1 }, "one from before the number existed");
});

check("a new command raises the number", () => {
    const code = go("handler.go") + go("serve.go") + go("protocol.go");
    for (const kind of Object.values(kinds))
        if (kind !== "operation") assert.ok(code.includes('"' + kind + '"'), kind + " is known to the backend");
    const handled = go("handler.go").match(/case ("\w+"(?:, "\w+")*|commandThumbnail)/g).join();
    // Changed on purpose? Raise apiVersion on both sides, then write the new pair here.
    assert.equal(apiVersion + " " + createHash("sha256").update(handled).digest("hex").slice(0, 12), "9 6215b00441ea");
});

check("validates the apps this machine has for a file", () => {
    const apps = [{ id: "first.desktop", name: "First App", icon: "/a/paint.png" }];
    assert.deepEqual(validateAppsForResult({ apps }), apps);
    assert.deepEqual(validateAppsForResult({ apps: [{ id: "a.desktop", name: "A", icon: 4 }] }),
        [{ id: "a.desktop", name: "A", icon: "" }], "an icon that is not words is none");
    assert.deepEqual(validateAppsForResult({ apps: [] }), [], "no app is an empty list, not a failure");
    assert.equal(validateAppsForResult(null), null);
    assert.equal(validateAppsForResult({}), null);
    for (const bad of [{ id: "first", name: "A" }, { id: "/usr/share/applications/first.desktop", name: "A" },
        { id: "../first.desktop", name: "A" }, { id: ".hidden.desktop", name: "A" },
        { id: "a".repeat(251) + ".desktop", name: "A" }, { id: "first.desktop", name: "" },
        { id: "first.desktop", name: "A".repeat(4097) }, { id: "first.desktop", name: "A", icon: "i".repeat(513) }])
        assert.equal(validateAppsForResult({ apps: [bad] }), null, JSON.stringify(bad).slice(0, 60));
    assert.equal(validatorFor(kinds.appsFor), validateAppsForResult);
});

check("validates the ask button's answers and a plan to draw", () => {
    assert.deepEqual(validatePingResult({ api: 6, window: "ABC" }), { api: 6, window: "ABC" });
    assert.equal(parseLine('{"id":0,"event":"job","job":"ABC","state":"gone"}').state, "gone");
    assert.equal(parseLine('{"id":0,"event":"job","job":"ABC","state":"done"}').old, false);
    assert.equal(parseLine('{"id":0,"event":"job","job":"ABC","state":"done","old":true}').old, true);
    for (const bad of ['{"id":0,"event":"job","job":"","state":"done"}', '{"id":0,"event":"job","job":"A","state":"spent"}'])
        assert.equal(parseLine(bad), null);
    assert.deepEqual(validateJobAskResult({ status: "off" }), { status: "off", said: "" });
    assert.equal(validateJobAskResult({ status: "maybe" }), null);
    const view = { id: "A", state: "planned", folder: "/d", total: 1, left: 0, stays: [], marks: [{ path: "/d/a", do: "rename", name: "b\nc" }] };
    assert.equal(validateJobViewResult(view).marks[0].name, "b\nc");
    for (const bad of [null, {}, { ...view, state: "gone" }, { ...view, marks: [{ path: "a", do: "rename" }] }, { ...view, marks: [{ path: "/a", do: "folder" }] }, { ...view, stays: [1] }])
        assert.equal(validateJobViewResult(bad), null);
});

check("parses a successful reply", () => {
    const reply = parseLine('{"id":1,"ok":true,"result":{"path":"/home/clem","entries":[]}}');
    assert.equal(reply.id, 1);
    assert.equal(reply.ok, true);
    assert.equal(reply.result.path, "/home/clem");
});

check("parses an error reply", () => {
    const reply = parseLine('{"id":2,"ok":false,"code":"read_failed","error":"nope"}');
    assert.equal(reply.ok, false);
    assert.equal(reply.code, "read_failed");
});

check("rejects bad lines", () => {
    for (const line of ["", "not json", "{}", '{"id":"1","ok":true}', "[]",
        '{"id":4,"ok":false,"code":"x"}',
        '{"id":5,"ok":false,"error":"x"}']) {
        assert.equal(parseLine(line), null, line);
    }
});

check("parses a string result from copy or move", () => {
    const reply = parseLine('{"id":3,"ok":true,"source":"/home/clem/file.txt","crossDevice":true,"notesLost":true,"result":"/home/clem/Notes/file.txt"}');
    assert.equal(reply.id, 3);
    assert.equal(reply.ok, true);
    assert.equal(reply.source, "/home/clem/file.txt");
    assert.equal(reply.crossDevice, true);
    assert.equal(reply.notesLost, true);
    assert.equal(parseLine('{"id":3,"ok":true,"result":"/x"}').notesLost, false);
    assert.equal(reply.result, "/home/clem/Notes/file.txt");
});

check("validates entries", () => {
    const list = validateListResult({
        path: "/home/clem",
        entries: [
            { name: "Notes", path: "/home/clem/Notes", kind: "dir" },
            { name: "shortcut", path: "/home/clem/shortcut", kind: "link", linkKind: "dir" },
            { name: "old.txt", path: "/home/clem/.local/share/Trash/files/old.txt", kind: "text" }
        ]
    });
    assert.equal(list.entries.length, 3);
    assert.equal(list.entries[0].name, "Notes");
    assert.equal(list.entries[0].linkKind, "");
    assert.equal(list.entries[1].kind, "link");
    assert.equal(list.entries[1].linkKind, "dir");
    assert.equal(list.entries[0].modified, undefined);
    assert.equal(list.stamp, "");
    assert.equal(validateListResult({ path: "/", entries: [], stamp: "17" }).stamp, "17");
    // a listing with dates has one for every file, 0 where none could be read
    const dated = validateListResult({ path: "/", dated: true, entries: [{ name: "a", path: "/a", kind: "text", modified: 1700000000 }, { name: "b", path: "/b", kind: "text" }] });
    assert.deepEqual(dated.entries.map(entry => entry.modified), [1700000000, 0]);
});

check("rejects malformed entries", () => {
    for (const result of [null, {}, { entries: {} }, { entries: [{ name: "x" }] }]) {
        assert.equal(validateListResult(result), null);
    }
});

check("validates watch results", () => {
    const watching = validateWatchResult({ path: "/home/clem", watching: true });
    assert.deepEqual(watching, { path: "/home/clem", watching: true });
    assert.equal(validateWatchResult({ path: "", watching: false }).watching, false);
    for (const bad of [null, {}, { path: "/x" }, { watching: true }, { path: "/x", watching: "yes" }]) {
        assert.equal(validateWatchResult(bad), null);
    }
});

check("validates search results", () => {
    const search = validateSearchResult({
        path: "/home/clem",
        entries: [{
            name: "report.txt", path: "/home/clem/sub/report.txt",
            kind: "text", relative: "sub/report.txt"
        }],
        truncated: true,
        contentSkipped: 2
    });
    assert.equal(search.path, "/home/clem");
    assert.equal(search.entries.length, 1);
    assert.equal(search.entries[0].relative, "sub/report.txt");
    assert.equal(search.entries[0].linkKind, "");
    assert.equal(search.truncated, true);
    assert.equal(search.contentSkipped, 2);
    assert.equal(validateSearchResult({ path: "/x", entries: [] }).truncated, false);
    assert.equal(validateSearchResult({ path: "/x", entries: [], contentSkipped: -1 }).contentSkipped, 0);
    for (const bad of [null, {}, { path: "/x" }, { entries: [] }, { path: "/x", entries: [{ name: "x" }] }]) {
        assert.equal(validateSearchResult(bad), null);
    }
});

check("validates batched stat results", () => {
    const stats = validateStatResult({
        stats: [{ path: "/home/clem/notes.txt", size: 5, modified: 1700000000 }]
    });
    assert.equal(stats.stats.length, 1);
    assert.equal(stats.stats[0].size, 5);
    assert.equal(stats.stats[0].error, "");
    assert.equal(stats.stats[0].kind, "");
    assert.equal(stats.stats[0].files, 0);
    assert.equal(validateStatResult({ stats: [{ path: "x" }] }), null);
});

check("validates stat properties", () => {
    const stats = validateStatResult({
        stats: [{
            path: "/home/clem/notes", kind: "dir", size: 4096, modified: 1700000000,
            owner: "clem", group: "clem", permissions: "drwxr-xr-x",
            files: 3, folders: 2, originalPath: "/home/clem/Documents/notes"
        }]
    });
    assert.deepEqual(stats.stats[0], {
        path: "/home/clem/notes", kind: "dir", size: 4096, modified: 1700000000,
        owner: "clem", group: "clem", permissions: "drwxr-xr-x", mode: -1,
        type: "", files: 3, folders: 2, target: "", targetKind: "", disk: 0, originalPath: "/home/clem/Documents/notes", error: ""
    });
    const withMode = validateStatResult({
        stats: [{
            path: "/home/clem/notes", kind: "dir", size: 4096, modified: 1700000000,
            owner: "clem", group: "clem", permissions: "drwxr-xr-x", mode: 0o755
        }]
    });
    assert.equal(withMode.stats[0].mode, 0o755);
});

check("validates link targets", () => {
    const stats = validateStatResult({
        stats: [{
            path: "/home/clem/shortcut", kind: "link", size: 9,
            modified: 1700000000, target: "/home/clem/notes", targetKind: "file"
        }]
    });
    assert.equal(stats.stats[0].kind, "link");
    assert.equal(stats.stats[0].target, "/home/clem/notes");
    assert.equal(stats.stats[0].targetKind, "file");
});

check("validates recursive folder sizes", () => {
    const sizes = validateFolderSizeResult({
        sizes: [{ path: "/home/clem/Documents", size: 4096, files: 3, folders: 2 }]
    });
    assert.equal(sizes.sizes.length, 1);
    assert.deepEqual(sizes.sizes[0], {
        path: "/home/clem/Documents", size: 4096, files: 3, folders: 2, error: ""
    });
    assert.equal(validateFolderSizeResult({ sizes: [{ path: "x" }] }), null);
    assert.equal(validateFolderSizeResult({ sizes: "nope" }), null);
});

check("names the merged trash location", () => {
    assert.equal(trashLocation, "trash:");
});

check("validates the start path", () => {
    assert.deepEqual(validateStartPathResult({ path: "/home/clem/Documents" }), {
        path: "/home/clem/Documents"
    });
    // with the names this person's folders have, from a backend that knows them
    const folders = { Desktop: "/h/Escritorio", Documents: "/h/Documentos", Downloads: "/h/Descargas", Music: "/h/M", Pictures: "/mnt/P", Videos: "/h/V" };
    assert.deepEqual(validateStartPathResult({ path: "/h", folders: { ...folders, Other: "/x" } }), { path: "/h", folders, wallpaper: false });
    assert.equal(validateStartPathResult({ path: "/h", folders, wallpaper: true }).wallpaper, true);
    for (const bad of [null, 3, {}, { ...folders, Music: "M" }, { ...folders, Videos: undefined }])
        assert.deepEqual(validateStartPathResult({ path: "/h", folders: bad }), { path: "/h" });
    assert.equal(validateStartPathResult({ path: "" }), null);
    assert.equal(validateStartPathResult(null), null);
    assert.equal(validateStartPathResult({}), null);
});

check("validates cancel results", () => {
    assert.deepEqual(validateCancelResult({ stopped: true }), { stopped: true });
    assert.deepEqual(validateCancelResult({ stopped: false }), { stopped: false });
    assert.equal(validateCancelResult({}), null);
});

check("validates pause and resume results", () => {
    assert.deepEqual(validatePauseResult({ paused: true }), { paused: true });
    assert.deepEqual(validateResumeResult({ resumed: false }), { resumed: false });
    for (const bad of [null, {}, { paused: "yes" }, { resumed: 1 }]) {
        assert.equal(validatePauseResult(bad), null);
        assert.equal(validateResumeResult(bad), null);
    }
    assert.equal(validatorFor(kinds.pause), validatePauseResult);
    assert.equal(validatorFor(kinds.resume), validateResumeResult);
});

check("a progress line carries its bytes", () => {
    const line = parseLine('{"id":0,"event":"progress","request":4,"done":300,"total":1000}');
    assert.deepEqual([line.request, line.part, line.done, line.total], [4, 0.3, 300, 1000]);
    assert.equal(parseLine('{"id":0,"event":"progress","request":4,"done":1,"total":0}'), null);
});

check("a found line carries the list so far", () => {
    const found = parseLine('{"id":0,"event":"found","request":17,"result":{"path":"/home/x","entries":[{"name":"a.txt","path":"/home/x/a.txt","kind":"file"}],"truncated":true,"contentSkipped":2}}');
    assert.deepEqual(found, { id: 0, ok: true, event: "found", request: 17,
        result: { path: "/home/x", entries: [{ name: "a.txt", path: "/home/x/a.txt", kind: "file", linkKind: "", relative: "" }],
            truncated: true, contentSkipped: 2 } });
    for (const bad of ['{"id":0,"event":"found","request":0,"result":{"path":"/x","entries":[]}}',
                      '{"id":0,"event":"found","result":{"path":"/x","entries":[]}}',
                      '{"id":0,"event":"found","request":1.5,"result":{"path":"/x","entries":[]}}',
                      '{"id":0,"event":"found","request":-3,"result":{"path":"/x","entries":[]}}',
                      '{"id":0,"event":"found","request":17}',
                      '{"id":0,"event":"found","request":17,"result":{"path":"/x","entries":[{"name":"a"}]}}',
                      '{"id":0,"event":"found","request":17,"result":{"entries":[]}}'])
        assert.equal(parseLine(bad), null);
});

check("validates thumbnail results", () => {
    const thumb = validateThumbnailResult({ path: "/home/clem/clip.mp4", file: "/home/clem/.cache/ryofiles/thumbnails/ab.png" });
    assert.equal(thumb.file.endsWith(".png"), true);
    assert.equal(validateThumbnailResult({ path: "x" }), null);
    assert.equal(validateThumbnailResult({ path: "x", file: "" }), null);
    assert.equal(validateThumbnailResult({ path: "x", file: "/tmp/bad.jpg" }), null);
});

check("validates media info results", () => {
    const info = validateMediaInfoResult({
        path: "/home/clem/photo.jpg", width: 1920, height: 1080, duration: 0,
        exif: { make: "Canon", model: "EOS R5", date: "2026:01:02 03:04:05", orientation: 6 }
    });
    assert.equal(info.width, 1920);
    assert.equal(info.height, 1080);
    assert.equal(info.duration, 0);
    assert.equal(info.exif.make, "Canon");
    assert.equal(info.exif.orientation, 6);
    const sparse = validateMediaInfoResult({ path: "/home/clem/a.png", width: 0, height: 0, duration: 0 });
    assert.equal(sparse.exif.make, "");
    assert.equal(sparse.exif.orientation, 1);
    for (const result of [
        null, {}, { path: "" }, { path: "x", width: -1, height: 0, duration: 0 },
        { path: "x", width: 1.5, height: 0, duration: 0 },
        { path: "x", width: 0, height: 0, duration: "1" },
        { path: "x", width: 0, height: 0, duration: -1 }
    ]) {
        assert.equal(validateMediaInfoResult(result), null, JSON.stringify(result));
    }
});

const backendDevice = {
    name: "Storage", label: "Storage", path: "/mnt/storage", kind: "partition",
    size: "931.5G", model: "ST1000LM048-2E7172", mount: "/mnt/storage/", device: "/dev/sda1"
};

check("validates device results against the backend shape", () => {
    const devices = validateDevicesResult({ devices: [backendDevice] });
    assert.equal(devices.length, 1);
    assert.deepEqual(devices[0], {
        name: "Storage", label: "Storage", path: "/mnt/storage", kind: "partition",
        size: "931.5G", free: "", device: "/dev/sda1", id: "", mounted: true, removable: false, unmountable: false
    });
    const unmountable = validateDevicesResult({ devices: [{ ...backendDevice, unmountable: true }] });
    assert.equal(unmountable[0].unmountable, true);
    assert.equal(validateDevicesResult({ devices: [{ ...backendDevice, free: "22.7G" }] })[0].free, "22.7G");
    assert.equal(validateDevicesResult({ devices: [{ ...backendDevice, id: "AAAA/one" }] })[0].id, "AAAA/one");
    assert.deepEqual(validateDevicesResult({ devices: [] }), []);
});

check("validates unmounted removable devices", () => {
    const devices = validateDevicesResult({ devices: [{
        name: "USB", label: "USB", path: "", kind: "partition",
        size: "8G", device: "/dev/sdb1", mounted: false, removable: true
    }] });
    assert.deepEqual(devices[0], {
        name: "USB", label: "USB", path: "", kind: "partition",
        size: "8G", free: "", device: "/dev/sdb1", id: "", mounted: false, removable: true, unmountable: false
    });
    assert.equal(validateDevicesResult({ devices: [{ ...backendDevice, mounted: false }] }), null);
    assert.equal(validateDevicesResult({ devices: [{ ...backendDevice, mounted: false, path: "", device: "" }] }), null);
    assert.equal(validateDevicesResult({ devices: [{ ...backendDevice, device: "/tmp/sdb1" }] }), null);
});

check("validates mount and eject action results", () => {
    const action = validateDeviceActionResult({
        path: "/media/user/USB",
        devices: [{ ...backendDevice, path: "/media/user/USB", mounted: true, removable: true }]
    });
    assert.equal(action.path, "/media/user/USB");
    assert.equal(action.devices.length, 1);
    assert.deepEqual(validateDeviceActionResult({ devices: [] }), { path: "", devices: [] });
    assert.equal(validateDeviceActionResult({ path: "relative", devices: [] }), null);
    assert.equal(validateDeviceActionResult({ path: "/media/user/USB" }), null);
    assert.equal(validateDeviceActionResult(null), null);
});

check("devices reject empty fields and fall back on unknown kinds", () => {
    assert.equal(validateDevicesResult({ devices: [{ ...backendDevice, name: "" }] }), null);
    assert.equal(validateDevicesResult({ devices: [{ ...backendDevice, path: "" }] }), null);
    assert.equal(validateDevicesResult({ devices: [{ ...backendDevice, mount: "[SWAP]", path: "" }] }), null);
    assert.equal(validateDevicesResult({ devices: [{ name: "x" }] }), null);
    assert.equal(validateDevicesResult({ devices: "nope" }), null);
    const unknown = validateDevicesResult({ devices: [{ ...backendDevice, kind: "banana" }] });
    assert.equal(unknown[0].kind, "drive");
});

check("validates pages to read", () => {
    const page = validateReadTextResult({ path: "/a.md", form: "markdown", language: "Markdown", lines: [["k#"], []],
        blocks: [{ kind: "p", pieces: [" hi"] }, { kind: "table", rows: [[[" a"]]] }], tidied: false, partial: true });
    assert.equal(page.form, "markdown");
    assert.equal(page.blocks.length, 2);
    assert.equal(page.partial, true);
    assert.equal(validateReadTextResult({ path: "/a", lines: [] }).form, "text");
    for (const bad of [null, {}, { path: "/a" }, { path: "/a", lines: [["" ]] }, { path: "/a", lines: ["x"] },
        { path: "/a", lines: [], blocks: [{ kind: "p", pieces: [1] }] }, { path: "/a", lines: [], blocks: [{ kind: "table", rows: [["a"]] }] }])
        assert.equal(validateReadTextResult(bad), null);
});

check("validates a look into a folder", () => {
    const card = name => ({ path: "/a/" + name, kind: "image" });
    assert.deepEqual(validatePeekResult({ path: "/a", count: 7, cards: [card(1), Object.assign({ size: 3 }, card(2)), card(3), card(4)] }),
        { path: "/a", count: 7, more: false, cards: [card(1), card(2), card(3)] });
    for (const bad of [null, {}, { path: "/a", count: -1, cards: [] }, { path: "/a", count: 1 }, { path: "/a", count: 1, cards: [{ path: "b.jpg", kind: "image" }] },
        { path: "/a", count: 1, cards: [{ path: "/b.jpg" }] }])
        assert.equal(validatePeekResult(bad), null);
});

check("validates shapes and an overview", () => {
    assert.deepEqual(validateShapesResult({ shapes: [{ path: "/a", width: 3, height: 2, more: 1 }] }), { shapes: [{ path: "/a", width: 3, height: 2 }] });
    for (const bad of [null, {}, { shapes: [null] }, { shapes: [{ path: "/a", width: -1, height: 2 }] }, { shapes: [{ path: "/a", width: 1.5, height: 2 }] }])
        assert.equal(validateShapesResult(bad), null);
    const good = { path: "/a", total: 10, free: 4, newest: [{ path: "/a/1", kind: "dir", modified: 7 }], old: { count: 1, size: 5, largest: Array(9).fill({ path: "/a/1", kind: "image", size: 4 }) } };
    assert.equal(validateOverviewResult(good).old.largest.length, 8);
    // an older backend does not say whether there was a folder to look into
    assert.deepEqual([undefined, true, false].map(looked => validateOverviewResult({ ...good, looked }).looked), [true, true, false]);
    for (const bad of [null, {}, { ...good, free: "4" }, { ...good, old: null }, { ...good, newest: undefined }, { ...good, newest: [{ path: "/a/1", kind: "dir" }] }, { ...good, old: { count: 1, size: 5, largest: [{ path: "b", kind: "file", size: 1 }] } }])
        assert.equal(validateOverviewResult(bad), null);
});

check("validates branches and a look into an archive", () => {
    assert.deepEqual(validateGitBranchesResult({ branches: [{ name: "a", when: 5, words: "x", more: 1 }, { name: "b", remote: true }] }),
        { branches: [{ name: "a", when: 5, words: "x", remote: false }, { name: "b", when: 0, words: "", remote: true }] });
    for (const bad of [null, {}, { branches: [null] }, { branches: [{ name: "" }] }]) assert.equal(validateGitBranchesResult(bad), null);
    assert.deepEqual(validateLookResult({ path: "/c/a.txt", name: "a.txt", kind: "text", more: 1 }), { path: "/c/a.txt", name: "a.txt", kind: "text" });
    for (const bad of [null, {}, { path: "a", name: "a", kind: "text" }, { path: "/a", name: "", kind: "text" }, { path: "/a", name: "a" }]) assert.equal(validateLookResult(bad), null);
});

check("every declared reply kind maps to a validator", () => {
    const validators = {
        listDir: validateListResult,
        listTrash: validateListResult,
        stat: validateStatResult,
        folderSize: validateFolderSizeResult,
        startPath: validateStartPathResult,
        cancel: validateCancelResult,
        pause: validatePauseResult,
        resume: validateResumeResult,
        thumbnail: validateThumbnailResult,
        mediaInfo: validateMediaInfoResult,
        readText: validateReadTextResult,
        listArchive: validateArchiveResult,
        space: validateSpaceResult,
        copies: validateCopiesResult,
        alike: validateAlikeResult,
        gitStatus: validateGitStatusResult,
        gitDiff: validateGitDiffResult,
        gitAdd: validateGitDoneResult,
        gitDrop: validateGitDoneResult,
        gitCommit: validateGitDoneResult,
        gitUncommit: validateGitDoneResult,
        gitSwitch: validateGitDoneResult,
        gitBranch: validateGitDoneResult,
        gitBranches: validateGitBranchesResult,
        lookInto: validateLookResult,
        editText: validateEditTextResult,
        saveText: validateSaveTextResult,
        inkText: validateInkTextResult,
        peekFolder: validatePeekResult,
        shapes: validateShapesResult,
        overview: validateOverviewResult,
        devices: validateDevicesResult,
        mountDevice: validateDeviceActionResult,
        unmountDevice: validateDeviceActionResult,
        ejectDevice: validateDeviceActionResult,
        setClipboard: validateClipboardStateResult,
        getClipboard: validateClipboardResult,
        clearClipboard: validateClipboardStateResult
    };
    for (const kind of Object.keys(validators))
        assert.equal(validatorFor(kinds[kind]), validators[kind]);
    assert.equal(validatorFor("operation"), null);
    assert.equal(validatorFor("nope"), null);
});

check("caps request lines before they reach the backend", () => {
    // ten thousand ordinary paths, a big folder selected and copied, must fit
    assert.equal(requestFits(JSON.stringify(Array(10000).fill("/home/someone/Pictures/Holiday/IMG_20260704_120000.jpg"))), true);
    assert.equal(requestFits("x".repeat(maxRequestCodeUnits)), true);
    assert.equal(requestFits("x".repeat(maxRequestCodeUnits + 1)), false);
    assert.equal(requestFits(null), false);
});

check("accepts only the reserved protocol notice at id zero", () => {
    const notice = parseLine('{"id":0,"ok":false,"code":"request_too_large","error":"request too large"}');
    assert.equal(notice.id, 0);
    assert.equal(notice.code, "request_too_large");
    assert.equal(parseLine('{"id":0,"ok":false,"code":"read_failed","error":"nope"}'), null);
    assert.equal(parseLine('{"id":0,"event":"dirChanged"}'), null);
    assert.equal(parseLine('{"id":0,"event":"dirChanged","path":""}'), null);
    assert.equal(parseLine('{"id":0,"event":"dirChanged","path":"/x","names":[1]}'), null);
    const changed = parseLine('{"id":0,"event":"dirChanged","path":"/home/clem","names":["a.txt"],"listing":true,"content":true}');
    assert.equal(changed.id, 0);
    assert.equal(changed.ok, true);
    assert.equal(changed.event, "dirChanged");
    assert.equal(changed.path, "/home/clem");
    assert.deepEqual(changed.names, ["a.txt"]);
    assert.equal(changed.listing, true);
    assert.equal(changed.content, true);
    const bare = parseLine('{"id":0,"event":"dirChanged","path":"/home/clem","listing":true}');
    assert.deepEqual(bare.names, []);
    assert.equal(bare.content, false);
    assert.equal(parseLine('{"id":-1,"ok":true,"result":{}}'), null);
});

check("ignores stale listing replies", () => {
    assert.equal(isStaleListing(0, 1), false);
    assert.equal(isStaleListing(1, 1), true);
    assert.equal(isStaleListing(5, 3), true);
    assert.equal(isStaleListing(3, 5), false);
    assert.equal(isStaleListing(3, undefined), true);
});

check("validates desktop clipboard replies", () => {
    assert.deepEqual(validateClipboardStateResult({ available: true }), { available: true });
    assert.equal(validateClipboardStateResult({}), null);
    assert.deepEqual(validateClipboardResult({ available: false, own: false, hasFiles: false }), {
        available: false, own: false, hasFiles: false, mode: "", paths: [], error: ""
    });
    assert.deepEqual(validateClipboardResult({
        available: true, own: false, hasFiles: true, mode: "cut", paths: ["/tmp/a"], error: ""
    }), {
        available: true, own: false, hasFiles: true, mode: "cut", paths: ["/tmp/a"], error: ""
    });
    assert.equal(validateClipboardResult({
        available: true, own: false, hasFiles: true, mode: "copy", paths: []
    }), null);
    assert.equal(validateClipboardResult({
        available: true, own: false, hasFiles: true, mode: "bad", paths: ["/tmp/a"]
    }), null);
});

check("validates permissions update replies", () => {
    assert.deepEqual(validatePermissionsResult({
        path: "/home/clem/a.sh", permissions: "-rwxr-xr-x", mode: 0o755
    }), {
        path: "/home/clem/a.sh", permissions: "-rwxr-xr-x", mode: 0o755
    });
    assert.equal(validatePermissionsResult({
        path: "/home/clem/a.sh", permissions: "----------", mode: 0
    }).mode, 0);
    assert.equal(validatePermissionsResult({
        path: "/home/clem/a.sh", permissions: "x", mode: 0o4755
    }), null);
    assert.equal(validatePermissionsResult({ path: "", permissions: "x", mode: 0o644 }), null);
});

// What is in an archive, and a path that would leave it.
const packed = { path: "/a.zip", files: 1, size: 5, entries: [{ name: "a/b", kind: "text", size: 5 }] };
assert.deepEqual(validateArchiveResult(packed), Object.assign({ partial: false }, packed));
assert.equal(validateArchiveResult({ path: "/a.gz", files: 1, size: -1, entries: [{ name: "a", kind: "file", size: -1 }] }).entries[0].size, 0);
for (const bad of [{ name: "/etc/x", kind: "file", size: 1 }, { name: "", kind: "file", size: 1 }, { name: "a", kind: "file", size: "1" }, null])
    assert.equal(validateArchiveResult(Object.assign({}, packed, { entries: [bad] })), null);

// What fills a folder, and files that are there twice.
const filled = { path: "/a", size: 9, files: 2, folders: 1, unread: 0, apart: 0, count: 1,
    parts: [{ name: "b", kind: "dir", most: "video", size: 9, files: 2, count: 1, parts: [{ name: "c", kind: "video", size: 9, files: 1, count: 0 }] }],
    largest: [{ path: "/a/b/c", kind: "video", size: 9, modified: 5 }] };
const drawn = validateSpaceResult(filled);
assert.deepEqual(drawn.parts[0].parts, [{ name: "c", kind: "video", most: "", size: 9, files: 1, count: 0, parts: [] }]);
assert.deepEqual(drawn.largest, [{ path: "/a/b/c", name: "c", kind: "video", size: 9, modified: 5 }]);
for (const bad of [{ name: "../b" }, { name: "" }, { size: -1 }, { files: 1.5 }, { parts: [null] }])
    assert.equal(validateSpaceResult(Object.assign({}, filled, { parts: [Object.assign({}, filled.parts[0], bad)] })), null);
for (const bad of [{ path: "a" }, { size: "9" }, { largest: [{ path: "c", kind: "video", size: 9 }] }, { parts: null }])
    assert.equal(validateSpaceResult(Object.assign({}, filled, bad)), null);
const twice = { path: "/a", spare: 7, groups: [{ size: 7, files: [{ path: "/a/x", kind: "file", modified: 1 }, { path: "/a/y", kind: "file", modified: 2 }] }] };
assert.deepEqual(validateCopiesResult(twice).groups[0].files[1], { path: "/a/y", name: "y", kind: "file", size: 7, modified: 2 });
assert.equal(validateCopiesResult(Object.assign({}, twice, { groups: [{ size: 7, files: twice.groups[0].files.slice(1) }] })), null);
assert.equal(validateCopiesResult(Object.assign({}, twice, { spare: -1 })), null);
assert.deepEqual(validateAlikeResult({ groups: [["/a", "/b"]] }), { groups: [["/a", "/b"]] });
for (const bad of [null, {}, { groups: [["/a"]] }, { groups: [["/a", "b"]] }]) assert.equal(validateAlikeResult(bad), null);

// How far a long operation is.
const far = line => parseLine(JSON.stringify(Object.assign({ id: 0, event: "progress" }, line)));
assert.deepEqual(far({ request: 7, done: 3, total: 4 }), { id: 0, ok: true, event: "progress", request: 7, part: 0.75, done: 3, total: 4 });
assert.equal(far({ request: 7, done: 9, total: 4 }).part, 1);
for (const bad of [{ request: 7, done: 3, total: 0 }, { request: -1, done: 3, total: 4 }, { request: 7, done: 0.5, total: 4 }, {}]) assert.equal(far(bad), null);

// A repository: names stay inside it, and every file says how it differs.
const repo = { path: "/r/src", root: "/r", inside: "src", branch: "main", detached: false, upstream: true, ahead: 1, behind: 0,
    entries: [{ name: "src/a", from: "old", kind: "text", staged: "moved" }] };
assert.deepEqual(validateGitStatusResult(repo), Object.assign({}, repo, { partial: false,
    entries: [{ name: "src/a", from: "old", kind: "text", staged: "moved", work: "" }] }));
assert.equal(validateGitStatusResult({ path: "/x", root: "", inside: "", branch: "", ahead: 0, behind: 0, entries: [] }).root, "");
for (const bad of [{ name: "/etc/x", kind: "file", work: "new" }, { name: "a", kind: "file" }, { name: "a", kind: "file", work: "odd" }, null])
    assert.equal(validateGitStatusResult(Object.assign({}, repo, { entries: [bad] })), null);
assert.deepEqual(validateGitDiffResult({ name: "a", added: 1, lines: [{ sign: "@", old: 1, new: 1, pieces: [] }, { sign: "+", new: 1, pieces: ["kif"] }] }),
    { name: "a", added: 1, removed: 0, binary: false, partial: false,
        lines: [{ sign: "@", old: 1, now: 1, pieces: [] }, { sign: "+", old: 0, now: 1, pieces: ["kif"] }] });
for (const bad of [{ sign: "x", pieces: [] }, { sign: "+", pieces: [""] }, { sign: "+" }]) assert.equal(validateGitDiffResult({ name: "a", lines: [bad] }), null);
assert.deepEqual(validateGitDoneResult({}), { commit: "", programs: [], said: "" });
assert.equal(validateGitDoneResult({ programs: [1] }), null);
assert.deepEqual(parseLine('{"id":0,"event":"gitChanged"}'), { id: 0, ok: true, event: "gitChanged" });
