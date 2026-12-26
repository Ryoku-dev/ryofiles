// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

import assert from "node:assert/strict";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const Places = require("./places.js");

{
    assert.deepEqual(Places.parse("[]"), []);
    assert.deepEqual(Places.parse("not json"), []);
    assert.deepEqual(Places.parse("{}"), []);
    assert.deepEqual(Places.parse('["/a","/a","relative","/b"]'), ["/a", "/b"]);
    assert.deepEqual(Places.parse('["/a","/b\\u0000c"]'), ["/a"]);
    assert.deepEqual(Places.parse('["/a",3,null]'), ["/a"]);
}

{
    const list = ["/home"];
    assert.deepEqual(Places.add(list, "/work"), ["/home", "/work"]);
    assert.deepEqual(Places.add(list, "/home"), ["/home"]);
    assert.deepEqual(Places.add(list, "relative"), ["/home"]);
    assert.deepEqual(Places.add(list, ""), ["/home"]);
    assert.deepEqual(Places.add(list, "~/Pictures"), ["/home"]);
    assert.deepEqual(list, ["/home"], "add never mutates its input");
}

{
    assert.deepEqual(Places.remove(["/a", "/b", "/a"], "/a"), ["/b"]);
    assert.deepEqual(Places.remove(["/a"], "/b"), ["/a"]);
}

{
    assert.equal(Places.label("/home/clem/Pictures"), "Pictures");
    assert.equal(Places.label("/home/clem/Pictures/"), "Pictures");
    assert.equal(Places.label("/"), "/");
    assert.equal(Places.label(""), "/");
}

{
    const list = ["/a", "/b"];
    assert.deepEqual(Places.parse(Places.serialize(list)), list);
}

{
    assert.equal(Places.mark("/home/clem", "/home/clem"), "home");
    assert.equal(Places.mark("/home/clem/Pictures", "/home/clem"), "image");
    for (const path of ["/home/clem/a/Pictures", "/home/clem/constructor", "/Pictures"]) assert.equal(Places.mark(path, "/home/clem"), "");
    // under the names of another language, and outside of Home
    const folders = { Downloads: "/home/clem/Descargas", Pictures: "/mnt/big/Fotos" };
    assert.deepEqual(["/home/clem/Descargas", "/mnt/big/Fotos", "/home/clem/Music", "/home/clem/Fotos"].map(path => Places.mark(path, "/home/clem", folders)), ["download", "image", "music_note", ""]);
}

{
    const home = "/home/clem";
    assert.deepEqual(Places.typed("Code/shop", home + "/Music", home), [home + "/Music/Code/shop", home + "/Code/shop", "/Code/shop"]);
    assert.deepEqual(Places.typed("/Code/shop", home, home), ["/Code/shop", home + "/Code/shop"]);
    assert.deepEqual(Places.typed("~/Code/", "/x", home), [home + "/Code"]);
    assert.deepEqual(Places.typed("../", home + "/Music", home)[0], home);
    assert.deepEqual(Places.typed("/", home, home)[0], "/");
}

console.log("ok places");
