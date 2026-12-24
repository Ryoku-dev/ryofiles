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
        finishedAt: 0,
        // a pause is no time spent: pausedMs is what earlier ones took
        paused: false,
        pausedAt: 0,
        pausedMs: 0,
        // bytes of the requests that told them, and whether every request has begun
        moved: 0,
        size: 0,
        known: false,
        speed: 0,
        sampleAt: 0,
        sampleMoved: 0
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
        finishedAt: now || 0,
        paused: false,
        pausedMs: task.pausedMs + (task.paused ? Math.max(0, (now || 0) - task.pausedAt) : 0)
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

// Work that is over in a moment is told by what it did, not by a bar. A bar that has
// only just come does not stay behind either.
function shown(tasks, now) {
    return tasks.filter(task => task.failed || (task.finished ? task.finishedAt - task.startedAt >= 1500 : now - task.startedAt >= 500));
}

function ordered(tasks) {
    const failed = tasks.filter(task => task.failed);
    const running = tasks.filter(task => !task.failed && !task.finished);
    const done = tasks.filter(task => !task.failed && task.finished);
    return failed.concat(running, done);
}

const collapsedLimit = 2;
const rowHeight = 42;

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

// Milliseconds of work: the time a pause took does not count.
function worked(task, now) {
    const end = task.finishedAt || now || 0;
    const waiting = task.pausedMs + (task.paused ? Math.max(0, end - task.pausedAt) : 0);
    return Math.max(0, end - task.startedAt - waiting);
}

function elapsed(task, now) {
    return Math.floor(worked(task, now) / 1000);
}

// Only the work that copies, moves, unpacks or packs can pause.
function pausableCommand(command) {
    return command === "copy" || command === "move" || command === "extract" || command === "compress";
}

function pausable(task) {
    return !task.finished && !task.failed && pausableCommand(task.kind);
}

function pause(tasks, id, now) {
    return update(tasks, id, task => task.paused || !pausable(task) ? task
        : Object.assign({}, task, { paused: true, pausedAt: now || 0 }));
}

// What was sampled before the pause is no use after it: the speed starts anew
// from the place the bytes are at, and keeps what it knew.
function resume(tasks, id, now) {
    return update(tasks, id, task => !task.paused ? task : Object.assign({}, task, {
        paused: false,
        pausedMs: task.pausedMs + Math.max(0, (now || 0) - task.pausedAt),
        sampleAt: now || 0,
        sampleMoved: task.moved
    }));
}

// The speed is smoothed over a few seconds, so that it does not jump with every
// message; a later sample counts less than the time it covers.
const speedSpan = 4000;
const steadyAfter = 2000;
const leastLeft = 5;

// Bytes moved of bytes known, told by the requests. known: all requests began.
function bytes(tasks, id, moved, size, known, now) {
    return update(tasks, id, task => {
        const next = Object.assign({}, task, { moved: Math.max(task.moved, moved), size: Math.max(task.size, size), known: known });
        if (task.paused || task.finished) return Object.assign(next, { sampleAt: now, sampleMoved: next.moved });
        if (!task.sampleAt) return Object.assign(next, { sampleAt: now, sampleMoved: next.moved });
        const span = now - task.sampleAt;
        // closer than this tells nothing; the next sample covers both
        if (span < 100) return next;
        const now_ = Math.max(0, next.moved - task.sampleMoved) / (span / 1000);
        const weight = 1 - Math.exp(-span / speedSpan);
        return Object.assign(next, {
            speed: task.speed > 0 ? task.speed + weight * (now_ - task.speed) : now_,
            sampleAt: now,
            sampleMoved: next.moved
        });
    });
}

// Bytes a second, or 0 while there is nothing steady to say.
function rate(task, now) {
    if (task.paused || task.finished || worked(task, now) < 1000) return 0;
    return task.speed > 0 ? task.speed : 0;
}

// What is left, as a number and a unit, or null. Only a steady figure is told: after
// some seconds of work, every request begun, and more than a few seconds to go.
// The number is rounded to what can be said without it flickering.
function left(task, now) {
    if (task.paused || task.finished || !task.known || worked(task, now) < steadyAfter) return null;
    const rest = task.size - task.moved;
    if (!(task.speed > 0) || !(rest > 0)) return null;
    const seconds = rest / task.speed;
    if (seconds <= leastLeft) return null;
    if (seconds < 55) return { unit: "s", n: Math.max(5, Math.round(seconds / 5) * 5) };
    if (seconds < 3000) return { unit: "min", n: Math.max(1, Math.round(seconds / 60)) };
    if (seconds < 5400) return { unit: "min", n: Math.round(seconds / 300) * 5 };
    return { unit: "h", n: Math.round(seconds / 3600) };
}

// How many can be paused, and how many of those are: for "Pause all".
function pauses(tasks) {
    const some = tasks.filter(pausable);
    return { count: some.length, paused: some.filter(task => task.paused).length };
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
        partition: partition, ratio: ratio, count: count, elapsed: elapsed, worked: worked,
        pausable: pausable, pausableCommand: pausableCommand, pause: pause, resume: resume, bytes: bytes, rate: rate, left: left, pauses: pauses,
        tracked: tracked, collapsedLimit: collapsedLimit,
        rowHeight: rowHeight
    };
}
