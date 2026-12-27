// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

import QtQuick
import QtTest

// A TestCase that says why it fails. Quickshell has no test logger, so QtTest's own words
// go nowhere and a failing window test ended without a reason. It also says how long the
// window stood still at most: a long time means a busy computer or a blocked window.
TestCase {
    readonly property QtObject caseWhy: Timer {
        id: why
        property real stood: 0
        property real last: Date.now()
        property TestResult results: TestResult {}
        interval: 20
        repeat: true
        running: true
        onTriggered: {
            const now = Date.now();
            why.stood = Math.max(why.stood, now - why.last);
            why.last = now;
        }
        function say(what, line) {
            why.triggered();
            // shell.qml is the test after its three pragma lines
            const lines = new Error().stack.split("\n").map(at => /shell\.qml:(\d+)/.exec(at)).filter(m => m).map(m => m[1] - 3);
            if (!lines.length && line) lines.push(line - 3); // thrown, so its stack is gone
            console.warn("FAILED at line", lines.join(", called from "), "-", what, "- the window stood still for", why.stood, "ms at most");
        }
    }
    qtest_results: new Proxy(why.results, {
        get: (real, name) => typeof real[name] !== "function" ? real[name] : (...args) => {
            if (name === "fail") why.say(args[0], args[2]);
            if (name === "verify" && !args[0]) why.say(args[1]);
            if (name === "compare" && !args[0]) why.say(args[1] + " (is " + args[2] + ", should be " + args[3] + ")");
            return real[name](...args);
        },
        set: (real, name, value) => { real[name] = value; return true; }
    })
}
