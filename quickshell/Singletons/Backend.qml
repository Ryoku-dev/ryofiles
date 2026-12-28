// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

pragma Singleton
import QtQuick
import Quickshell
import Quickshell.Io
import Ryoku.Ui.Singletons
import "../lib/prefetch.js" as Prefetch
import "../lib/protocol.js" as Protocol
import "../lib/side.js" as Side

// The one process bridge to the Go backend. Requests go out as one JSON line
// each; replies come back on stdout and are matched by id.
Singleton {
    id: backend

    signal listing(id: int, path: string, entries: var, stamp: string)
    signal dirChanged(string path, var names, bool listing, bool content)
    signal failed(code: string, message: string, kind: string)
    signal started()
    // a file job of this window: planned, running, done, back or gone
    signal jobChanged(string job, string state)
    property var _jobsHeard: ({})

    property bool _started: false
    readonly property bool ready: _started && process.running

    property var _pending: ({})
    // Request id per thumbnail key, so a tile that scrolls away can cancel
    // its own queued work without touching the rest.
    property var _thumbIds: ({})
    // Shared for the whole session, so a tile that is destroyed by scrolling
    // cannot take the decoded thumbnail with it.
    property var thumbnails: ({})
    // What a folder's tiles showed when it was last open. They show it again
    // until the backend has checked each file, and never after it has said no.
    property var earlier: ({})
    property var _queue: []
    property int _nextId: 1
    property int _restarts: 0

    Timer {
        id: restartTimer
        interval: 250
        repeat: false
        onTriggered: {
            process.running = false;
            Qt.callLater(() => process.running = true);
        }
    }

    // Quickshell ends its processes at once. What was taken out of an archive to
    // be read, or written down for a question, has to go first, and a job that is
    // taken back or done again ends whole: then the backend may close by itself.
    property bool leaves: false
    readonly property alias quitting: quitTimer.running
    function quit() {
        const job = Object.values(backend._pending).some(pending => pending.cmd === "jobUndo" || pending.cmd === "jobAgain");
        if (!backend.leaves && !job || !process.running) {
            Qt.quit();
            return;
        }
        quitTimer.interval = job ? 5000 : 500;
        quitTimer.start();
        process.stdinEnabled = false;
    }
    Timer {
        id: quitTimer
        onTriggered: Qt.quit()
    }

    // Any checkout runs the binary beside quickshell; a deployed app finds it
    // on PATH. Both the old Ryoku app dir and a standalone checkout end here.
    readonly property string _binary: Quickshell.shellDir.endsWith("/quickshell")
        ? Quickshell.shellDir + "/../backend/ryofiles-backend"
        : "ryofiles-backend"

    Process {
        id: process
        command: [backend._binary]
        // one that is started again goes on with the window's plans
        environment: ({ RYOFILES_WINDOW: backend.windowToken })
        running: true
        stdinEnabled: true

        // One reply per line. A collector would keep every reply of the session
        // and hand all of it over again on each chunk.
        stdout: SplitParser {
            onRead: line => backend._dispatch(line)
        }
        stderr: StdioCollector {
            waitForEnd: false
            onTextChanged: console.warn("ryofiles backend:", this.text)
        }
        onStarted: {
            backend._started = true;
            backend._restarts = 0;
            const queued = backend._queue;
            backend._queue = [];
            backend._checkAge();
            for (const line of queued)
                process.write(line + "\n");
            backend.started();
        }
        onExited: (exitCode, exitStatus) => {
            backend._started = false;
            if (quitTimer.running) {
                Qt.quit();
                return;
            }
            if (backend._renewing) {
                backend._renewing = false;
                backend._queue = Object.values(backend._pending).map(pending => pending.line);
                restartTimer.start();
                return;
            }
            backend._thumbIds = ({});
            const stranded = backend._pending;
            backend._pending = ({});
            for (const key in stranded) {
                const pending = stranded[key];
                if (pending.onFailure) pending.onFailure("Backend exited");
                if (pending.kind === Protocol.kinds.operation && pending.callback)
                    pending.callback(false, "backend_exit", "Backend exited", null, false, "");
                backend.failed("backend_exit", "Backend exited", pending.kind);
            }
            console.warn("ryofiles backend exited with", exitCode);
            if (backend._restarts < 3) {
                backend._restarts++;
                restartTimer.start();
            }
        }
    }

    // Every request goes through one size check. A line over the cap is
    // retired locally, so QML never sends a line the backend would reject
    // with a reply it cannot match to this request.
    function _submit(id, kind, request) {
        const line = JSON.stringify(request);
        if (!Protocol.requestFits(line)) {
            const pending = backend._pending[id];
            delete backend._pending[id];
            // A heavily escaped file path can overflow even a single copy
            // request. Retire its batch slot like a normal asynchronous reply.
            if (kind === Protocol.kinds.operation && pending.callback) {
                Qt.callLater(() => pending.callback(false, "request_too_large", "Request too large", null, false, ""));
                return false;
            }
            if (pending.onFailure) pending.onFailure("Request too large");
            backend.failed("request_too_large", "Request too large", kind);
            return false;
        }
        backend._pending[id].line = line;
        if (!backend._started) {
            backend._queue.push(line);
            return true;
        }
        process.write(line + "\n");
        return true;
    }

    // One place for the id, the pending entry and the submit, in that order.
    // Cancel and its reply rely on the entry existing before the request is
    // written, so every command goes through here.
    function _send(kind, fields, pending) {
        const id = backend._nextId++;
        const request = Object.assign({ id: id, cmd: kind }, fields);
        backend._pending[id] = Object.assign({ kind: kind }, pending);
        backend._submit(id, kind, request);
        return id;
    }

    // Who asks for itself hears of it alone; other listings go to listing().
    // dates: every file comes with the time it changed, for an order by it
    function listDir(path, callback, onFailure, dates) {
        const clean = path || "";
        return backend._send(Protocol.kinds.listDir, dates ? { path: clean, dates: true } : { path: clean }, { path: clean, callback: callback, onFailure: onFailure });
    }

    // Whole disks and partitions are the only rows the sidebar can act on;
    // the backend drops loop and RAM devices before replying.
    function devices(callback, onFailure) {
        backend._send(Protocol.kinds.devices, {}, { callback: callback, onFailure: onFailure });
    }

    // The /dev name can go to the next stick, so the backend is told which one was meant. One
    // that was shown before that was known is looked up again, and has to look the same.
    function _onDevice(kind, device, callback, onFailure) {
        const send = one => backend._send(kind, { device: one.device, deviceId: one.id }, { callback: callback, onFailure: onFailure });
        if (device.id) return send(device);
        backend.devices(list => {
            const now = list.find(other => Side.driveRow(other, true) === Side.driveRow(device, true));
            if (now) send(now);
            else onFailure("", "");
        }, onFailure);
    }
    function mountDevice(device, callback, onFailure) { backend._onDevice(Protocol.kinds.mountDevice, device, callback, onFailure); }
    function unmountDevice(device, callback, onFailure) { backend._onDevice(Protocol.kinds.unmountDevice, device, callback, onFailure); }
    function ejectDevice(device, callback, onFailure) { backend._onDevice(Protocol.kinds.ejectDevice, device, callback, onFailure); }

    // tile: the sizes and dates are for the order or the columns of a folder, not
    // for something the reader pressed, so they wait and are dropped with its tiles.
    function stat(paths, callback, onFailure, tile) {
        backend._send(Protocol.kinds.stat, tile ? { paths: paths, tile: true } : { paths: paths },
            { callback: callback, onFailure: onFailure, tile: !!tile });
    }

    // The merged Trash view. The backend enumerates every trash location,
    // so items trashed from other mounted disks appear too, and the reply
    // carries the trash location sentinel as its path.
    function listTrash() {
        return backend._send(Protocol.kinds.listTrash, {}, { path: Protocol.trashLocation });
    }

    // Recursive search in one folder. The backend walks the tree, filters and
    // caps the reply; the callback receives the validated result object.
    function search(path, fields, callback, onFailure, onFound) {
        const request = Object.assign({ path: path }, fields);
        return backend._send(Protocol.kinds.search, request,
            { callback: callback, onFailure: onFailure, onFound: onFound });
    }

    // Watch the folder on screen for changes. The backend keeps one watch and
    // replaces it on the next call; unsolicited dirChanged lines follow.
    // stamp is the one its listing came with, so what changed since is told.
    function watchDir(path, stamp, callback, onFailure) {
        backend._send(Protocol.kinds.watchDir, { path: path, stamp: stamp },
            { callback: callback, onFailure: onFailure });
    }

    // The second folder beside it. "" ends that.
    function watchBeside(path, stamp) {
        backend._send(Protocol.kinds.watchBeside, { path: path, stamp: stamp }, {});
    }

    function unwatchDir(callback, onFailure) {
        backend._send(Protocol.kinds.unwatchDir, {},
            { callback: callback, onFailure: onFailure });
    }

    // Cancel one running request by id and forget its pending callback. Used
    // for a superseded or abandoned search; other commands cancel themselves.
    function cancel(id) {
        if (!id || !backend._pending[id]) return;
        delete backend._pending[id];
        backend._send(Protocol.kinds.cancel, { cancelId: id });
    }

    // The folder to open with. The backend picks it from the desktop's own
    // settings, so the frontend never guesses a path that may not exist.
    // It also tells where Downloads and the like are; till then, and from an
    // older backend, they are taken to have their English names.
    property var folders: Protocol.foldersBy(name => (Quickshell.env("HOME") || "") + "/" + name)
    // whether this desktop takes a picture as its wallpaper
    property bool setsWallpaper: false
    function startPath(callback) {
        backend._send(Protocol.kinds.startPath, {}, { callback: callback });
    }

    // Recursive sizes for folders, batched like stat. The backend walks the
    // tree and honours cancellation, so this never blocks the request queue.
    function folderSize(paths, callback) {
        backend._send(Protocol.kinds.folderSize, { paths: paths }, { callback: callback });
    }

    // Preview metadata for one file: dimensions, duration and EXIF text. A
    // damaged or unsupported file still answers with zero values, so this
    // only fails for an unreadable path or a cancelled request.
    function mediaInfo(path, callback, onFailure) {
        backend._send(Protocol.kinds.mediaInfo, { path: path },
            { callback: callback, onFailure: onFailure });
    }

    // the apps for one file, the usual one first
    function appsFor(path, callback, onFailure) {
        return backend._send(Protocol.kinds.appsFor, { path: path }, { callback: callback, onFailure: onFailure });
    }

    // The start of a text file, in coloured pieces. lines is the most to answer
    // with; 0 asks for all the backend is willing to read.
    // A file that keeps a key or a password answers as "secret", without its
    // words, unless the reader asked to see them.
    // tile: the words are for a tile that only decorates the folder, so the disk
    // may stop them for a read the reader waits for.
    function readText(path, lines, callback, onFailure, reveal = false, tile = false) {
        backend._send(Protocol.kinds.readText, Object.assign({ path: path, size: lines },
            reveal ? { mode: "reveal" } : {}, tile ? { tile: true } : {}),
            { callback: callback, onFailure: onFailure });
    }

    // What is in an archive. Answers with the request, to cancel a long one.
    function listArchive(path, callback, onFailure) {
        return backend._send(Protocol.kinds.listArchive, { path: path }, { callback: callback, onFailure: onFailure });
    }

    // One file of an archive, put where it can be read and not changed.
    function lookInto(path, name, password, callback, onFailure) {
        backend.leaves = true;
        return backend._send(Protocol.kinds.lookInto, Object.assign({ path: path, name: name }, password ? { text: password } : {}),
            { callback: callback, onFailure: onFailure });
    }

    // What fills a folder, and which files in it are the same. The second one
    // reads them, so onPart hears how far it is.
    function space(path, callback, onFailure) {
        return backend._send(Protocol.kinds.space, { path: path }, { callback: callback, onFailure: onFailure });
    }
    function copies(path, callback, onFailure, onPart) {
        return backend._send(Protocol.kinds.copies, { path: path }, { callback: callback, onFailure: onFailure, onPart: onPart });
    }

    // Which of these files are the same byte for byte, under any name.
    function alike(paths, callback, onFailure) {
        return backend._send(Protocol.kinds.alike, { paths: paths }, { callback: callback, onFailure: onFailure });
    }

    // A folder's repository, its branches, what changed in one of its files,
    // and the things that write. Each of those can answer with programs that wait for
    // the reader's word; trusted says it was given.
    signal gitChanged()
    function gitStatus(path, callback, onFailure) {
        return backend._send(Protocol.kinds.gitStatus, { path: path }, { callback: callback, onFailure: onFailure });
    }
    function gitBranches(path, callback, onFailure) {
        return backend._send(Protocol.kinds.gitBranches, { path: path }, { callback: callback, onFailure: onFailure });
    }
    function gitDiff(path, names, fresh, callback, onFailure) {
        return backend._send(Protocol.kinds.gitDiff, Object.assign({ path: path, paths: names }, fresh ? { mode: "new" } : {}),
            { callback: callback, onFailure: onFailure });
    }
    function gitWrite(kind, path, fields, trusted, callback, onFailure) {
        return backend._send(Protocol.kinds[kind], Object.assign({ path: path }, fields, trusted ? { mode: "trust" } : {}),
            { callback: callback, onFailure: onFailure });
    }

    // A whole file to write in, and the way back to the disk. stamp names the
    // version that was opened; force writes over another one.
    function editText(path, callback, onFailure, reveal = false) {
        backend._send(Protocol.kinds.editText, Object.assign({ path: path }, reveal ? { mode: "reveal" } : {}),
            { callback: callback, onFailure: onFailure });
    }
    function saveText(path, text, stamp, force, callback, onFailure) {
        backend._send(Protocol.kinds.saveText, Object.assign({ path: path, text: text, stamp: stamp }, force ? { mode: "force" } : {}),
            { callback: callback, onFailure: onFailure });
    }
    // The colours of some lines of a text as it is being written.
    function inkText(path, text, from, count, callback) {
        backend._send(Protocol.kinds.inkText, { path: path, text: text, from: from, size: count },
            { callback: callback, onFailure: () => {} });
    }

    // What a folder holds, for its icon. A folder that cannot be looked into
    // keeps a plain one, so a failure is no news.
    function peekFolder(path, callback) {
        backend._glance("peek|" + path, callback, done => backend._send(Protocol.kinds.peekFolder,
            { path: path, tile: true }, { callback: done, onFailure: (why, code) => done(backend._stilled(code) ? undefined : null) }));
    }

    // The first lines of a text file, for its tile.
    function firstLines(path, callback) {
        backend._glance("text|" + path, callback, done => backend.readText(path, 24, done,
            (why, code) => done(backend._stilled(code) ? undefined : null), false, true));
    }

    // The shapes of pictures, from their headers, kept for the session: a file
    // that changes only looks a little trimmed until the folder opens again.
    property var shapes: ({})
    readonly property int shapesBatch: 256
    // batches whose headers have not come yet, so a drop can tell them at once
    property var _shapeWaits: ([])
    // batches of headers a press stopped, waited for by a tile still on screen
    property var _shapeStall: ([])
    function pictureShapes(paths, callback, tile) {
        const batch = { tell: callback, paths: paths, tile: tile };
        backend._shapeWaits.push(batch);
        backend._send(Protocol.kinds.shapes, tile ? { paths: paths, tile: true } : { paths: paths }, {
            callback: result => {
                for (const shape of result.shapes) backend.shapes[shape.path] = shape;
                backend._heard(batch);
            },
            onFailure: (why, code) => backend._heard(batch, backend._stilled(code))
        });
    }
    function _heard(batch, stilled) {
        const at = backend._shapeWaits.indexOf(batch);
        if (at >= 0) backend._shapeWaits.splice(at, 1);
        // headers a press stopped are asked for again, and a tile that keeps what it
        // learned is not told to forget it
        if (stilled && batch.tile) backend._shapeStall.push(batch);
        batch.tell(!!stilled);
    }
    // whoever waits for the headers of pictures that are off screen hears the
    // drop now and asks again when its folder is read next
    function dropShapes() {
        backend._shapeStall = [];
        if (!backend._shapeWaits.length) return false;
        const waiting = backend._shapeWaits;
        backend._shapeWaits = [];
        for (const batch of waiting) batch.tell();
        return true;
    }

    // What Home says about a folder: its disk, and what lies there unused.
    function overview(path, callback, tile) {
        backend._send(Protocol.kinds.overview, tile ? { path: path, tile: true } : { path: path },
            { callback: callback, onFailure: (why, code) => callback(null, backend._stilled(code)) });
    }

    // One answer for every tile that asks, kept as long as the previews are.
    property var _glances: ({})
    function _glance(key, callback, ask) {
        let known = backend._glances[key];
        if (known && !known.waiting) {
            // A read the disk stopped for a press is asked again, but not on every
            // frame: who shows a tile asks again and again while it stays on screen,
            // and the wait lets the press finish first.
            if (known.answer !== undefined || Date.now() < known.until) return callback(known.answer);
            delete backend._glances[key];
            // the entry has no waiting list any more, so the ask below makes a new one
            known = null;
        }
        if (known) return known.waiting.push(callback);
        const entry = { waiting: [callback], answer: null };
        backend._glances[key] = entry;
        ask(answer => {
            const waiting = entry.waiting;
            entry.waiting = null;
            entry.answer = answer;
            entry.until = Date.now() + backend.restallWait;
            if (answer === undefined) restalled.restart();
            for (const tell of waiting) tell(answer);
        });
    }

    // A decoration the disk stopped for a read the reader waits for is not news and
    // not a failure: the tile that shows it asks again once the press is through.
    readonly property int restallWait: 1500
    function _stilled(code) { return code === Protocol.codes.cancelled; }
    readonly property int stallsMost: 20
    Timer {
        id: restalled
        interval: backend.restallWait
        onTriggered: {
            for (const key of Object.keys(backend._glances)) if (backend._glances[key].answer === undefined) delete backend._glances[key];
            const again = backend._shapeStall;
            backend._shapeStall = [];
            for (const batch of again) backend.pictureShapes(batch.paths, batch.tell, true);
            backend.lookAgain();
        }
    }

    // What looks out of a folder: { peek, prints: [{ path, kind, file }] }. A card
    // without a file has no picture. The last one stays, so a folder that closes
    // has its cards at once.
    // ponytail: one small entry for each folder ever seen; drop the oldest if it matters
    property var covers: ({})
    signal covered(string path)
    // Folders may hold something else by now: every card on screen asks again.
    signal reopened()
    function lookAgain() {
        // a list of the keys: for-in loses its place in an object that is deleted from
        for (const key of Object.keys(backend._glances)) if (key.startsWith("peek|") && !backend._glances[key].waiting) delete backend._glances[key];
        backend.reopened();
    }
    function cover(path, callback) {
        backend.peekFolder(path, peek => {
            // the second word says the look itself was stopped: not known whether it is there
            if (peek === undefined) return callback(undefined, true);
            if (!peek) return callback(null);
            const prints = peek.cards.map(card => ({ path: card.path, kind: card.kind, file: "" }));
            const drawn = prints.filter(print => Prefetch.eligible(print.kind));
            let left = drawn.length, dropped = false;
            const tell = () => {
                if (dropped) return callback(undefined);
                backend.covers[path] = { peek: peek, prints: prints };
                callback(backend.covers[path]);
                backend.covered(path);
            };
            if (!left) return tell();
            for (const print of drawn) backend.thumbnail(print.path, 128, 1, file => {
                print.file = file || "";
                if (file === undefined) dropped = true;
                if (--left === 0) tell();
            });
        });
    }

    // How many pixels of the screen one of ours covers. Previews are made for
    // the screen, so they stay sharp on a dense one.
    property real pixelRatio: 1
    onPixelRatioChanged: backend.resetThumbnails()
    // Above previewMost it is a whole window full, and counted in its pixels already.
    readonly property int previewMost: 1024
    readonly property int viewMost: 4096
    function pixels(size) {
        return size > backend.previewMost ? Math.min(backend.viewMost, size)
            : Math.min(backend.previewMost, Math.ceil(size * backend.pixelRatio / 32) * 32);
    }

    function setClipboard(mode, paths, callback, onFailure) {
        backend._send(Protocol.kinds.setClipboard, { mode: mode, paths: paths },
            { callback: callback, onFailure: onFailure });
    }

    function getClipboard(callback, onFailure) {
        backend._send(Protocol.kinds.getClipboard, {},
            { callback: callback, onFailure: onFailure });
    }

    function clearClipboard(callback, onFailure) {
        backend._send(Protocol.kinds.clearClipboard, {},
            { callback: callback, onFailure: onFailure });
    }

    // On-demand thumbnail. The cache lives in the backend; this QML map only
    // avoids asking twice for the same path and size in one session.
    function thumbnailKey(path, size) {
        return path + "|" + size;
    }

    // A prefetch pass asks these before it queues work, so a row that is
    // already rendered or already on its way is not requested again.
    function thumbnailReady(path, size) {
        return !!backend.thumbnails[backend.thumbnailKey(path, size)];
    }

    function thumbnailPending(path, size) {
        return !!backend._thumbIds[backend.thumbnailKey(path, size)];
    }

    // A file under another name is the same picture: it shows until it is asked anew.
    function carry(from, to) {
        const prefix = from + "|";
        for (const made of [backend.earlier, backend.thumbnails]) for (const key in made)
            if (made[key] && key.startsWith(prefix)) backend.earlier[to + "|" + key.slice(prefix.length)] = made[key];
    }

    // The largest picture there is of a file, to show until the right one is made.
    function largest(path) {
        const prefix = path + "|";
        let size = 0, file = "";
        for (const made of [backend.earlier, backend.thumbnails]) for (const key in made) {
            if (!key.startsWith(prefix) || !made[key]) continue;
            const has = Number(key.slice(prefix.length));
            if (has >= size) { size = has; file = made[key]; }
        }
        return file;
    }

    // Returns true only when a new request was sent, so a delegate that
    // merely joined a view-driven prefetch does not cancel it later.
    function thumbnail(path, size, priority, callback) {
        const key = backend.thumbnailKey(path, size);
        const cached = backend.thumbnails[key];
        if (cached) {
            if (callback) callback(cached);
            return false;
        }
        // A visible request may promote a queued prefetch job. Any other
        // request for a key that is already pending is a duplicate: its
        // callback joins the entry so every waiter hears the same reply.
        const existingId = backend._thumbIds[key];
        if (existingId) {
            const existing = backend._pending[existingId];
            if (existing && (existing.priority || 0) <= (priority || 0)) {
                if (callback) {
                    existing.callbacks.push(callback);
                }
                return false;
            }
        }
        const callbacks = callback ? [callback] : [];
        const fields = { path: path, size: backend.pixels(size), priority: priority || 0 };
        const id = backend._send(Protocol.kinds.thumbnail, fields,
            { path: key, fields: fields, callbacks: callbacks, priority: priority || 0 });
        if (backend._pending[id]) backend._thumbIds[key] = id;
        return true;
    }

    // Cancel one preview when its tile scrolls out of range. The backend may
    // have already answered; the pending check keeps that harmless.
    function cancelThumbnail(path, size) {
        const key = backend.thumbnailKey(path, size);
        const id = backend._thumbIds[key];
        if (!id) return;
        delete backend._thumbIds[key];
        const pending = backend._pending[id];
        if (pending) {
            delete backend._pending[id];
            backend._send(Protocol.kinds.cancel, { cancelId: id });
            backend._dropped(pending.callbacks);
        }
    }

    // A cached file can be pruned while the app is open. Drop the stale path
    // so the next request goes to the backend and gets a fresh render.
    function forgetThumbnail(path, size) {
        const key = backend.thumbnailKey(path, size);
        if (!path || !backend.thumbnails[key]) return;
        delete backend.thumbnails[key];
    }

    // Drop every cached size for one source path, and its first lines, after a
    // manual refresh or a change on the disk.
    function forgetThumbnailsForPath(path) {
        if (!path) return;
        delete backend._glances["text|" + path];
        const prefix = path + "|";
        const next = ({}), old = ({});
        for (const key in backend.thumbnails)
            (key.startsWith(prefix) ? old : next)[key] = backend.thumbnails[key];
        backend.thumbnails = next;
        // the last picture stays until there is a new one
        if (Object.keys(old).length) backend.earlier = Object.assign({}, backend.earlier, old);
    }
    // Files of the open folder have something else in them: { path: true }, or
    // nothing for all of them. Who shows one asks again.
    signal changed(var paths)
    property var _written: ({})
    function noteWritten(path) {
        backend.forgetThumbnailsForPath(path);
        backend._written[path] = true;
        written.restart();
    }
    Timer {
        id: written
        // a file that is still being written is not read over and over
        interval: 300
        onTriggered: {
            const paths = backend._written;
            backend._written = ({});
            for (const path in paths) backend.forgetThumbnailsForPath(path);
            backend.changed(paths);
        }
    }

    // undefined: not refused, only dropped. Who is still on screen asks again.
    function _dropped(waiting) { Qt.callLater(() => { for (const tell of waiting) tell(undefined); }); }

    // Leaving a folder kills the reading that only fills its tiles: the decoders
    // still running, the looks and first lines waited for, and the shapes asked
    // for in batches. One bulk request per lane replaces one cancel line per tile,
    // and the backend drains its queue as well as stopping the jobs. The two lanes
    // are dropped by two lines so an older backend still loses the previews.
    function cancelTileReads() {
        const waiting = [];
        let any = false;
        for (const key of Object.keys(backend._pending)) {
            const pending = backend._pending[key];
            if (pending.kind !== Protocol.kinds.thumbnail) continue;
            waiting.push(...pending.callbacks);
            delete backend._pending[key];
            any = true;
        }
        for (const key of Object.keys(backend._glances)) {
            const glance = backend._glances[key];
            if (!glance.waiting) continue;
            waiting.push(...glance.waiting);
            // an empty list, so the late answer of the dropped request finds
            // nobody to tell and the key is free for the next ask
            glance.waiting = [];
            delete backend._glances[key];
            any = true;
        }
        const facts = [];
        for (const key of Object.keys(backend._pending)) {
            const pending = backend._pending[key];
            if (pending.kind !== Protocol.kinds.stat || !pending.tile) continue;
            if (pending.onFailure) facts.push(pending.onFailure);
            delete backend._pending[key];
            any = true;
        }
        const batches = backend.dropShapes();
        backend._thumbIds = ({});
        if (!any && !batches) return;
        backend._send(Protocol.kinds.cancel, { cancelKind: "thumbnail" });
        backend._send(Protocol.kinds.cancel, { cancelKind: "decor" });
        backend._dropped(waiting);
        Qt.callLater(() => { for (const tell of facts) tell("", Protocol.codes.cancelled); });
    }

    // Issue #9: a source edited outside the app must not keep its old preview
    // for the rest of the session. The map keys carry no file state, so
    // leaving a folder drops the resolved entries. Returning re-asks the
    // backend: unchanged files come back from its validated cache without a
    // decode, and an edited one is served under a new entry name, which also
    // gets past Qt's per-URL image cache.
    function resetThumbnails() {
        // ponytail: starts over past a few thousand, no order of age kept
        const old = Object.keys(backend.earlier).length < 4000 ? backend.earlier : {};
        backend.earlier = Object.assign({}, old, backend.thumbnails);
        backend.thumbnails = ({});
        backend._glances = ({});
    }

    // A write operation. The callback receives (ok, code, message) so the
    // caller can close a dialog or show the failure. onPart hears how far a
    // long one is, from 0 to 1.
    function operation(cmd, fields, callback, onPart) {
        const request = Object.assign({ cmd: cmd }, fields);
        return backend._send(Protocol.kinds.operation, request, { cmd: cmd, callback: callback, onPart: onPart || null });
    }

    // Ask a running operation to stop. Unlike cancel, its callback still runs:
    // the reply says whether it finished first.
    function stop(id) {
        if (backend._pending[id])
            backend._send(Protocol.kinds.cancel, { cancelId: id });
    }

    // Hold a running operation, or let it go on. An older backend does not know
    // either: then nothing can be paused, and nobody is told of an error.
    property bool canPause: true
    function pause(id, callback) { backend._hold(Protocol.kinds.pause, id, callback); }
    function resume(id, callback) { backend._hold(Protocol.kinds.resume, id, callback); }
    function _hold(kind, id, callback) {
        if (!backend.canPause || !backend._pending[id]) return;
        backend._send(kind, { cancelId: id }, { callback: result => callback && callback(result.paused === true || result.resumed === true),
            onFailure: (message, code) => {
                if (code === Protocol.codes.unknownCommand) backend.canPause = false;
                if (callback) callback(false);
            } });
    }

    // A deliberate restart after an update swapped the binary. The exit
    // handler's own restart brings the process back on the new file; the
    // crash counter is reset first so a planned restart is not counted
    // against the restart budget.
    function restart() {
        backend._restarts = 0;
        process.running = false;
    }

    // An update can put new files under a window that is open, whose backend is
    // then the older one and does not know what it is asked. Start the new one,
    // once, and ask it everything that waits. Work on files is never cut short
    // or asked for twice, so while some runs this has to wait.
    property bool _renewed: false
    property bool _renewing: false
    function _renew() {
        if (backend._renewing) return true;
        if (backend._renewed || Object.values(backend._pending).some(pending => pending.kind === Protocol.kinds.operation)) return false;
        console.warn("ryofiles backend is older than the window, starting it again");
        backend._renewed = true;
        backend._renewing = true;
        backend.restart();
        return true;
    }

    // Starting it again did not help: the program on the disk is the old one.
    property bool outdated: false
    // what `files context` answers in "window", so a plan finds its way back
    property string windowToken: ""
    readonly property string outdatedText: I18n.tr("Ryofiles is only partly updated: its helper program is older than this window. Update Ryofiles, or start a source copy with run.sh")
    function _checkAge() {
        backend._send(Protocol.kinds.ping, {}, { callback: result => {
            backend.outdated = result.api < Protocol.apiVersion && !backend._renew();
            backend.canPause = result.api >= 5;
            backend.windowToken = result.window || "";
        } });
    }

    // Only the request that still owns the key may clear it.
    function _clearThumbId(pending, id) {
        if (pending && backend._thumbIds[pending.path] === id)
            delete backend._thumbIds[pending.path];
    }

    function _dispatch(line) {
        const reply = Protocol.parseLine(line);
        if (!reply) return;
        // Id 0 is a protocol notice or an unsolicited event. Neither has a
        // pending request and must never retire one by id lookup.
        if (reply.id === 0) {
            if (reply.event === "dirChanged") {
                backend.dirChanged(reply.path, reply.names, reply.listing, reply.content);
                return;
            }
            if (reply.event === "gitChanged") {
                backend.gitChanged();
                return;
            }
            if (reply.event === "job") {
                // of the plans from before a restart, those nobody listened to are news
                if (reply.old && backend._jobsHeard[reply.job]) return;
                backend._jobsHeard[reply.job] = true;
                backend.jobChanged(reply.job, reply.state);
                return;
            }
            if (reply.event === "progress") {
                const running = backend._pending[reply.request];
                if (running && running.onPart) running.onPart(reply.part, reply.done, reply.total);
                return;
            }
            if (reply.event === "found") {
                const asked = backend._pending[reply.request];
                if (asked && asked.kind === Protocol.kinds.search && asked.onFound) asked.onFound(reply.result);
                return;
            }
            backend.failed(reply.code, reply.error, "protocol");
            return;
        }

        const pending = backend._pending[reply.id];
        const holding = pending && (pending.kind === Protocol.kinds.pause || pending.kind === Protocol.kinds.resume);
        if (pending && reply.code === Protocol.codes.unknownCommand && !holding) {
            if (backend._renew()) return;
            backend.outdated = true;
            reply.error = backend.outdatedText;
        }
        const pendingKind = pending ? pending.kind : "unknown";
        delete backend._pending[reply.id];

        // We forget a preview we cancel, so a stopped one that is still waited for
        // was stopped by the disk for a read the reader pressed: ask it again. The
        // backend holds it until that read is through. The count ends a render that
        // is stopped by its own time limit every time.
        if (pending && !reply.ok && pendingKind === Protocol.kinds.thumbnail && backend._stilled(reply.code)
                && (pending.stalls || 0) < backend.stallsMost) {
            const again = backend._send(Protocol.kinds.thumbnail, pending.fields,
                Object.assign({}, pending, { stalls: (pending.stalls || 0) + 1 }));
            if (backend._thumbIds[pending.path] === reply.id) backend._thumbIds[pending.path] = again;
            return;
        }

        if (!reply.ok) {
            if (pending && pending.onFailure) pending.onFailure(reply.error, reply.code);
            if (holding || pendingKind === Protocol.kinds.cancel || pendingKind === Protocol.kinds.listDir && pending.callback) return;
            if (pendingKind === Protocol.kinds.thumbnail)
                backend._clearThumbId(pending, reply.id);
            // a tile that waits learns there is no picture
            if (pending && pending.callbacks) for (const callback of pending.callbacks) callback("");
            if (pending && pendingKind === Protocol.kinds.operation) {
                if (pending.callback) pending.callback(false, reply.code, reply.error, null, false, "");
                return;
            }
            if (pending)
                backend.failed(reply.code || "backend_error", reply.error || "Backend error", pendingKind);
            return;
        }
        if (!pending) return;

        if (pendingKind === Protocol.kinds.operation) {
            if (pending.callback)
                pending.callback(true, "", "", reply.result, reply.crossDevice, reply.source, reply.notesLost);
            return;
        }

        if (pendingKind === Protocol.kinds.cancel) {
            if (pending.callback) pending.callback(reply.ok);
            return;
        }

        // One validation path for every reply kind. Adding a command needs a
        // name in protocol.js and a validator, not a new branch here.
        const validator = Protocol.validatorFor(pendingKind);
        if (!validator) {
            backend.failed("bad_result", "Unknown reply kind " + pendingKind, pendingKind);
            return;
        }
        const result = validator(reply.result);
        if (!result) {
            if (pending.onFailure) pending.onFailure("Invalid metadata from backend");
            backend.failed("bad_result", "Invalid " + pendingKind + " from backend", pendingKind);
            return;
        }

        if (pendingKind === Protocol.kinds.thumbnail) {
            // An older prefetch reply may arrive after a visible request has
            // replaced the key. Only the owner clears the map entry.
            backend._clearThumbId(pending, reply.id);
            backend.thumbnails[pending.path] = result.file;
            const callbacks = pending.callbacks;
            if (callbacks) {
                for (const callback of callbacks) callback(result.file);
            }
            return;
        }
        if (pendingKind === Protocol.kinds.stat) {
            if (pending.callback) pending.callback(result.stats);
            return;
        }
        if (pendingKind === Protocol.kinds.folderSize) {
            if (pending.callback) pending.callback(result.sizes);
            return;
        }
        if (pendingKind === Protocol.kinds.startPath) {
            if (result.folders && JSON.stringify(result.folders) !== JSON.stringify(backend.folders)) backend.folders = result.folders;
            backend.setsWallpaper = result.wallpaper === true;
            if (pending.callback) pending.callback(result.path);
            return;
        }
        if (pendingKind === Protocol.kinds.listDir || pendingKind === Protocol.kinds.listTrash) {
            if (pending.callback) pending.callback(result.path || pending.path, result.entries, result.stamp);
            else backend.listing(reply.id, result.path || pending.path, result.entries, result.stamp);
            return;
        }
        if (pending.callback) pending.callback(result);
    }
}
