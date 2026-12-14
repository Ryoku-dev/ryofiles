// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

import assert from "node:assert/strict";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const { fileUrl } = require("./urls.js");

assert.equal(fileUrl("/home/clem/photo.png"), "file:///home/clem/photo.png");
assert.equal(fileUrl("/home/clem/My Photos/a#1.png"), "file:///home/clem/My%20Photos/a%231.png");
assert.equal(fileUrl("relative/file.png"), "file:///relative/file.png");
assert.equal(fileUrl(""), "");
console.log("ok urls");
