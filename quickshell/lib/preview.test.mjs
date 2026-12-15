// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

import assert from "node:assert/strict";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const { formatDuration, formatDimensions, formatExifDate, cameraName, mediaRows } = require("./preview.js");

assert.equal(formatDuration(0), "");
assert.equal(formatDuration(-2), "");
assert.equal(formatDuration("x"), "");
assert.equal(formatDuration(0.2), "0:00");
assert.equal(formatDuration(5), "0:05");
assert.equal(formatDuration(65), "1:05");
assert.equal(formatDuration(3661), "1:01:01");
assert.equal(formatDuration(7200), "2:00:00");

assert.equal(formatDimensions(0, 10), "");
assert.equal(formatDimensions(1920, 1080), "1920 × 1080");
assert.equal(formatDimensions(40.4, 30.6), "40 × 31");

assert.equal(formatExifDate("2026:01:02 03:04:05"), "2026-01-02 03:04");
assert.equal(formatExifDate("2026:01:02 03:04"), "2026-01-02 03:04");
assert.equal(formatExifDate("0000:00:00 00:00:00"), "");
assert.equal(formatExifDate("not a date"), "");
assert.equal(formatExifDate(""), "");

assert.equal(cameraName({ make: "Canon", model: "EOS R5" }), "Canon EOS R5");
assert.equal(cameraName({ make: "Canon", model: "Canon EOS R5" }), "Canon EOS R5");
assert.equal(cameraName({ make: "", model: "EOS R5" }), "EOS R5");
assert.equal(cameraName({ make: "Canon", model: "" }), "Canon");
assert.equal(cameraName(null), "");

assert.deepEqual(mediaRows(null), []);
assert.deepEqual(mediaRows({ width: 40, height: 30, duration: 0, exif: {} }), [
    { label: "Dimensions", value: "40 × 30", kind: "mono" }
]);
assert.deepEqual(mediaRows({
    width: 1920, height: 1080, duration: 65.4,
    exif: { make: "Canon", model: "EOS R5", date: "2026:01:02 03:04:05", orientation: 6 }
}), [
    { label: "Dimensions", value: "1920 × 1080", kind: "mono" },
    { label: "Duration", value: "1:05", kind: "mono" },
    { label: "Camera", value: "Canon EOS R5", kind: "text" },
    { label: "Taken", value: "2026-01-02 03:04", kind: "mono" }
]);
assert.deepEqual(mediaRows({ width: 0, height: 0, duration: 1, exif: {} }), [
    { label: "Duration", value: "0:01", kind: "mono" }
]);

console.log("ok preview");
