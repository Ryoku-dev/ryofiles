// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

import assert from "node:assert/strict";
import { createRequire } from "node:module";
const shelf = createRequire(import.meta.url)("./shelf.js");

// a folder takes what lies in it, in either order; a like name is another thing
let put = shelf.put([], ["/a/b.txt", "/a/bc", "/c d"]);
assert.deepEqual(put, { list: ["/a/b.txt", "/a/bc", "/c d"], added: 3, left: 0 });
assert.deepEqual(shelf.put(put.list, ["/a/bc/x", "/c d", "/a/b"]), { list: [...put.list, "/a/b"], added: 1, left: 0 });
assert.deepEqual(shelf.put(put.list, ["/a"]).list, ["/c d", "/a"]);

// it is never more than it can hold
const full = Array.from({ length: shelf.most }, (_, i) => "/f" + i);
assert.deepEqual([shelf.put(full, ["/x", "/f1"]).added, shelf.put(full, ["/x", "/f1"]).left], [0, 1]);

assert.deepEqual(shelf.take(["/a/b", "/a/bc", "/a/b/c", "/d"], ["/a/b", "/x"]), ["/a/bc", "/d"]);
assert.deepEqual(shelf.follow(["/a/b", "/a/bc", "/a/b/c"], [{ from: "/a/b", to: "/a/z" }]), ["/a/z", "/a/bc", "/a/z/c"]);
assert.deepEqual(shelf.follow(["/1", "/2"], [{ from: "/1", to: "/2" }, { from: "/2", to: "/3" }]), ["/2", "/3"]);

const rows = shelf.rows(["/a/b.txt", "/c", "/gone", "/unasked"], [
    { path: "/c", kind: "dir", size: 4096, modified: 2 }, { path: "/a/b.txt", kind: "file", type: "text", size: 5, modified: 1 }, { path: "/gone", error: "x" }]);
assert.deepEqual(rows.map(row => [row.name, row.folder, row.kind, row.size, row.missing].join()),
    ["b.txt,/a,text,5,false", "c,/,dir,0,false", "gone,/,file,0,true", "unasked,/,file,0,false"]);
