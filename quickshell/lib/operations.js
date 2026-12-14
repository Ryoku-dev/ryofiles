// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Run many backend operations without flooding the request queue. Send is
// injected so the limit and completion rules can be tested with Node.
function runBatched(items, limit, send, onError, done) {
    if (!Array.isArray(items) || !items.length) return;
    const cap = limit > 0 ? limit : 1;
    let next = 0;
    let active = 0;
    let failed = "";

    function pump() {
        while (active < cap && next < items.length) {
            const item = items[next++];
            active++;
            send(item, function (ok, code, message) {
                active--;
                if (!ok) {
                    const text = message || "Operation failed";
                    if (!failed) failed = text;
                    if (onError) onError(text);
                }
                if (next < items.length)
                    pump();
                else if (active === 0)
                    done(!failed, failed);
            });
        }
    }

    pump();
}

if (typeof module !== "undefined" && module.exports) {
    module.exports = { runBatched: runBatched };
}
