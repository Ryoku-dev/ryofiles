// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

import assert from "node:assert/strict";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const { runBatched } = require("./operations.js");

function fakeSend(state) {
    return function (item, cb) {
        state.active++;
        state.max = Math.max(state.max, state.active);
        state.seen.push(item);
        setTimeout(function () {
            state.active--;
            cb(item !== "bad", "code", item === "bad" ? "bad item" : "");
        }, 0);
    };
}

await new Promise(function (resolve) {
    const state = { active: 0, max: 0, seen: [] };
    runBatched(["a", "b", "c", "d", "e"], 2, fakeSend(state), null,
        function (ok, failed) {
            assert.equal(ok, true);
            assert.equal(failed, "");
            assert.equal(state.max, 2);
            assert.equal(state.seen.length, 5);
            resolve();
        });
});

await new Promise(function (resolve) {
    const state = { active: 0, max: 0, seen: [] };
    const errors = [];
    runBatched(["a", "bad", "c"], 2, fakeSend(state), function (text) {
        errors.push(text);
    }, function (ok, failed) {
        assert.equal(ok, false);
        assert.equal(failed, "bad item");
        assert.deepEqual(errors, ["bad item"]);
        assert.equal(state.max, 2);
        resolve();
    });
});

console.log("ok operations");
