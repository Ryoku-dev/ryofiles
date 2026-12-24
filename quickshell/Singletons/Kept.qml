// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// The one place for what the reader keeps under a name, in kept.json beside the
// settings. Two windows share it: what one keeps, the other shows.
pragma Singleton
import QtQuick
import Quickshell
import Quickshell.Io
import Ryoku.Ui.Singletons
import "../lib/kept.js" as Rules
import "../lib/search.js" as FileSearch
import "../lib/files.js" as Files

Item {
    id: root

    property var list: []
    readonly property var searches: Rules.of(list, "search")
    readonly property var workspaces: Rules.of(list, "workspace")
    readonly property var recipes: Rules.of(list, "recipe")
    // of one kind
    readonly property int most: Rules.most

    // what was forgotten last, until something else happens: { item, at }
    property var gone: null

    function find(id) { return Rules.find(root.list, id); }
    function free(kind, name) { return Rules.free(root.list, kind, name); }
    function meant(line) { return Rules.meant(root.list, line); }

    // the new item, or null when there is no room for one more
    function add(kind, name, data) {
        const next = Rules.add(root.list, kind, name, data, Math.floor(Date.now() / 1000));
        if (next) root._set(next.list);
        return next ? next.item : null;
    }
    // change: { name, data }, either or both; false when it would not be read back whole
    function change(id, change) {
        const next = Rules.change(root.list, id, change);
        if (next === root.list) return false;
        root._set(next);
        return true;
    }
    function forget(id) {
        const at = root.list.findIndex(item => item.id === id);
        if (at < 0) return null;
        const item = root.list[at];
        root._set(Rules.drop(root.list, id));
        root.gone = { item: item, at: at };
        return item;
    }
    function putBack() {
        const gone = root.gone;
        if (gone) root._set(Rules.put(root.list, gone.item, gone.at));
        return gone ? gone.item : null;
    }

    // what its card shows: { id, kind, name, hint, signs }
    function card(item) {
        const data = item.kind === "search" ? FileSearch.keptSearch(item.data) : item.data, many = value => Array.isArray(value) ? value.length : 0;
        let hint = "", signs = [];
        if (item.kind === "search") {
            hint = data.scope === "everywhere" || !data.root ? I18n.tr("Search everywhere") : I18n.tr("Search in %1").arg(data.root === Quickshell.env("HOME") ? I18n.tr("Home") : Files.basename(data.root) || "/");
            signs = [Rules.sign(data)];
        } else if (item.kind === "workspace") {
            const tabs = many(data.session && data.session.tabs);
            hint = tabs === 1 ? I18n.tr("1 tab") : I18n.tr("%1 tabs").arg(tabs);
        } else {
            const steps = many(data.steps);
            hint = steps === 1 ? I18n.tr("1 step") : I18n.tr("%1 steps").arg(steps);
            signs = steps ? data.steps.slice(0, 3).map(step => Rules.stepSigns[step && step.do] || "check") : [];
        }
        return { id: item.id, kind: item.kind, name: item.name, hint: hint, signs: signs };
    }

    // what the file said when not all of it was understood: it is put aside before the first change
    property string _foreign: ""
    function _read(text) {
        root._foreign = Rules.whole(text) ? "" : text;
        root.list = Rules.parse(text);
    }
    function _set(list) {
        root.gone = null;
        root.list = list;
        if (root._foreign) aside.setText(root._foreign);
        root._foreign = "";
        file.keep(Rules.text(list));
    }
    function settle() { file.settle(); }
    Store {
        id: file
        path: (Quickshell.env("XDG_CONFIG_HOME") || (Quickshell.env("HOME") + "/.config")) + "/ryofiles/kept.json"
        watchChanges: true
        onFileChanged: reload()
        onLoaded: {
            const text = file.text();
            if (text !== Rules.text(root.list)) root._read(text);
        }
    }
    FileView {
        id: aside
        path: file.path + ".old"
        preload: false
        printErrors: false
        atomicWrites: true
    }
    Component.onCompleted: root._read(file.text())
}
