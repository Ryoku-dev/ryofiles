// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

import assert from "node:assert/strict";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const Properties = require("./properties.js");

function labels(sections) {
    return sections.map(section => section.title);
}

{
    const paths = ["/home/clem/notes.txt"];
    const stats = [{
        path: "/home/clem/notes.txt", kind: "file", size: 12, modified: 100,
        owner: "clem", group: "clem", permissions: "-rw-r--r--"
    }];
    const result = Properties.summarize(paths, stats);
    assert.equal(result.kind, "item");
    assert.equal(result.title, "notes.txt");
    assert.equal(result.hero.note, "on disk");
    assert.deepEqual(labels(result.sections), ["Identity", "Ownership"]);
    assert.equal(result.sections[0].rows[0].label, "Location");
    assert.equal(result.sections[0].rows[0].value, "/home/clem");
    assert.equal(result.sections[0].rows[2].kind, "date");
}

{
    const paths = ["/home/clem/Documents"];
    const stats = [{
        path: "/home/clem/Documents", kind: "dir", size: 94456, modified: 200,
        owner: "clem", group: "clem", permissions: "drwxr-xr-x",
        files: 3, folders: 5, recursiveFiles: 42, recursiveFolders: 7
    }];
    const result = Properties.summarize(paths, stats);
    assert.equal(result.kind, "folder");
    assert.equal(result.hero.note, "recursive");
    assert.deepEqual(labels(result.sections), ["Identity", "Ownership", "Contents"]);
    const contents = result.sections[2].rows;
    assert.deepEqual(contents.map(r => r.label),
        ["Files inside (all levels)", "Folders inside (all levels)"]);
    assert.equal(contents[0].value, 42);
    assert.equal(contents[1].value, 7);
}

{
    const paths = ["/home/clem/a.txt", "/home/clem/Documents/b.txt", "/home/clem/Pictures/c.png"];
    const stats = [
        { path: paths[0], kind: "file", size: 10, owner: "clem", group: "clem", permissions: "-rw-r--r--" },
        { path: "/home/clem/Documents", kind: "dir", size: 40, owner: "root", group: "root", permissions: "drwxr-xr-x", recursiveFiles: 12, recursiveFolders: 3 },
        { path: paths[2], kind: "file", size: 30, owner: "root", group: "root", permissions: "-rw-r--r--" }
    ];
    const result = Properties.summarize(paths, stats);
    assert.equal(result.kind, "group");
    assert.equal(result.hero.value, 80);
    assert.deepEqual(labels(result.sections),
        ["Identity", "Selection", "Ownership", "Contents"]);
    assert.equal(result.sections[0].rows[0].label, "Shared parent");
    assert.equal(result.sections[1].rows[0].value, 2);
    assert.equal(result.sections[1].rows[1].value, 1);
    assert.equal(result.sections[3].rows[0].value, "12 · 3");
    assert.equal(result.sections[2].rows[0].value, "Mixed");
}

{
    const paths = ["/home/clem/shortcut"];
    const stats = [{
        path: "/home/clem/shortcut", kind: "link", size: 9, modified: 300,
        owner: "clem", group: "clem", permissions: "lrwxrwxrwx",
        target: "/home/clem/notes.txt", targetKind: "file"
    }];
    const result = Properties.summarize(paths, stats);
    assert.equal(result.kind, "item");
    assert.equal(result.hero.note, "on disk");
    const rows = result.sections[0].rows;
    assert.deepEqual(rows.map(r => r.label), ["Location", "Type", "Target", "Modified"]);
    assert.equal(rows[2].value, "/home/clem/notes.txt");
    assert.equal(rows[2].kind, "mono");
}

{
    const stats = [
        { path: "/home/clem/a.txt", kind: "file", size: 10 },
        { path: "/home/clem/shortcut", kind: "link", size: 4, target: "/home/clem/a.txt" }
    ];
    const result = Properties.summarize(["/home/clem/a.txt", "/home/clem/shortcut"], stats);
    assert.equal(result.sections[1].rows[0].value, 2);
    assert.equal(result.sections[1].rows[1].value, 0);
}

{
    const stats = [
        { path: "/home/clem/Documents", kind: "dir", size: 276, files: 3, folders: 5 },
        { path: "/home/clem/a.txt", kind: "file", size: 10 }
    ];
    const sizes = [
        { path: "/home/clem/Documents", size: 94456, files: 42, folders: 7 },
        { path: "/home/clem/a.txt", size: 10 }
    ];
    const merged = Properties.mergeSizes(stats, sizes);
    assert.equal(merged[0].size, 94456);
    assert.equal(merged[0].files, 3);
    assert.equal(merged[0].folders, 5);
    assert.equal(merged[0].recursiveFiles, 42);
    assert.equal(merged[0].recursiveFolders, 7);
    assert.equal(stats[0].size, 276);
}

{
    assert.equal(Properties.dirname("/home/clem/a.txt"), "/home/clem");
    assert.equal(Properties.sharedParent(["/home/clem/a", "/home/clem/b/c"]), "/home/clem");
    assert.equal(Properties.summarize([], []).kind, "none");
}

{
    const single = Properties.summarize(["/home/clem/a.sh"], [{
        path: "/home/clem/a.sh", kind: "file", size: 10, modified: 100,
        owner: "clem", group: "clem", permissions: "-rw-r--r--", mode: 0o644
    }]);
    assert.equal(single.permissions.editable, true);
    assert.equal(single.permissions.mode, 0o644);
    assert.equal(single.permissions.octal, "0644");
    assert.equal(Properties.hasPermBit(single.permissions.mode, 0o400), true);
    assert.equal(Properties.hasPermBit(single.permissions.mode, 0o100), false);
    assert.equal(Properties.togglePermBit(0o644, 0o100), 0o744);

    const updated = Properties.applyPermissionUpdate(single, 0o744, "-rwxr--r--");
    assert.equal(updated.permissions.mode, 0o744);
    assert.equal(updated.permissions.octal, "0744");
    assert.equal(updated.sections[1].rows[2].value, "-rwxr--r--");

    const link = Properties.summarize(["/home/clem/link"], [{
        path: "/home/clem/link", kind: "link", size: 4, permissions: "lrwxrwxrwx", mode: 0o777
    }]);
    assert.equal(link.permissions.editable, false);
    assert.equal(link.permissions.reason, "link");

    const trashed = Properties.summarize(["/home/clem/.local/share/Trash/files/a"], [{
        path: "/home/clem/.local/share/Trash/files/a", kind: "file", size: 4,
        permissions: "-rw-r--r--", mode: 0o644
    }], { atTrash: true, originalPath: "/home/clem/Documents/a" });
    assert.equal(trashed.permissions.editable, false);
    assert.equal(trashed.permissions.reason, "trash");
    assert.deepEqual(trashed.sections[0].rows.map(r => r.label),
        ["Location", "Type", "Original location", "Modified"]);
    assert.equal(trashed.sections[0].rows[2].value, "/home/clem/Documents/a");

    const mixed = Properties.summarize(["/a", "/b"], [
        { path: "/a", kind: "file", size: 1, permissions: "-rw-r--r--", mode: 0o644 },
        { path: "/b", kind: "file", size: 1, permissions: "-rwxr-xr-x", mode: 0o755 }
    ]);
    assert.equal(mixed.permissions.editable, false);
    assert.equal(mixed.permissions.reason, "mixed");

    const uniform = Properties.summarize(["/a", "/b"], [
        { path: "/a", kind: "file", size: 1, permissions: "-rw-r--r--", mode: 0o644 },
        { path: "/b", kind: "file", size: 1, permissions: "-rw-r--r--", mode: 0o644 }
    ]);
    assert.equal(uniform.permissions.editable, true);
    assert.equal(uniform.permissions.mode, 0o644);
}

console.log("ok properties");
