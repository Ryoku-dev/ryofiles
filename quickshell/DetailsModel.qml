// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// One bounded stat request at a time. Read the viewport first and only
// fill out the rest when the sort order depends on metadata.
import QtQuick
import "Singletons"
import "lib/details.js" as Details
import "lib/protocol.js" as Protocol

QtObject {
    id: root

    required property var entries
    required property int firstRow
    required property int visibleRows
    required property bool ascending
    required property bool showMetadata
    property string sortKey: Config.sortKey
    signal unavailable(string message)

    // facts by path that were read before the folder opened, so it opens in its
    // order and no file moves once it is there
    property var ahead: ({})
    // The entries already stand in their order by name. A word and not the order
    // itself: that would come before or after the entries, and all be sorted again.
    property bool named: false
    property var stats: ({})
    property int revision: 0
    property int cursor: 0
    property int received: 0
    property bool busy: false
    // a listing may bring the dates of its files along, and then nothing is waited for
    readonly property bool dated: entries.length > 0 && entries.every(entry => entry.modified !== undefined)
    readonly property bool sorting: Details.needsStat(sortKey) && !(sortKey === "modified" && dated) && received < entries.length
    readonly property var ordered: named && !sorting && sortKey === "name" ? entries
        : Details.sort(entries, sorting ? "name" : sortKey, ascending, stats)

    function lookup(path) {
        void revision;
        return stats[path];
    }

    // when a file changed, or undefined as long as nobody knows
    function dateOf(entry) {
        if (entry.modified !== undefined) return entry.modified;
        const stat = lookup(entry.path);
        return stat ? stat.modified || 0 : undefined;
    }

    onEntriesChanged: {
        const known = {};
        let count = 0, error = "";
        for (const entry of entries) {
            const stat = ahead[entry.path];
            if (!stat) continue;
            known[entry.path] = stat;
            count++;
            if (stat.error) error = stat.error;
        }
        stats = known;
        cursor = 0;
        received = count;
        if (error) Qt.callLater(root.unavailable, error);
        schedule();
    }
    onOrderedChanged: {
        cursor = 0;
        schedule();
    }
    onShowMetadataChanged: schedule()
    onFirstRowChanged: schedule()
    onVisibleRowsChanged: schedule()
    onSortingChanged: schedule()
    Component.onCompleted: schedule()

    readonly property Timer pump: Timer {
        interval: 16
        onTriggered: root.loadBatch()
    }

    function schedule() {
        if (pump && !busy && !pump.running) pump.start();
    }

    function loadBatch() {
        if (busy || !entries.length || (!showMetadata && !sorting)) return;
        const snapshot = stats;
        const paths = [];
        const queued = {};
        // a full sort waits for every row, so it asks for far more at once
        const most = sorting ? 1024 : 48;
        let room = (sorting ? 16 : 1) * Protocol.statBatchCodeUnits - 128;
        function add(index) {
            const path = ordered[index].path;
            if (snapshot[path] || queued[path]) return true;
            const length = JSON.stringify(path).length + 1;
            // A single oversize path goes through the normal rejection path
            // so it receives an error and cannot block the remaining rows.
            if (paths.length >= most || (paths.length && length > room)) return false;
            room -= length;
            paths.push(path);
            queued[path] = true;
            return true;
        }
        const end = Math.min(ordered.length, firstRow + visibleRows + 2);
        for (let i = Math.max(0, firstRow - 1); i < end; ++i)
            if (!add(i)) break;
        if (sorting) {
            while (cursor < ordered.length && add(cursor)) ++cursor;
        }
        if (!paths.length) return;
        busy = true;
        function finish(result, failure) {
            busy = false;
            if (snapshot === stats) {
                let error = failure;
                for (let i = 0; i < paths.length; ++i) {
                    const row = result[i];
                    const path = paths[i];
                    if (row && row.path === path) {
                        snapshot[path] = row;
                        if (row.error) error = row.error;
                    } else {
                        error = error || "Invalid metadata from backend";
                        snapshot[path] = { error: error };
                    }
                }
                received += paths.length;
                revision++;
                if (error) unavailable(error);
            }
            schedule();
        }
        Backend.stat(paths, result => finish(result, ""), (error, code) => {
            if (code !== Protocol.codes.cancelled) return finish([], error);
            // dropped or stopped for a press: no news about these files, ask later
            busy = false;
            again.restart();
        }, true);
    }

    readonly property Timer again: Timer {
        interval: Backend.restallWait
        onTriggered: root.schedule()
    }
}
