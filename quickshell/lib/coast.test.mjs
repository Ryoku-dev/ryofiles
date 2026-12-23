// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

import assert from "node:assert/strict";
import { createRequire } from "node:module";
const Coast = createRequire(import.meta.url)("./coast.js");

// what Qt's Wayland plugin sends for 3.4 px of finger: 3 px, and 41 of angle
assert.ok(Math.abs(Coast.distance(-3, -41) - Coast.gain * 41 / 12) < 1e-9);
assert.equal(Coast.distance(-3, 0), Coast.gain * 3, "a device that tells pixels only");
assert.equal(Coast.distance(0, 120), 0, "a notch of a wheel is not a touchpad's");
assert.ok(Coast.distance(0, 5) < 0, "the slowest move still counts");

const swipe = (by, count, step = 8) => Array.from({ length: count }, (_, i) => ({ at: i * step, by }));
assert.equal(Coast.speed(swipe(8, 20), 19 * 8), 1000);
assert.equal(Coast.speed(swipe(8, 20), 19 * 8 + 200), 0, "fingers that rested let go of nothing");
assert.equal(Coast.speed([], 0), 0);
assert.equal(Coast.speed([{ at: 0, by: 40 }], 1), 0);
assert.ok(Coast.speed(swipe(-500, 9), 64) >= -16000);

assert.equal(Coast.add(1000, 500), 1500);
assert.equal(Coast.add(-1000, 500), -1000);
assert.equal(Coast.add(100, 5000), 100, "a small move brakes");

// it goes the same way at any frame rate
let at = 0, speed = 2000;
for (let i = 0; i < 1000; i++) { at += Coast.way(speed, 0.005); speed = Coast.slower(speed, 0.005); }
assert.ok(Math.abs(at - 2000 / Coast.friction) < 0.01 && Math.abs(speed) < 0.01);
