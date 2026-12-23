// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Pure state helpers for the sidebar work panel. QML owns the task list; this
// module only shapes it, so the rules can be tested with Node.
function start(tasks, id, kind, label, total, now) {
    const task = {
        id: id,
        kind: kind,
        label: label,
        done: 0,
        // how far those are that run now, together
        part: 0,
        total: total || 0,
        failed: false,
        finished: false,
        startedAt: now || 0,
        finishedAt: 0
    };
    return tasks.concat(task);
}

function update(tasks, id, change) {
    return tasks.map(task => task.id === id ? change(task) : task);
}

function advance(tasks, id, amount) {
    return update(tasks, id, task => {
        const next = task.done + (amount || 1);
        return Object.assign({}, task, {
            done: task.total > 0 ? Math.min(next, task.total) : next
        });
    });
}

function share(tasks, id, part) {
    return update(tasks, id, task => Object.assign({}, task, { part: part }));
}

function finish(tasks, id, ok, now) {
    return update(tasks, id, task => Object.assign({}, task, {
        done: ok && task.total > 0 ? task.total : task.done,
        failed: !ok,
        finished: true,
        finishedAt: now || 0
    }));
}

function remove(tasks, id) {
    return tasks.filter(task => task.id !== id);
}

function clearCompleted(tasks) {
    return tasks.filter(task => !task.finished);
}

function prune(tasks, now, keepMs) {
    return tasks.filter(task => {
        if (!task.finished || task.failed || !task.finishedAt) return true;
        return now - task.finishedAt < keepMs;
    });
}

// Work that is over in a moment is told by what it did, not by a bar.
function shown(tasks, now) {
    return tasks.filter(task => task.failed || (task.finished ? task.finishedAt : now) - task.startedAt >= 500);
}

function ordered(tasks) {
    const failed = tasks.filter(task => task.failed);
    const running = tasks.filter(task => !task.failed && !task.finished);
    const done = tasks.filter(task => !task.failed && task.finished);
    return failed.concat(running, done);
}

const collapsedLimit = 2;
const rowHeight = 30;

// The cap stays in QML so every job remains reachable by scrolling.
function partition(tasks, expanded, viewportLimit) {
    const list = ordered(tasks);
    return {
        rows: expanded ? list : list.slice(0, collapsedLimit),
        hidden: list.slice(expanded ? viewportLimit : collapsedLimit)
    };
}

function ratio(task) {
    if (!task.total || task.total <= 0) return -1;
    if (task.done >= task.total) return 1;
    return Math.max(0, Math.min(1, (task.done + task.part) / task.total));
}

function count(task) {
    // one large thing counts in parts of itself
    if (task.total === 1 && task.part > 0 && !task.finished) return Math.floor(task.part * 100) + "%";
    return task.total > 0 ? task.done + " / " + task.total : "";
}

function elapsed(task, now) {
    const end = task.finishedAt || now || 0;
    return Math.max(0, Math.floor((end - task.startedAt) / 1000));
}

function tracked(command) {
    return command === "copy" || command === "move" || command === "link"
        || command === "trash" || command === "restoreTrashItem"
        || command === "extract" || command === "compress";
}

if (typeof module !== "undefined" && module.exports) {
    module.exports = {
        start: start, advance: advance, share: share, finish: finish,
        remove: remove, clearCompleted: clearCompleted, prune: prune, shown: shown,
        partition: partition, ratio: ratio, count: count, elapsed: elapsed,
        tracked: tracked, collapsedLimit: collapsedLimit,
        rowHeight: rowHeight
    };
}
