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
    readonly property string sortKey: Config.sortKey
    signal unavailable(string message)

    property var stats: ({})
    property int revision: 0
    property int cursor: 0
    property int received: 0
    property bool busy: false
    readonly property bool sorting: Details.needsStat(sortKey) && received < entries.length
    readonly property var ordered: Details.sort(entries, sorting ? "name" : sortKey, ascending, stats)

    function lookup(path) {
        void revision;
        return stats[path];
    }

    onEntriesChanged: {
        stats = {};
        cursor = 0;
        received = 0;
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
        const queued = new Set();
        // a full sort waits for every row, so it asks for far more at once
        const most = sorting ? 1024 : 48;
        let room = (sorting ? 16 : 1) * Protocol.statBatchCodeUnits - 128;
        function add(index) {
            const path = ordered[index].path;
            if (snapshot[path] || queued.has(path)) return true;
            const length = JSON.stringify(path).length + 1;
            // A single oversize path goes through the normal rejection path
            // so it receives an error and cannot block the remaining rows.
            if (paths.length >= most || (paths.length && length > room)) return false;
            room -= length;
            paths.push(path);
            queued.add(path);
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
        Backend.stat(paths, result => finish(result, ""), error => finish([], error));
    }
}
