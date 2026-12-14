// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Pure parsing and validation of the updater helper's envelopes. No Qt and
// no process here, so the same rules run under Node. The grammar mirrors the
// backend's envelope; the window maps the codes to sentences, so nothing
// here builds user-facing text.

function parseEnvelope(line) {
    if (typeof line !== "string" || line.length === 0) return null;
    var value;
    try {
        value = JSON.parse(line);
    } catch (error) {
        return null;
    }
    if (!value || typeof value !== "object") return null;
    if (value.ok !== true && value.ok !== false) return null;
    if (value.ok !== true && (typeof value.code !== "string" || value.code === "")) return null;
    return {
        ok: value.ok === true,
        code: typeof value.code === "string" ? value.code : "",
        error: typeof value.error === "string" ? value.error : "",
        result: value.result === undefined ? null : value.result
    };
}

// One poll answer: whether the remote has a commit this checkout lacks.
function validateCheckResult(result) {
    if (!result || typeof result.update !== "boolean"
        || typeof result.current !== "string" || typeof result.remote !== "string") return null;
    return { update: result.update, current: result.current, remote: result.remote };
}

var knownStates = { none: true, staged: true, done: true, failed: true };

// One step of the detached apply run, read back from its state file.
function validateStatusResult(result) {
    if (!result || typeof result.state !== "string" || knownStates[result.state] !== true) return null;
    return {
        state: result.state,
        from: typeof result.from === "string" ? result.from : "",
        to: typeof result.to === "string" ? result.to : "",
        code: typeof result.code === "string" ? result.code : "",
        error: typeof result.error === "string" ? result.error : ""
    };
}

// Codes that mean the channel itself cannot work here, so polling stops
// instead of failing once a minute forever.
var permanentCodes = {
    nixos: true,
    no_runtime_dir: true,
    remote_not_https: true,
    no_origin: true,
    helper_missing: true
};

function isPermanent(code) {
    return permanentCodes[code] === true;
}

// Notices show a short sha; the full value stays in the log.
function shortSha(sha) {
    return typeof sha === "string" && sha.length >= 7 ? sha.slice(0, 7) : "";
}

if (typeof module !== "undefined" && module.exports) {
    module.exports = {
        parseEnvelope: parseEnvelope,
        validateCheckResult: validateCheckResult,
        validateStatusResult: validateStatusResult,
        isPermanent: isPermanent,
        shortSha: shortSha
    };
}
