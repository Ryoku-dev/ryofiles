// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

import assert from "node:assert/strict";
import { createRequire } from "node:module";

const { hasBar } = createRequire(import.meta.url)("./corner.js");
const umbriel = on => ({ desktop: { appearance: { titleBars: on } } });
const hyprland = bars => ({ wm: { hyprland: { plugins: { hyprbars: bars } } } });

assert.equal(hasBar("umbriel", umbriel(true)), true);
assert.equal(hasBar("umbriel", umbriel(false)), false);
assert.equal(hasBar("hyprland", hyprland({ enabled: true, buttons: true })), true);
assert.equal(hasBar("hyprland", hyprland({ enabled: true })), true);
// a bar without buttons has no X
assert.equal(hasBar("hyprland", hyprland({ enabled: true, buttons: false })), false);
assert.equal(hasBar("hyprland", hyprland({ enabled: false, buttons: true })), false);
// the switch of one desktop says nothing about another
assert.equal(hasBar("hyprland", umbriel(true)), false);
assert.equal(hasBar("", { ...umbriel(true), ...hyprland({ enabled: true }) }), false);
for (const odd of [null, undefined, 3, "x", [], { wm: null }, { desktop: { appearance: null } }]) {
    assert.equal(hasBar("umbriel", odd), false);
    assert.equal(hasBar("hyprland", odd), false);
}
console.log("ok one X on the window");
