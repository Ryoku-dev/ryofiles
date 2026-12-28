// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Pure parsing and validation of backend replies. No Qt and no process here,
// so the same file can be tested with Node.

// One reply line into a checked envelope, or null when it is not usable.
function parseLine(line) {
    if (typeof line !== "string" || line.length === 0) return null;

    var value;
    try {
        value = JSON.parse(line);
    } catch (error) {
        return null;
    }
    if (!value || typeof value !== "object") return null;
    if (!Number.isInteger(value.id) || value.id < 0) return null;
    // Id 0 is reserved for protocol notices and unsolicited events. Accept
    // only the known shapes, so a forged id cannot retire a pending callback.
    if (value.id === 0) {
        if (value.event === "dirChanged") {
            if (typeof value.path !== "string" || value.path === "") return null;
            const names = [];
            if (Array.isArray(value.names)) {
                for (var i = 0; i < value.names.length; i++) {
                    if (typeof value.names[i] !== "string" || value.names[i] === "") return null;
                    names.push(value.names[i]);
                }
            }
            return {
                id: 0, ok: true, code: "", error: "", source: "", crossDevice: false,
                result: null, event: "dirChanged", path: value.path, names: names,
                listing: value.listing === true, content: value.content === true
            };
        }
        if (value.event === "gitChanged") return { id: 0, ok: true, event: "gitChanged" };
        if (value.event === "job") {
            return typeof value.job === "string" && value.job !== "" && ["planned", "running", "done", "back", "gone"].includes(value.state)
                ? { id: 0, ok: true, event: "job", job: value.job, state: value.state, old: value.old === true } : null;
        }
        if (value.event === "progress") {
            const whole = number => Number.isSafeInteger(number) && number >= 0;
            return whole(value.request) && whole(value.done) && whole(value.total) && value.total > 0
                ? { id: 0, ok: true, event: "progress", request: value.request, part: Math.min(1, value.done / value.total), done: Math.min(value.done, value.total), total: value.total } : null;
        }
        if (value.event === "found") {
            const asked = Number.isSafeInteger(value.request) && value.request > 0;
            const result = asked ? validateSearchResult(value.result) : null;
            return result ? { id: 0, ok: true, event: "found", request: value.request, result: result } : null;
        }
        if (value.ok !== false || value.code !== codes.requestTooLarge) return null;
    }
    if (value.ok !== true
        && (typeof value.code !== "string" || value.code === ""
            || typeof value.error !== "string" || value.error === "")) return null;

    // RF-001: copy and move replies carry a path string, not an object.

    return {
        id: value.id,
        ok: value.ok === true,
        code: typeof value.code === "string" ? value.code : "",
        error: typeof value.error === "string" ? value.error : "",
        source: typeof value.source === "string" ? value.source : "",
        crossDevice: value.crossDevice === true,
        notesLost: value.notesLost === true,
        result: value.result === undefined ? null : value.result
    };
}

// What became of the ask button's press.
function validateJobAskResult(result) {
    if (!result || !["open", "off", "missing", "failed"].includes(result.status)) return null;
    return { status: result.status, said: typeof result.said === "string" ? result.said : "" };
}

// A plan to draw on the files. Its names are as they are: the window escapes them.
function validateJobViewResult(result) {
    const whole = value => Number.isSafeInteger(value) && value >= 0;
    const path = value => typeof value === "string" && value.charAt(0) === "/";
    const text = value => typeof value === "string" ? value : "";
    if (!result || typeof result.id !== "string" || result.id === "" || !["planned", "running", "done", "back"].includes(result.state)
        || !path(result.folder) || !whole(result.total) || !whole(result.left) || !Array.isArray(result.stays) || !result.stays.every(path)
        || !Array.isArray(result.marks) || !result.marks.every(mark => mark && path(mark.path) && ["rename", "move", "trash", "make"].includes(mark.do))) return null;
    return {
        id: result.id, state: result.state, tool: text(result.tool), says: text(result.says), yes: text(result.yes), folder: result.folder,
        total: result.total, frees: whole(result.frees) ? result.frees : 0, left: result.left, stays: result.stays.slice(),
        marks: result.marks.map(mark => ({ path: mark.path, do: mark.do, name: text(mark.name), into: text(mark.into),
            isNew: mark.isNew === true, note: text(mark.note), like: text(mark.like) }))
    };
}

// A listDir result into entries the model can use, or null when malformed.
function validateListResult(result) {
    if (!result || !Array.isArray(result.entries)) return null;

    var entries = [];
    for (var i = 0; i < result.entries.length; i++) {
        var entry = result.entries[i];
        if (!entry || typeof entry.name !== "string" || typeof entry.path !== "string"
            || typeof entry.kind !== "string") return null;
        entries.push({
            name: entry.name, path: entry.path, kind: entry.kind,
            linkKind: typeof entry.linkKind === "string" ? entry.linkKind : ""
        });
        // only a listing that was asked for the dates has them, and then for all
        if (result.dated === true) entries[i].modified = Number(entry.modified) || 0;
    }
    return { path: typeof result.path === "string" ? result.path : "", entries: entries,
        stamp: typeof result.stamp === "string" ? result.stamp : "" };
}

// A recursive search result into entries with their relative paths, or null
// when malformed. Missing optional fields default to false and zero so an
// older reply shape cannot break the search bar.
function validateSearchResult(result) {
    if (!result || !Array.isArray(result.entries)) return null;
    if (typeof result.path !== "string") return null;

    var entries = [];
    for (var i = 0; i < result.entries.length; i++) {
        var entry = result.entries[i];
        if (!entry || typeof entry.name !== "string" || typeof entry.path !== "string"
            || typeof entry.kind !== "string") return null;
        entries.push({
            name: entry.name, path: entry.path, kind: entry.kind,
            linkKind: typeof entry.linkKind === "string" ? entry.linkKind : "",
            relative: typeof entry.relative === "string" ? entry.relative : ""
        });
    }
    return {
        path: result.path,
        entries: entries,
        truncated: result.truncated === true,
        contentSkipped: typeof result.contentSkipped === "number"
            && Number.isInteger(result.contentSkipped) && result.contentSkipped >= 0
            ? result.contentSkipped : 0
    };
}

// A batched stat result into plain rows, or null when malformed.
function validateStatResult(result) {
    if (!result || !Array.isArray(result.stats)) return null;

    var stats = [];
    for (var i = 0; i < result.stats.length; i++) {
        var stat = result.stats[i];
        if (!stat || typeof stat.path !== "string" || typeof stat.size !== "number"
            || typeof stat.modified !== "number") return null;
        stats.push({
            path: stat.path,
            kind: typeof stat.kind === "string" ? stat.kind : "",
            type: typeof stat.type === "string" ? stat.type : "",
            size: stat.size,
            modified: stat.modified,
            owner: typeof stat.owner === "string" ? stat.owner : "",
            group: typeof stat.group === "string" ? stat.group : "",
            permissions: typeof stat.permissions === "string" ? stat.permissions : "",
            mode: typeof stat.mode === "number" ? stat.mode : -1,
            files: typeof stat.files === "number" ? stat.files : 0,
            folders: typeof stat.folders === "number" ? stat.folders : 0,
            target: typeof stat.target === "string" ? stat.target : "",
            targetKind: typeof stat.targetKind === "string" ? stat.targetKind : "",
            disk: typeof stat.disk === "number" ? stat.disk : 0,
            originalPath: typeof stat.originalPath === "string" ? stat.originalPath : "",
            error: typeof stat.error === "string" ? stat.error : ""
        });
    }
    return { stats: stats };
}

// A thumbnail result into a checked path pair, or null when malformed.
function validateThumbnailResult(result) {
    if (!result || typeof result.path !== "string" || result.path === ""
        || typeof result.file !== "string" || result.file === ""
        || !result.file.endsWith(".png")) return null;
    return { path: result.path, file: result.file };
}

// What is in an archive: whole paths, and the totals of all of them.
function validateArchiveResult(result) {
    const size = value => Number.isSafeInteger(value) && value >= -1;
    if (!result || typeof result.path !== "string" || result.path === "" || !Array.isArray(result.entries)
        || !Number.isInteger(result.files) || result.files < 0 || !size(result.size)
        || !result.entries.every(entry => entry && typeof entry.name === "string" && entry.name !== "" && entry.name.charAt(0) !== "/"
            && typeof entry.kind === "string" && size(entry.size))) return null;
    return { path: result.path, files: result.files, size: result.size, partial: result.partial === true,
        entries: result.entries.map(entry => ({ name: entry.name, kind: entry.kind, size: Math.max(0, entry.size) })) };
}

// One file of an archive, where it can be read.
function validateLookResult(result) {
    if (!result || typeof result.path !== "string" || result.path.charAt(0) !== "/" || typeof result.name !== "string" || result.name === "" || typeof result.kind !== "string") return null;
    return { path: result.path, name: result.name, kind: result.kind };
}

// What fills a folder. The largest parts come first; count is how many there are.
function validateSpaceResult(result) {
    const whole = value => Number.isSafeInteger(value) && value >= 0;
    const part = value => value && typeof value.name === "string" && value.name !== "" && !value.name.includes("/") && typeof value.kind === "string"
        && whole(value.size) && whole(value.files) && whole(value.count) && (value.parts === undefined || Array.isArray(value.parts) && value.parts.every(part));
    const file = value => value && typeof value.path === "string" && value.path.charAt(0) === "/" && typeof value.kind === "string" && whole(value.size);
    if (!result || typeof result.path !== "string" || result.path.charAt(0) !== "/" || !["size", "files", "folders", "unread", "apart", "count"].every(name => whole(result[name]))
        || !Array.isArray(result.parts) || !result.parts.every(part) || !Array.isArray(result.largest) || !result.largest.every(file)) return null;
    const told = value => ({ name: value.name, kind: value.kind, most: typeof value.most === "string" ? value.most : "", size: value.size, files: value.files, count: value.count,
        parts: (value.parts || []).map(told) });
    return { path: result.path, size: result.size, files: result.files, folders: result.folders, unread: result.unread, apart: result.apart,
        count: result.count, parts: result.parts.map(told), largest: result.largest.map(_spaceFile) };
}
function _spaceFile(value) {
    return { path: value.path, name: value.path.slice(value.path.lastIndexOf("/") + 1), kind: value.kind, size: value.size, modified: Number(value.modified) || 0 };
}

// Files that are the same byte for byte, two and more to a group.
function validateCopiesResult(result) {
    const whole = value => Number.isSafeInteger(value) && value >= 0;
    if (!result || typeof result.path !== "string" || result.path.charAt(0) !== "/" || !whole(result.spare) || !Array.isArray(result.groups)
        || !result.groups.every(group => group && whole(group.size) && Array.isArray(group.files) && group.files.length > 1
            && group.files.every(file => file && typeof file.path === "string" && file.path.charAt(0) === "/" && typeof file.kind === "string"))) return null;
    return { path: result.path, spare: result.spare, groups: result.groups.map(group => ({ size: group.size,
        files: group.files.map(file => _spaceFile(Object.assign({}, file, { size: group.size }))) })) };
}

// Which of the files that were asked about are the same byte for byte.
function validateAlikeResult(result) {
    if (!result || !Array.isArray(result.groups) || !result.groups.every(group => Array.isArray(group) && group.length > 1
        && group.every(path => typeof path === "string" && path.charAt(0) === "/"))) return null;
    return { groups: result.groups.map(group => group.slice()) };
}

// What a repository says about its files. An empty root is no repository.
function validateGitStatusResult(result) {
    const whole = value => Number.isInteger(value) && value >= 0;
    const how = value => ["changed", "new", "gone", "moved", "clash"].includes(value) ? value : "";
    if (!result || typeof result.path !== "string" || result.path === "" || typeof result.root !== "string"
        || result.root !== "" && result.root.charAt(0) !== "/" || typeof result.inside !== "string" || typeof result.branch !== "string"
        || !whole(result.ahead) || !whole(result.behind) || !Array.isArray(result.entries)
        || !result.entries.every(entry => entry && typeof entry.name === "string" && entry.name !== "" && entry.name.charAt(0) !== "/"
            && typeof entry.kind === "string" && how(entry.staged) + how(entry.work) !== "")) return null;
    return {
        path: result.path, root: result.root, inside: result.inside, branch: result.branch,
        detached: result.detached === true, upstream: result.upstream === true, ahead: result.ahead, behind: result.behind,
        partial: result.partial === true,
        entries: result.entries.map(entry => ({ name: entry.name, from: typeof entry.from === "string" ? entry.from : "",
            kind: entry.kind, staged: how(entry.staged), work: how(entry.work) }))
    };
}

// The lines of a file that went and came, in coloured pieces like readText's.
function validateGitDiffResult(result) {
    const whole = value => value === undefined || Number.isInteger(value) && value >= 0;
    if (!result || typeof result.name !== "string" || !whole(result.added) || !whole(result.removed) || !Array.isArray(result.lines)
        || !result.lines.every(line => line && [" ", "+", "-", "@"].includes(line.sign) && whole(line.old) && whole(line.new)
            && Array.isArray(line.pieces) && line.pieces.every(piece => typeof piece === "string" && piece.length > 1))) return null;
    return { name: result.name, added: result.added || 0, removed: result.removed || 0, binary: result.binary === true, partial: result.partial === true,
        lines: result.lines.map(line => ({ sign: line.sign, old: line.old || 0, now: line.new || 0, pieces: line.pieces })) };
}

// The branches of a repository, the last used first.
function validateGitBranchesResult(result) {
    if (!result || !Array.isArray(result.branches) || !result.branches.every(one => one && typeof one.name === "string" && one.name !== "")) return null;
    return { branches: result.branches.map(one => ({ name: one.name, when: Number(one.when) || 0, words: typeof one.words === "string" ? one.words : "", remote: one.remote === true })) };
}

// Programs that wait for the reader's word mean nothing was done.
function validateGitDoneResult(result) {
    if (!result || result.programs !== undefined && !(Array.isArray(result.programs) && result.programs.every(name => typeof name === "string"))) return null;
    return { commit: typeof result.commit === "string" ? result.commit : "", programs: result.programs || [],
        said: typeof result.said === "string" ? result.said : "" };
}

// A whole file for the editor. One that keeps a secret comes without its words.
function validateEditTextResult(result) {
    if (!result || typeof result.path !== "string" || result.path === "" || typeof result.text !== "string") return null;
    const form = ["code", "markdown", "secret"].includes(result.form) ? result.form : "text";
    if (form !== "secret" && (typeof result.stamp !== "string" || result.stamp === "")) return null;
    return {
        path: result.path,
        form: form,
        language: typeof result.language === "string" ? result.language : "",
        text: result.text,
        stamp: result.stamp || "",
        tidy: result.tidy === true,
        writable: result.writable === true
    };
}

function validateSaveTextResult(result) {
    return result && typeof result.path === "string" && typeof result.stamp === "string" && result.stamp !== ""
        ? { path: result.path, stamp: result.stamp } : null;
}

function validateInkTextResult(result) {
    const pieces = list => Array.isArray(list) && list.every(piece => typeof piece === "string" && piece.length > 1);
    return result && Number.isInteger(result.from) && Array.isArray(result.lines) && result.lines.every(pieces)
        ? { from: result.from, lines: result.lines } : null;
}

// A readText result, or null when malformed. A piece is a string whose first
// character names its kind, so one that is empty cannot be drawn.
function validateReadTextResult(result) {
    if (!result || typeof result.path !== "string" || result.path === "" || !Array.isArray(result.lines)) return null;
    const pieces = list => Array.isArray(list) && list.every(piece => typeof piece === "string" && piece.length > 1);
    const lines = list => Array.isArray(list) && list.every(pieces);
    if (!lines(result.lines)) return null;
    const blocks = Array.isArray(result.blocks) ? result.blocks : [];
    for (const block of blocks) {
        if (!block || typeof block.kind !== "string"
            || (block.pieces !== undefined && !pieces(block.pieces))
            || (block.lines !== undefined && !lines(block.lines))
            || (block.rows !== undefined && !(Array.isArray(block.rows) && block.rows.every(lines)))) return null;
    }
    return {
        path: result.path,
        form: ["code", "markdown", "secret"].includes(result.form) ? result.form : "text",
        language: typeof result.language === "string" ? result.language : "",
        lines: result.lines,
        blocks: blocks,
        tidied: result.tidied === true,
        partial: result.partial === true
    };
}

// A look into a folder, for its icon: how much is inside and what looks out.
function validatePeekResult(result) {
    if (!result || typeof result.path !== "string" || result.path === ""
        || !Number.isInteger(result.count) || result.count < 0
        || !Array.isArray(result.cards)
        || !result.cards.every(card => card && typeof card.path === "string" && card.path.charAt(0) === "/" && typeof card.kind === "string")) return null;
    return { path: result.path, count: result.count, more: result.more === true,
        cards: result.cards.slice(0, 3).map(card => ({ path: card.path, kind: card.kind })) };
}

// The sizes of pictures, read from their headers. Zero means nobody could tell.
function validateShapesResult(result) {
    if (!result || !Array.isArray(result.shapes)) return null;
    const whole = value => Number.isInteger(value) && value >= 0;
    if (!result.shapes.every(shape => shape && typeof shape.path === "string" && whole(shape.width) && whole(shape.height))) return null;
    return { shapes: result.shapes.map(shape => ({ path: shape.path, width: shape.width, height: shape.height })) };
}

// The disk a folder is on, and what has lain in that folder for a month.
function validateOverviewResult(result) {
    const size = value => typeof value === "number" && Number.isFinite(value) && value >= 0;
    if (!result || typeof result.path !== "string" || !size(result.total) || !size(result.free) || !result.old
        || !Number.isInteger(result.old.count) || result.old.count < 0 || !size(result.old.size) || !Array.isArray(result.old.largest)
        || !result.old.largest.every(file => file && typeof file.path === "string" && file.path.charAt(0) === "/" && typeof file.kind === "string" && size(file.size))
        || !Array.isArray(result.newest)
        || !result.newest.every(file => file && typeof file.path === "string" && file.path.charAt(0) === "/" && typeof file.kind === "string" && Number.isInteger(file.modified))) return null;
    return { path: result.path, total: result.total, free: result.free, looked: result.looked !== false,
        newest: result.newest.slice(0, 6).map(file => ({ path: file.path, kind: file.kind, modified: file.modified })),
        old: { count: result.old.count, size: result.old.size, largest: result.old.largest.slice(0, 8).map(file => ({ path: file.path, kind: file.kind, size: file.size })) } };
}

// A mediaInfo result into plain numbers and EXIF text, or null when
// malformed. Missing EXIF fields default to empty and orientation 1 so an
// older reply shape cannot break the preview pane.
function validateMediaInfoResult(result) {
    if (!result || typeof result.path !== "string" || result.path === ""
        || typeof result.width !== "number" || !Number.isInteger(result.width) || result.width < 0
        || typeof result.height !== "number" || !Number.isInteger(result.height) || result.height < 0
        || typeof result.duration !== "number" || !Number.isFinite(result.duration)
        || result.duration < 0) return null;
    const exif = result.exif && typeof result.exif === "object" ? result.exif : {};
    const orientation = typeof exif.orientation === "number"
        && Number.isInteger(exif.orientation) && exif.orientation >= 1 && exif.orientation <= 8
        ? exif.orientation : 1;
    return {
        path: result.path,
        width: result.width,
        height: result.height,
        duration: result.duration,
        exif: {
            make: typeof exif.make === "string" ? exif.make : "",
            model: typeof exif.model === "string" ? exif.model : "",
            date: typeof exif.date === "string" ? exif.date : "",
            orientation: orientation
        }
    };
}

// Reject a malformed reply here so the sidebar never renders a row that
// cannot be named, navigated or acted on. An older backend omits mounted,
// removable and unmountable, so a path still implies a mounted row but no
// device actions are offered.
var deviceKinds = ["computer", "partition", "ssd", "hdd", "drive"];

function validateDevicesResult(result) {
    if (!result || !Array.isArray(result.devices)) return null;
    const out = [];
    for (const item of result.devices) {
        if (!item || typeof item.name !== "string" || item.name === ""
            || typeof item.path !== "string") return null;
        const mounted = item.mounted === undefined ? true : item.mounted === true;
        if (mounted && item.path === "") return null;
        if (mounted && item.path.charAt(0) !== "/") return null;
        if (!mounted && item.path !== "") return null;
        const device = typeof item.device === "string" ? item.device : "";
        if (device !== "" && !device.startsWith("/dev/")) return null;
        if (!mounted && device === "") return null;
        out.push({
            name: item.name,
            label: typeof item.label === "string" ? item.label : "",
            path: item.path,
            kind: deviceKinds.indexOf(item.kind) >= 0 ? item.kind : "drive",
            size: typeof item.size === "string" ? item.size : "",
            free: typeof item.free === "string" ? item.free : "",
            device: device,
            id: typeof item.id === "string" ? item.id : "",
            mounted: mounted,
            removable: item.removable === true,
            unmountable: item.unmountable === true
        });
    }
    return out;
}

// A mount or eject reply refreshes the sidebar and carries the mount point
// after a mount.
function validateDeviceActionResult(result) {
    if (!result || !Array.isArray(result.devices)) return null;
    if (result.path !== undefined && typeof result.path !== "string") return null;
    const devices = validateDevicesResult({ devices: result.devices });
    if (!devices) return null;
    const path = typeof result.path === "string" ? result.path : "";
    if (path !== "" && path.charAt(0) !== "/") return null;
    return { path: path, devices: devices };
}

// Recursive folder sizes into plain rows, or null when malformed.
function validateFolderSizeResult(result) {
    if (!result || !Array.isArray(result.sizes)) return null;

    var sizes = [];
    for (var i = 0; i < result.sizes.length; i++) {
        var size = result.sizes[i];
        if (!size || typeof size.path !== "string" || typeof size.size !== "number"
            || typeof size.files !== "number" || typeof size.folders !== "number") return null;
        sizes.push({
            path: size.path,
            size: size.size,
            files: size.files,
            folders: size.folders,
            error: typeof size.error === "string" ? size.error : ""
        });
    }
    return { sizes: sizes };
}

// The virtual location of the merged Trash view. It is a protocol token the
// backend echoes back as the listing path, never a filesystem path; the Go
// side keeps the identical constant.
var trashLocation = "trash:";

// The folder to open with, or null when malformed. Same shape as the trash
// path: the backend owns the pick, the frontend only navigates there.
function validateStartPathResult(result) {
    if (!result || typeof result.path !== "string" || result.path === "") return null;
    const known = result.folders || {};
    if (!folderNames.every(name => typeof known[name] === "string" && known[name].charAt(0) === "/")) return { path: result.path };
    return { path: result.path, folders: foldersBy(name => known[name]), wallpaper: result.wallpaper === true };
}
// the folders the window has a place for, by what they are called in English
var folderNames = ["Desktop", "Documents", "Downloads", "Music", "Pictures", "Videos"];
function foldersBy(where) { return folderNames.reduce((all, name) => { all[name] = where(name); return all; }, {}); }

// A watchDir or unwatchDir reply reports whether a folder is being watched.
function validateWatchResult(result) {
    if (!result || typeof result.path !== "string"
        || typeof result.watching !== "boolean") return null;
    return { path: result.path, watching: result.watching };
}

// A pause reply says whether the job is paused now; a resume reply whether it
// was and goes on.
function validatePauseResult(result) {
    if (!result || typeof result.paused !== "boolean") return null;
    return { paused: result.paused };
}

function validateResumeResult(result) {
    if (!result || typeof result.resumed !== "boolean") return null;
    return { resumed: result.resumed };
}

// A cancel reply must say whether it stopped anything.
function validateCancelResult(result) {
    if (!result || typeof result.stopped !== "boolean") return null;
    return { stopped: result.stopped };
}

function validatePermissionsResult(result) {
    if (!result || typeof result.path !== "string" || result.path === ""
        || typeof result.permissions !== "string"
        || typeof result.mode !== "number" || !Number.isInteger(result.mode)
        || result.mode < 0 || result.mode > 0o777) return null;
    return {
        path: result.path,
        permissions: result.permissions,
        mode: result.mode
    };
}

function validateClipboardStateResult(result) {
    if (!result || typeof result.available !== "boolean") return null;
    return { available: result.available };
}

function validateClipboardResult(result) {
    if (!result || typeof result.available !== "boolean"
        || typeof result.own !== "boolean"
        || typeof result.hasFiles !== "boolean") return null;
    var mode = result.mode === "copy" || result.mode === "cut" ? result.mode : "";
    var paths = [];
    if (Array.isArray(result.paths)) {
        for (var i = 0; i < result.paths.length; i++) {
            if (typeof result.paths[i] !== "string" || result.paths[i] === "") return null;
            paths.push(result.paths[i]);
        }
    }
    if (result.hasFiles && (!mode || !paths.length)) return null;
    return {
        available: result.available,
        own: result.own,
        hasFiles: result.hasFiles,
        mode: mode,
        paths: paths,
        error: typeof result.error === "string" ? result.error : ""
    };
}

// A JS string counts UTF-16 code units. One unit maps to at most three UTF-8
// bytes (RFC 3629), so this cap guarantees a line stays below the backend's
// 4 MiB byte limit without needing a Web API like TextEncoder in QML.
var maxRequestCodeUnits = 1000000;
// The same number as apiVersion in backend/model.go: raise both together.
var apiVersion = 9;
// Metadata is asked for in small batches, so visible rows never wait for all.
var statBatchCodeUnits = 16000;
var codes = { requestTooLarge: "request_too_large", unknownCommand: "unknown_command", changed: "changed", password: "password", noFolder: "no_folder", cancelled: "cancelled" };

function requestFits(line) {
    return typeof line === "string" && line.length <= maxRequestCodeUnits;
}

// A reply with an id at or below the last applied listing is stale. Worker
// completion order is not request order, so the newest request must win.
function isStaleListing(lastId, id) {
    return typeof id !== "number" || id <= lastId;
}

// The reply kinds and their validators, named once. Backend.qml uses these
// for pending entries and dispatch instead of repeating string literals.
var kinds = {
    listDir: "listDir",
    listTrash: "listTrash",
    search: "search",
    watchDir: "watchDir",
    unwatchDir: "unwatchDir",
    watchBeside: "watchBeside",
    stat: "stat",
    folderSize: "folderSize",
    startPath: "startPath",
    thumbnail: "thumbnail",
    mediaInfo: "mediaInfo",
    readText: "readText",
    listArchive: "listArchive",
    lookInto: "lookInto",
    space: "space",
    copies: "copies",
    alike: "alike",
    gitStatus: "gitStatus",
    gitDiff: "gitDiff",
    gitAdd: "gitAdd",
    gitDrop: "gitDrop",
    gitCommit: "gitCommit",
    gitUncommit: "gitUncommit",
    gitBranches: "gitBranches",
    gitSwitch: "gitSwitch",
    gitBranch: "gitBranch",
    editText: "editText",
    saveText: "saveText",
    inkText: "inkText",
    peekFolder: "peekFolder",
    shapes: "shapes",
    overview: "overview",
    devices: "devices",
    mountDevice: "mountDevice",
    unmountDevice: "unmountDevice",
    ejectDevice: "ejectDevice",
    setClipboard: "setClipboard",
    getClipboard: "getClipboard",
    clearClipboard: "clearClipboard",
    jobAsk: "jobAsk",
    jobView: "jobView",
    appsFor: "appsFor",
    operation: "operation",
    ping: "ping",
    cancel: "cancel",
    pause: "pause",
    resume: "resume"
};

// the limits are the ones in backend/openwith.go
var maxAppsForRows = 20;
var maxAppIdChars = 255;
var maxAppNameChars = 4096;
var maxAppIconChars = 512;

function validateAppsForResult(result) {
    if (!result || !Array.isArray(result.apps)) return null;
    const out = [];
    for (const item of result.apps) {
        if (!item || typeof item.id !== "string" || !item.id.endsWith(".desktop")
            || item.id.indexOf("/") >= 0 || item.id.length > maxAppIdChars
            || item.id.charAt(0) === ".") return null;
        if (typeof item.name !== "string" || item.name === ""
            || item.name.length > maxAppNameChars) return null;
        const icon = typeof item.icon === "string" ? item.icon : "";
        if (icon.length > maxAppIconChars) return null;
        out.push({ id: item.id, name: item.name, icon: icon });
        if (out.length >= maxAppsForRows) break;
    }
    return out;
}

// What the backend speaks. One from before the number existed sends none.
function validatePingResult(result) {
    const out = { api: result && Number.isInteger(result.api) ? result.api : 1 };
    // the token the window's plans are asked under
    if (result && typeof result.window === "string" && result.window !== "") out.window = result.window;
    return out;
}

function validatorFor(kind) {
    if (kind === kinds.ping) return validatePingResult;
    if (kind === kinds.listDir) return validateListResult;
    if (kind === kinds.jobAsk) return validateJobAskResult;
    if (kind === kinds.jobView) return validateJobViewResult;
    if (kind === kinds.listTrash) return validateListResult;
    if (kind === kinds.search) return validateSearchResult;
    if ([kinds.watchDir, kinds.unwatchDir, kinds.watchBeside].includes(kind)) return validateWatchResult;
    if (kind === kinds.stat) return validateStatResult;
    if (kind === kinds.folderSize) return validateFolderSizeResult;
    if (kind === kinds.startPath) return validateStartPathResult;
    if (kind === kinds.cancel) return validateCancelResult;
    if (kind === kinds.pause) return validatePauseResult;
    if (kind === kinds.resume) return validateResumeResult;
    if (kind === kinds.thumbnail) return validateThumbnailResult;
    if (kind === kinds.mediaInfo) return validateMediaInfoResult;
    if (kind === kinds.readText) return validateReadTextResult;
    if (kind === kinds.listArchive) return validateArchiveResult;
    if (kind === kinds.lookInto) return validateLookResult;
    if (kind === kinds.space) return validateSpaceResult;
    if (kind === kinds.copies) return validateCopiesResult;
    if (kind === kinds.alike) return validateAlikeResult;
    if (kind === kinds.gitStatus) return validateGitStatusResult;
    if (kind === kinds.gitDiff) return validateGitDiffResult;
    if (kind === kinds.gitBranches) return validateGitBranchesResult;
    if ([kinds.gitAdd, kinds.gitDrop, kinds.gitCommit, kinds.gitUncommit, kinds.gitSwitch, kinds.gitBranch].includes(kind)) return validateGitDoneResult;
    if (kind === kinds.editText) return validateEditTextResult;
    if (kind === kinds.saveText) return validateSaveTextResult;
    if (kind === kinds.inkText) return validateInkTextResult;
    if (kind === kinds.peekFolder) return validatePeekResult;
    if (kind === kinds.shapes) return validateShapesResult;
    if (kind === kinds.overview) return validateOverviewResult;
    if (kind === kinds.devices) return validateDevicesResult;
    if (kind === kinds.appsFor) return validateAppsForResult;
    if (kind === kinds.mountDevice || kind === kinds.unmountDevice || kind === kinds.ejectDevice) return validateDeviceActionResult;
    if (kind === kinds.setClipboard) return validateClipboardStateResult;
    if (kind === kinds.getClipboard) return validateClipboardResult;
    if (kind === kinds.clearClipboard) return validateClipboardStateResult;
    return null;
}

// Node loads this file as CommonJS; QML sees the top-level functions.
if (typeof module !== "undefined" && module.exports) {
    module.exports = {
        parseLine: parseLine,
        apiVersion: apiVersion,
        validatePingResult: validatePingResult,
        validateJobAskResult: validateJobAskResult,
        validateJobViewResult: validateJobViewResult,
        validateListResult: validateListResult,
        validateSearchResult: validateSearchResult,
        validateWatchResult: validateWatchResult,
        validateStatResult: validateStatResult,
        validateFolderSizeResult: validateFolderSizeResult,
        validateStartPathResult: validateStartPathResult,
        validateCancelResult: validateCancelResult,
        validatePauseResult: validatePauseResult,
        validateResumeResult: validateResumeResult,
        validateThumbnailResult: validateThumbnailResult,
        validateMediaInfoResult: validateMediaInfoResult,
        validateReadTextResult: validateReadTextResult,
        validateArchiveResult: validateArchiveResult,
        validateSpaceResult: validateSpaceResult,
        validateCopiesResult: validateCopiesResult,
        validateAlikeResult: validateAlikeResult,
        validateGitStatusResult: validateGitStatusResult,
        validateGitDiffResult: validateGitDiffResult,
        validateGitDoneResult: validateGitDoneResult,
        validateGitBranchesResult: validateGitBranchesResult,
        validateLookResult: validateLookResult,
        validateEditTextResult: validateEditTextResult,
        validateSaveTextResult: validateSaveTextResult,
        validateInkTextResult: validateInkTextResult,
        validatePeekResult: validatePeekResult,
        validateShapesResult: validateShapesResult,
        validateOverviewResult: validateOverviewResult,
        validateDevicesResult: validateDevicesResult,
        validateAppsForResult: validateAppsForResult,
        validateDeviceActionResult: validateDeviceActionResult,
        validatePermissionsResult: validatePermissionsResult,
        validateClipboardStateResult: validateClipboardStateResult,
        validateClipboardResult: validateClipboardResult,
        kinds: kinds,
        codes: codes,
        trashLocation: trashLocation,
        requestFits: requestFits,
        maxRequestCodeUnits: maxRequestCodeUnits,
        statBatchCodeUnits: statBatchCodeUnits,
        validatorFor: validatorFor,
        isStaleListing: isStaleListing
    };
}
