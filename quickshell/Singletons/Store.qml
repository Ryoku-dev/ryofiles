// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// A small file the window keeps. It is written beside the window, one write after
// the other: a disk that is busy with gigabytes takes seconds to answer, and nobody
// waits for it here. Only a window that closes does, with settle().
import QtQuick
import Quickshell.Io

FileView {
    id: store

    // what the file holds, or will once the write under way is through
    property var _given
    property var _next
    property bool _writing: false
    // The write under way has ended. The next one begins a moment later: Quickshell
    // forgets a write that is begun inside the signal which tells of the last.
    property bool _ended: false

    blockLoading: true
    atomicWrites: true
    printErrors: false
    onLoaded: if (!store._writing) store._given = store.text()
    onSaved: store._end()
    onSaveFailed: {
        store._given = undefined;
        store._end();
    }
    function _end() {
        store._ended = true;
        Qt.callLater(store._done);
    }

    function keep(text) {
        if (store._writing) {
            store._next = text;
            return;
        }
        if (text === store._given) return;
        store._given = text;
        store._writing = true;
        store.setText(text);
    }
    function _done() {
        if (!store._ended) return;
        store._ended = false;
        const next = store._next;
        store._next = undefined;
        store._writing = false;
        if (next !== undefined) store.keep(next);
    }
    function settle() {
        // the one under way, and the one that waits for it
        for (let i = 0; i < 2 && store._writing; i++) {
            store.waitForJob();
            store._done();
        }
    }
}
