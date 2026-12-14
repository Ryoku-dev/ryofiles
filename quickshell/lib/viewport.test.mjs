// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

import assert from "node:assert/strict";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const Viewport = require("./viewport.js");

const view = { contentY: 1000, height: 500 };

// A row inside the band is both near and on screen.
assert.equal(Viewport.nearViewport(view, 1200, 100), true);
assert.equal(Viewport.onScreen(view, 1200, 100), true);

// One delegate height below the band is near but not on screen.
assert.equal(Viewport.nearViewport(view, 1600, 100), true);
assert.equal(Viewport.onScreen(view, 1600, 100), false);

// Two heights below is neither.
assert.equal(Viewport.nearViewport(view, 1701, 100), false);

// Above the band mirrors it.
assert.equal(Viewport.nearViewport(view, 800, 100), true);
assert.equal(Viewport.onScreen(view, 800, 100), false);
assert.equal(Viewport.nearViewport(view, 799, 100), false);

// Without a view the delegate counts as visible.
assert.equal(Viewport.nearViewport(null, 0, 100), true);
assert.equal(Viewport.onScreen(undefined, 0, 100), true);

console.log("ok viewport");
