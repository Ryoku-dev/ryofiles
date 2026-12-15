// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

import assert from "node:assert/strict";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const { parseLine, validateListResult, validateStatResult, validateFolderSizeResult, validateStartPathResult, validateCancelResult, validateThumbnailResult, validateDevicesResult, validateClipboardStateResult, validateClipboardResult, kinds, validatorFor, requestFits, maxRequestCodeUnits, isStaleListing, trashLocation } = require("./protocol.js");

function check(name, fn) {
    fn();
    console.log(`ok ${name}`);
}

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
    const reply = parseLine('{"id":3,"ok":true,"source":"/home/clem/file.txt","crossDevice":true,"result":"/home/clem/Notes/file.txt"}');
    assert.equal(reply.id, 3);
    assert.equal(reply.ok, true);
    assert.equal(reply.source, "/home/clem/file.txt");
    assert.equal(reply.crossDevice, true);
    assert.equal(reply.result, "/home/clem/Notes/file.txt");
});

check("validates entries", () => {
    const list = validateListResult({
        path: "/home/clem",
        entries: [
            { name: "Notes", path: "/home/clem/Notes", kind: "dir" },
            { name: "shortcut", path: "/home/clem/shortcut", kind: "link", linkKind: "dir" }
        ]
    });
    assert.equal(list.entries.length, 2);
    assert.equal(list.entries[0].name, "Notes");
    assert.equal(list.entries[0].linkKind, "");
    assert.equal(list.entries[1].kind, "link");
    assert.equal(list.entries[1].linkKind, "dir");
});

check("rejects malformed entries", () => {
    for (const result of [null, {}, { entries: {} }, { entries: [{ name: "x" }] }]) {
        assert.equal(validateListResult(result), null);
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
            files: 3, folders: 2
        }]
    });
    assert.deepEqual(stats.stats[0], {
        path: "/home/clem/notes", kind: "dir", size: 4096, modified: 1700000000,
        owner: "clem", group: "clem", permissions: "drwxr-xr-x",
        files: 3, folders: 2, target: "", targetKind: "", error: ""
    });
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
    assert.equal(validateStartPathResult({ path: "" }), null);
    assert.equal(validateStartPathResult(null), null);
    assert.equal(validateStartPathResult({}), null);
});

check("validates cancel results", () => {
    assert.deepEqual(validateCancelResult({ stopped: true }), { stopped: true });
    assert.deepEqual(validateCancelResult({ stopped: false }), { stopped: false });
    assert.equal(validateCancelResult({}), null);
});

check("validates thumbnail results", () => {
    const thumb = validateThumbnailResult({ path: "/home/clem/clip.mp4", file: "/home/clem/.cache/ryofiles/thumbnails/ab.png" });
    assert.equal(thumb.file.endsWith(".png"), true);
    assert.equal(validateThumbnailResult({ path: "x" }), null);
    assert.equal(validateThumbnailResult({ path: "x", file: "" }), null);
    assert.equal(validateThumbnailResult({ path: "x", file: "/tmp/bad.jpg" }), null);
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
        size: "931.5G", device: "/dev/sda1"
    });
    assert.deepEqual(validateDevicesResult({ devices: [] }), []);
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

check("every declared reply kind maps to a validator", () => {
    const validators = {
        listDir: validateListResult,
        listTrash: validateListResult,
        stat: validateStatResult,
        folderSize: validateFolderSizeResult,
        startPath: validateStartPathResult,
        cancel: validateCancelResult,
        thumbnail: validateThumbnailResult,
        devices: validateDevicesResult,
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
    assert.equal(maxRequestCodeUnits, 16000);
    assert.equal(requestFits("x".repeat(16000)), true);
    assert.equal(requestFits("x".repeat(16001)), false);
    assert.equal(requestFits(null), false);
});

check("accepts only the reserved protocol notice at id zero", () => {
    const notice = parseLine('{"id":0,"ok":false,"code":"request_too_large","error":"request too large"}');
    assert.equal(notice.id, 0);
    assert.equal(notice.code, "request_too_large");
    assert.equal(parseLine('{"id":0,"ok":false,"code":"read_failed","error":"nope"}'), null);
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
