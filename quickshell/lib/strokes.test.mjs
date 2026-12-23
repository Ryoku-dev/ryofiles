// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only
import assert from "node:assert";
import { createRequire } from "node:module";
const { signs, sign } = createRequire(import.meta.url)("./strokes.js");
for (const [name, path] of Object.entries(signs)) assert.match(path, /^M[\dMmLlHhVvAaCcSsZz .,-]+$/, name);
assert.equal(sign("constructor"), "");
assert.notEqual(sign("home"), "");
