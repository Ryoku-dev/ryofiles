// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

import assert from "node:assert/strict";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const { parseEnvelope, validateCheckResult, validateStatusResult, isPermanent, reloads } = require("./update.js");

function check(name, fn) {
    fn();
    console.log(`ok ${name}`);
}

check("parses a successful envelope", () => {
    const envelope = parseEnvelope('{"ok":true,"result":{"update":true,"current":"0.13.0","remote":"0.14.0"}}');
    assert.equal(envelope.ok, true);
    assert.deepEqual(validateCheckResult(envelope.result), { update: true, current: "0.13.0", remote: "0.14.0" });
});

check("parses a failure envelope", () => {
    const envelope = parseEnvelope('{"ok":false,"code":"source_build","error":"not an installed release tree"}');
    assert.equal(envelope.ok, false);
    assert.equal(envelope.code, "source_build");
});

check("rejects malformed envelopes", () => {
    for (const line of ["", "not json", "{}", '{"ok":"yes"}', '{"ok":false}', '{"ok":false,"code":""}', "[]"])
        assert.equal(parseEnvelope(line), null, line);
});

check("rejects malformed check results", () => {
    assert.equal(validateCheckResult(null), null);
    assert.equal(validateCheckResult({ update: "yes", current: "0.13.0", remote: "0.14.0" }), null);
    assert.equal(validateCheckResult({ update: true, current: 1, remote: "0.14.0" }), null);
    assert.equal(validateCheckResult({ update: true, current: "0.13.0" }), null);
});

check("validates status states and defaults", () => {
    const status = validateStatusResult({ state: "failed", code: "checksum" });
    assert.deepEqual(status, { state: "failed", from: "", to: "", code: "checksum", error: "" });
    assert.equal(validateStatusResult({ state: "exploded" }), null);
    assert.equal(validateStatusResult({}), null);
    assert.equal(validateStatusResult(null), null);
});

check("classifies permanent codes", () => {
    assert.equal(isPermanent("nixos"), true);
    assert.equal(isPermanent("source_build"), true);
    assert.equal(isPermanent("not_writable"), true);
    assert.equal(isPermanent("system_install"), true);
    assert.equal(isPermanent("helper_missing"), true);
    assert.equal(isPermanent("network"), false);
    assert.equal(isPermanent("checksum"), false);
    assert.equal(isPermanent(""), false);
});

check("a package never reloads under an open window", () => {
    const home = "/home/a/.config";
    for (const dir of ["/usr/share/ryofiles/quickshell", "/nix/store/x-ryofiles/share/quickshell", home + "/quickshell/ryofiles"])
        assert.equal(reloads(dir, home), false, dir);
    for (const dir of ["/home/a/.local/share/ryofiles/quickshell", "/home/a/dev/ryofiles/quickshell"])
        assert.equal(reloads(dir, home), true, dir);
});
