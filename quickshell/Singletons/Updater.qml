// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

pragma Singleton
import QtQuick
import Quickshell
import Quickshell.Io
import "../lib/update.js" as Update

// The auto-update bridge. All network and file work happens in the separate
// updater helper, so the backend keeps its no-network rule. Check and
// status are tracked children; apply is launched detached, because the tree
// swap it performs makes the shell reload this very file and a tracked child
// would be killed mid-update. The detached run reports through its state
// file, which whichever frontend instance survives reads back on startup and
// while polling.
Singleton {
    id: updater

    // A newer release exists. The owner decides when to apply, so an update
    // never interrupts a running operation.
    signal updateReady(string version)
    // One apply finished: state is done or failed and code names the cause.
    signal settled(string state, string code, string to)
    // The channel cannot work here (NixOS, a source checkout, a system copy,
    // a missing helper). Polling stops for this session.
    signal unavailable(string code)

    // A release install runs the helper beside the quickshell directory.
    readonly property string binary: Quickshell.shellDir.endsWith("/quickshell")
        ? Quickshell.shellDir + "/../updater/ryofiles-updater"
        : "ryofiles-updater"
    readonly property bool optedOut: Quickshell.env("RYOFILES_AUTOUPDATE") === "0"
    readonly property bool applying: _applying
    readonly property bool checking: checkProc.running
    readonly property bool hasError: lastCheckState === "error" || lastCheckState === "apply_failed"
    readonly property bool canRetryApply: lastCheckState === "apply_failed" && !Update.isPermanent(lastCheckCode)
    property bool autoUpdateEnabled: true
    property bool updateAvailable: false
    property string remoteVersion: ""
    property string lastCheckState: optedOut ? "opted_out" : ""
    property string lastCheckCode: ""

    property bool _applying: false
    property bool _stopped: false
    property int _helperFailures: 0
    property int _cooldownUntil: 0

    // GitHub's anonymous API allows 60 requests an hour per address. Two
    // polls an hour leave plenty of headroom and still notice a release
    // within half an hour, which is fast enough for a desktop app.
    Timer {
        id: poll
        interval: 1800000
        repeat: true
        running: !updater.optedOut && updater.autoUpdateEnabled && !updater._stopped
        triggeredOnStart: true
        onTriggered: updater._runCheck()
    }

    Timer {
        id: statusPoll
        interval: 2000
        repeat: true
        running: updater._applying
        onTriggered: updater._runStatus()
    }

    // A helper whose binary is missing never fires started or exited (probed
    // against Quickshell 0.3.2: only a warning is logged), so the watchdog,
    // not the exit handler, is what notices a helper that never answers.
    Timer {
        id: checkWatchdog
        interval: 15000
        repeat: false
        onTriggered: {
            if (updater._checkAnswered) return;
            checkProc.running = false;
            updater._helperFailed();
        }
    }

    // A detached apply that never reports must not leave the UI waiting
    // forever; ten minutes is generous for a 256 MB download on a slow line.
    Timer {
        id: applyTimeout
        interval: 600000
        repeat: false
        running: updater._applying
        onTriggered: {
            updater._recordApplyFailure("apply_timeout");
            // Drop a stale staged record so the next launch does not wait on
            // a helper that is already gone.
            ackProc.running = true;
            updater.settled("failed", "apply_timeout", "");
        }
    }

    // Let the window show its "Updated to ..." notice before the shell
    // reloads the new QML over it.
    Timer {
        id: reloadTimer
        interval: 1500
        repeat: false
        onTriggered: Quickshell.reload(true)
    }

    property int _checkConsumed: 0
    property bool _checkAnswered: false
    property int _statusConsumed: 0

    Process {
        id: checkProc
        command: [updater.binary, "check"]
        stdout: StdioCollector {
            waitForEnd: false
            onTextChanged: updater._readCheck(this.text)
        }
        onStarted: {
            updater._checkConsumed = 0;
            updater._checkAnswered = false;
        }
        onExited: (exitCode, exitStatus) => {
            if (!updater._checkAnswered)
                updater._helperFailed();
        }
    }

    Process {
        id: statusProc
        command: [updater.binary, "status"]
        stdout: StdioCollector {
            waitForEnd: false
            onTextChanged: updater._readStatus(this.text)
        }
        onStarted: updater._statusConsumed = 0
    }

    Process {
        id: ackProc
        command: [updater.binary, "ack"]
    }

    Process {
        id: applyProc
        command: [updater.binary, "apply"]
    }

    Component.onCompleted: {
        if (updater.optedOut) {
            console.log("ryofiles auto-update is opted out");
            return;
        }
        // A detached apply from before a reload reports through the state
        // file; pick its result up before the first poll.
        updater._runStatus();
    }

    function apply() {
        if (updater._applying || updater.optedOut) return;
        updater._applying = true;
        applyProc.startDetached();
    }

    function checkNow() {
        if (updater.optedOut) {
            updater.lastCheckState = "opted_out";
            return;
        }
        if (updater._applying || checkProc.running) return;
        updater._cooldownUntil = 0;
        updater._stopped = false;
        updater.lastCheckState = "checking";
        updater.lastCheckCode = "";
        checkWatchdog.restart();
        checkProc.running = true;
    }

    // Reload once the swap is done so the window runs the new QML.
    function reload() {
        reloadTimer.restart();
    }

    function _runCheck() {
        if (updater._stopped || updater._applying || updater.optedOut || !updater.autoUpdateEnabled) return;
        if (Date.now() < updater._cooldownUntil) return;
        if (checkProc.running) return;
        checkWatchdog.restart();
        checkProc.running = true;
    }

    function _runStatus() {
        if (statusProc.running) return;
        statusProc.running = true;
    }

    // The collector accumulates across runs, so each reader tracks its own
    // consumed offset, exactly like the backend bridge.
    function _readCheck(text) {
        const fresh = text.slice(updater._checkConsumed);
        updater._checkConsumed = text.length;
        const end = fresh.indexOf("\n");
        if (end < 0 || updater._checkAnswered) return;
        updater._checkAnswered = true;
        checkWatchdog.stop();
        updater._handleCheck(Update.parseEnvelope(fresh.slice(0, end)));
    }

    function _readStatus(text) {
        const fresh = text.slice(updater._statusConsumed);
        updater._statusConsumed = text.length;
        const end = fresh.indexOf("\n");
        if (end < 0) return;
        updater._handleStatus(Update.parseEnvelope(fresh.slice(0, end)));
    }

    function _handleCheck(envelope) {
        if (!envelope) {
            updater._helperFailed();
            return;
        }
        updater._helperFailures = 0;
        if (envelope.ok) {
            const result = Update.validateCheckResult(envelope.result);
            if (!result) {
                updater._helperFailed();
                return;
            }
            updater.lastCheckCode = "";
            updater.updateAvailable = result.update;
            updater.remoteVersion = result.remote || "";
            updater.lastCheckState = result.update ? "available" : "up_to_date";
            if (result.update)
                updater.updateReady(result.remote);
            return;
        }
        updater._recordCheckFailure(envelope.code || "failed");
        if (Update.isPermanent(envelope.code)) {
            updater._stopped = true;
            updater.unavailable(envelope.code);
            return;
        }
        // A network blip is not worth a notice per poll; the log carries it
        // and apply would report it properly anyway.
        console.warn("ryofiles update check:", envelope.code, envelope.error);
    }

    function _handleStatus(envelope) {
        if (!envelope || !envelope.ok) return;
        const state = Update.validateStatusResult(envelope.result);
        if (!state || state.state === "none") return;
        if (state.state === "staged") {
            // A detached apply is still running; keep watching it.
            updater._applying = true;
            return;
        }
        updater._applying = false;
        ackProc.running = true;
        if (state.state === "done") {
            updater._clearOffer();
            updater.lastCheckState = "up_to_date";
            updater.lastCheckCode = "";
        } else if (state.state === "failed") {
            updater._recordApplyFailure(state.code || "failed");
        }
        updater.settled(state.state, state.code, state.to);
    }

    function _clearOffer() {
        updater.updateAvailable = false;
        updater.remoteVersion = "";
    }

    function _recordCheckFailure(code) {
        updater._clearOffer();
        updater.lastCheckState = "error";
        updater.lastCheckCode = code;
    }

    function _recordApplyFailure(code) {
        updater._applying = false;
        updater._clearOffer();
        updater._cooldownUntil = Date.now() + 600000;
        updater.lastCheckState = "apply_failed";
        updater.lastCheckCode = code;
    }

    // A helper that answers nothing three polls in a row is missing or
    // broken; stop knocking and say why once.
    function _helperFailed() {
        updater._helperFailures++;
        if (updater.lastCheckState === "checking" || updater.updateAvailable)
            updater._recordCheckFailure("helper_missing");
        if (updater._helperFailures >= 3 && !updater._stopped) {
            updater._stopped = true;
            updater.unavailable("helper_missing");
        }
    }
}
