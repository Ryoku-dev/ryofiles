// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

import assert from "node:assert/strict";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const { parseEnvelope, validateCheckResult, validateStatusResult, isPermanent, shortSha } = require("./update.js");

function check(name, fn) {
    fn();
    console.log(`ok ${name}`);
}

check("parses a successful envelope", () => {
    const envelope = parseEnvelope('{"ok":true,"result":{"update":true,"current":"a","remote":"b"}}');
    assert.equal(envelope.ok, true);
    assert.deepEqual(validateCheckResult(envelope.result), { update: true, current: "a", remote: "b" });
});

check("parses a failure envelope", () => {
    const envelope = parseEnvelope('{"ok":false,"code":"dirty_tree","error":"working tree is not clean"}');
    assert.equal(envelope.ok, false);
    assert.equal(envelope.code, "dirty_tree");
});

check("rejects malformed envelopes", () => {
    for (const line of ["", "not json", "{}", '{"ok":"yes"}', '{"ok":false}', '{"ok":false,"code":""}', "[]"])
        assert.equal(parseEnvelope(line), null, line);
});

check("rejects malformed check results", () => {
    assert.equal(validateCheckResult(null), null);
    assert.equal(validateCheckResult({ update: "yes", current: "a", remote: "b" }), null);
    assert.equal(validateCheckResult({ update: true, current: 1, remote: "b" }), null);
    assert.equal(validateCheckResult({ update: true, current: "a" }), null);
});

check("validates status states and defaults", () => {
    const status = validateStatusResult({ state: "failed", code: "build_failed" });
    assert.deepEqual(status, { state: "failed", from: "", to: "", code: "build_failed", error: "" });
    assert.equal(validateStatusResult({ state: "exploded" }), null);
    assert.equal(validateStatusResult({}), null);
    assert.equal(validateStatusResult(null), null);
});

check("classifies permanent codes", () => {
    assert.equal(isPermanent("nixos"), true);
    assert.equal(isPermanent("remote_not_https"), true);
    assert.equal(isPermanent("helper_missing"), true);
    assert.equal(isPermanent("dirty_tree"), false);
    assert.equal(isPermanent("network"), false);
    assert.equal(isPermanent(""), false);
});

check("shortens shas safely", () => {
    assert.equal(shortSha("851068eb2a080324a863309bc24fd36c90aca22e"), "851068e");
    assert.equal(shortSha("short"), "");
    assert.equal(shortSha(null), "");
});
