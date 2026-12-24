// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// The git repository the open folder lies in: what git says about its files,
// and the few things that can be done with them. Nothing is drawn here.
import QtQuick
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/git.js" as Git

Item {
    id: root
    visible: false

    // the open folder, "" while there is none to ask about
    property string folder: ""
    property var status: null
    readonly property var inside: root.folder === "" ? null : Git.place(root.status, root.folder)
    readonly property bool here: root.inside !== null
    readonly property string path: root.here ? root.status.root : ""
    readonly property string branch: root.here ? root.status.branch : ""
    readonly property var rows: root.here ? Git.rows(root.status.entries).map(row => root._eager[row.name] ? Object.assign({}, row, { picked: root._eager[row.name] }) : row) : []
    // a box that was ticked shows it at once, git says the same in a moment
    property var _eager: ({})
    readonly property var picked: root.rows.filter(row => row.picked !== "none")
    // Only what was asked for this very folder: another repository can lie in this one.
    readonly property var marks: root.here && root.status.path === root.folder ? Git.marks(root.status, root.inside) : ({})
    // counts what changed, for a diff that is open
    property int tick: 0

    property bool busy: false
    // what a check of the repository said when it refused
    property string said: ""
    signal troubled(string text)
    // The repository runs these programs when it is written in. again() goes on.
    signal asked(string root, var programs, var again)

    onFolderChanged: { if (root.folder === "") soon.stop(); else soon.restart(); }
    onPathChanged: root.said = ""
    function refresh() { if (root.folder !== "") soon.restart(); }
    Timer { id: soon; interval: 90; onTriggered: root._ask() }
    // Files are written while the folder is open, perhaps by a build without a
    // pause: ask now and then, and never while an answer is on its way.
    function changed() { if (root.folder !== "" && !later.running) later.start(); }
    Timer { id: later; interval: 400; onTriggered: root._asked ? restart() : root._ask() }
    Connections {
        target: Backend
        function onGitChanged() { root.refresh(); }
        function onStarted() { root.refresh(); }
    }
    property int _asked: 0
    function _ask() {
        const folder = root.folder;
        // it asks by itself after the last write
        if (root.busy) return;
        Backend.cancel(root._asked);
        root._asked = Backend.gitStatus(folder, status => {
            root._asked = 0;
            if (folder !== root.folder) return;
            root._eager = ({});
            root.status = status.root === "" ? null : status;
            root.tick++;
        }, () => { root._asked = 0; if (folder === root.folder) root.status = null; });
    }
    Component.onDestruction: Backend.cancel(root._asked)

    // ── writing ──
    // One at a time and in order: git locks its index while it writes.
    property var _queue: []
    function _write(kind, at, fields, done, fail) { root._line([{ kind: kind, at: at, fields: fields, done: done, fail: fail }]); }
    function _line(tasks) {
        root._queue.push(...tasks);
        if (!root.busy) root._next();
    }
    function _next() {
        const task = root._queue.shift();
        root.busy = task !== undefined;
        if (!task) return root._ask();
        Backend.gitWrite(task.kind, task.at, task.fields, Config.trusted.includes(task.at), reply => {
            if (!reply.programs.length) task.done(reply);
            else {
                // what waits would ask the same
                const tasks = [task].concat(root._queue.splice(0));
                root.asked(task.at, reply.programs, () => root._line(tasks));
            }
            root._next();
        }, message => {
            (task.fail || root.troubled)(message);
            root._next();
        });
    }
    function pick(rows, into) {
        if (!rows.length) return;
        const names = {}, eager = Object.assign({}, root._eager);
        for (const row of rows) {
            eager[row.name] = into ? "all" : "none";
            for (const name of Git.names(row)) names[name] = true;
        }
        root._eager = eager;
        Backend.cancel(root._asked);
        root._write(into ? "gitAdd" : "gitDrop", root.path, { paths: Object.keys(names) },
            reply => { if (reply.said !== "") root.troubled(I18n.tr("Git could not answer for this folder")); });
    }
    function commit(words, done) {
        const at = root.path;
        root.said = "";
        root._write("gitCommit", at, { text: words }, reply => {
            if (reply.commit === "") root.said = reply.said;
            else done(at, reply.commit);
        });
    }
    // The branches, asked for whenever they are looked at.
    property var branches: []
    function askBranches() {
        const at = root.path;
        Backend.gitBranches(at, reply => { if (at === root.path) root.branches = reply.branches; }, message => root.troubled(message));
    }
    // To another branch, or a new one that begins here.
    function go(at, name, begin, done, fail) {
        root._write(begin ? "gitBranch" : "gitSwitch", at, { name: name }, reply => reply.said === "" ? done() : fail(reply.said), fail);
    }
    function uncommit(at, commit, done, fail) {
        root._write("gitUncommit", at, { name: commit }, reply => reply.said === "" ? done() : fail(reply.said), fail);
    }
    function recommit(at, words, done, fail) {
        root._write("gitCommit", at, { text: words }, reply => reply.commit !== "" ? done(reply.commit) : fail(reply.said), fail);
    }
    function diff(row, done, fail) {
        return Backend.gitDiff(root.path, Git.names(row), row.known === false, done, fail);
    }
}
