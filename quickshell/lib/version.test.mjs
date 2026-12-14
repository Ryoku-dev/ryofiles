// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// The repo root VERSION file is the single version source. Config.qml is the
// only copy the app can read, so this guard fails when the two drift apart.
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const here = dirname(fileURLToPath(import.meta.url));
const root = join(here, "..", "..");

const version = readFileSync(join(root, "VERSION"), "utf8").trim();
assert.match(version, /^\d+\.\d+\.\d+$/, "VERSION holds a plain semantic version");

const config = readFileSync(join(root, "quickshell", "Singletons", "Config.qml"), "utf8");
const declared = config.match(/readonly property string version: "([^"]+)"/);
assert.ok(declared, "Config.qml declares the app version");
assert.equal(declared[1], version, "Config.qml reports the VERSION file");

console.log("ok version");
