// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// The files of one folder on their sheet: as tiles in rows that fill the width,
// as a list, or under the days they changed. Only what is on screen, and a bit
// around it, exists. A file keeps its item for as long as it is there, so a new
// size, order or view is a move and never a jump.
import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/board.js" as Plan
import "lib/files.js" as Files
import "lib/git.js" as Git
import "lib/prefetch.js" as Prefetch

Flickable {
    id: board

    required property FileDrag transfer
    property var entries: []
    // sets of paths
    property var marked: new Set()
    property var cut: new Set()
    // A job drawn on the files, or null: { groups, marks, pale } as lib/job.js
    // answers them. entries are then in its order.
    property var drawn: null
    onDrawnChanged: { _drew = true; _soon(); }
    // headings wait until the files have left their place
    property bool _drew: false
    property real _settled: 1
    // what git says about them, name to state
    property var signs: ({})
    function _sign(entry) { return board.places ? "" : Git.markOf(board.signs, entry.name); }
    // How many caption lines the tiles make room for: a smaller copy has its name
    // and its limit, and a file that goes may say what it is the same as.
    readonly property int saying: {
        const marks = board.drawn ? board.drawn.marks : null;
        if (!marks) return 0;
        let lines = 0;
        for (const path in marks) {
            if (marks[path].do === "make" || marks[path].do === "trash" && board._said(marks[path])) return 2;
            if (!lines && (marks[path].fresh || board._said(marks[path]))) lines = 1;
        }
        return lines;
    }
    function _said(mark) {
        if (mark.do === "make") return "+ " + mark.name;
        const words = [];
        // on a line the folder follows the name anyway
        if (mark.under && !board.listed) words.push(I18n.tr("in %1").arg(mark.under));
        if (mark.do === "trash" && mark.note) words.push(mark.note);
        return words.join(", ");
    }
    function _tellJob(tile, path) {
        const mark = board.drawn && board.drawn.marks[path];
        tile.fresh = mark ? mark.fresh || "" : "";
        tile.said = mark && !board.places ? board._said(mark) : "";
        tile.made = !!mark && mark.do === "make";
        tile.limit = tile.made && !board.places && mark.note ? mark.note : "";
        tile.goes = !!mark && mark.do === "trash";
        tile.pale = !!board.drawn && !!board.drawn.pale[path];
    }
    onSignsChanged: { for (const path in _tiles) _tiles[path].mark = board._sign(_tiles[path].modelData) }
    // 0 tiles, above 0 a list, Config.daysLayout days
    property int layout: 0
    // knows about files by lookup(path) and dateOf(file); newFacts tells there is more
    property var facts: null
    function statOf(path) { return board.facts ? board.facts.lookup(path) : undefined; }
    property int newFacts: 0
    // search results say where they lie
    property bool places: false
    property real footRoom: 0
    // the height all files shall fit in; 0: they have the size the reader chose
    property real fit: 0
    // while the window itself changes size files are put, not moved
    property real windowWidth: 0
    // nothing is asked of the disk for a sheet that is on its way out
    property bool live: true
    signal opened(string path)
    signal picked(string path, int modifiers)
    signal contextRequested(string path, var source, real x, real y)

    readonly property int count: entries.length
    readonly property bool listed: layout > 0
    readonly property bool dated: layout === Config.daysLayout
    readonly property bool narrow: width < 600
    // the names need all there is, and a job more than the date does
    readonly property bool slim: width < 340 || board.narrow && board.drawn !== null
    // a wide list has two files to a line, and no room to name their kind
    readonly property bool twice: width >= 1360
    readonly property bool brief: twice && width < 1700
    property var plan: ({ cells: [], rows: [], heads: [], height: 0 })
    // how wide a sign of a name is, near enough to say which names are long
    FontMetrics { id: letters; font.family: Lithic.font.sans; font.pixelSize: Config.viewMetrics.labelSize }
    readonly property real letter: letters.advanceWidth("abcdefghijklmnopqrstuvwxyz 0123456789.-") / 39 * 1.04
    // how wide the kind, the size and the date of a file in the list stand
    readonly property var known: {
        const date = Math.max(150, dates.room);
        return board.slim ? [0, 0, 0] : board.narrow ? [0, 0, date] : [board.brief ? 0 : 110, 100, date];
    }
    DateRoom {
        id: dates
        typeRole: "monoSm"
        font.pixelSize: 11
        words: [I18n.tr("Today") + ", ", I18n.tr("Yesterday") + ", "]
    }
    onKnownChanged: { for (const path in _tiles) _tiles[path].known = board.known; }
    readonly property var look: {
        const m = Config.viewMetrics;
        const z = m.imageSize / 117, l = 0.7 + 0.3 * z;
        const look = {
            // the months on the scroll bar need the last pixels
            width: board.width - 4, inset: 20, gap: 16, tall: 122 * z, tallest: 158 * z, least: 9.2 * m.labelSize, top: 18,
            name: 6, foot: 8 + m.labelLine + m.captionLine * (board.places ? 1 : board.saying), between: 14, head: 30, after: 2, label: m.labelLine,
            line: Math.round(36 * l), step: Math.round(36 * l) + 1, thumb: [32 * l, 24 * l], across: board.twice ? 2 : 1,
            facts: board.slim ? 0 : board.known.reduce((sum, width) => sum + width, 10)
        };
        if (board.fit > 0) {
            look.tall = Plan.fitting(board.entries.map(board._ratio), look, board.fit);
            look.tallest = look.tall * 1.2;
            // what they leave lies above and below them alike
            look.top += Math.max(0, board.fit - Plan.tiles(board.entries.map(board._ratio), look).height) / 2;
        }
        return look;
    }

    boundsBehavior: Flickable.StopAtBounds
    contentWidth: width
    contentHeight: plan.height + footRoom

    // ── what lies where ──
    property var _tiles: ({})
    property var _at: ({})
    // spare tiles, those that drew a folder apart: its art is the most work
    property var _pool: [[], []]
    property bool _stale: true
    property bool _laying: false
    // the files lie under their days, so more facts change nothing
    property bool _days: false
    property real _lastWidth: 0
    readonly property string _move: Clock.name()

    onEntriesChanged: _soon()
    onLookChanged: _soon()
    onLayoutChanged: _soon()
    onNewFactsChanged: if (listed) _tell(); else if (dated && !board._days) _soon()
    onMarkedChanged: { for (const path in _tiles) _tiles[path].isSelected = marked.has(path); _note(); }
    onCutChanged: { for (const path in _tiles) _tiles[path].carried = cut.has(path) }
    onContentYChanged: { _note(); _follow(); }
    onHeightChanged: { _keep(held); _follow(); }
    Component.onDestruction: Clock.stop(_move)

    function _soon() {
        board._stale = true;
        Qt.callLater(board.flush);
    }
    // The chosen file, for as long as the reader has it on screen: it is still
    // there when the window or the size of the files changes.
    property string held: ""
    function _note() {
        if (board._stale) return;
        const path = board.marked.size === 1 ? board.marked.values().next().value : "";
        const cell = path ? board.plan.cells[board._at[path]] : undefined;
        board.held = cell && cell.y + cell.h > board.contentY && cell.y < board.contentY + board.height - board.footRoom ? path : "";
    }
    function _keep(path) {
        if (!board._stale && path && board._at[path] !== undefined) board.positionViewAtIndex(board._at[path], GridView.Contain);
        if (!board._stale) board.held = path;
    }
    function flush() {
        if (board._stale && board.width > 0) board._lay({});
    }

    // ── a big folder laid in pieces ──
    // This frame places the files that stand near the screen, the frames after it
    // the rest, about 6 ms of work in each. _whole() finishes the sheet in the
    // call of anyone who reaches past what is placed.
    property var _build: null
    Timer {
        id: builder
        objectName: "sheetBuilder"
        interval: 8
        repeat: true
        onTriggered: {
            board._rest();
            if (board._build) return;
            builder.stop();
            // what lies around the screen may reach further now; the rest rises as it began
            surroundings.near = Plan.span(board.plan.rows, board.contentY - board.height * 0.6, board.contentY + board.height * 1.6);
            surroundings.restart();
        }
    }
    function _break() {
        builder.stop();
        board._build = null;
    }
    function _whole() {
        if (board._build) board._rest(Infinity);
    }
    // min: place until the sheet is that high, or the folder ends
    function _rest(min) {
        const part = board._build;
        if (!part) return;
        const files = part.files, look = part.look, out = part.out, marks = part.marks;
        const letter = board.letter, wide = board.width, rtl = I18n.rtl;
        const began = Date.now();
        while (part.left < files.length) {
            const to = Math.min(files.length, part.fed + (part.fed ? 700 : 120));
            for (let i = part.done; i < to; i++) {
                const file = files[i];
                part.ratios[i] = board._ratio(file);
                look.names[i] = (marks[file.path] && marks[file.path].fresh || Files.fileName(file)).length * letter;
            }
            part.done = to;
            const went = Plan.onward(out, part.ratios.slice(part.left, to), look, part.y, part.left, to >= files.length);
            for (let i = part.left; i < went.left; i++) {
                const cell = out.cells[i];
                if (rtl) {
                    cell.x = wide - cell.x - cell.w;
                    cell.ax = cell.w - cell.ax - cell.aw;
                    cell.nx = cell.w - cell.nx - cell.nw;
                }
                part.at[files[i].path] = i;
            }
            part.y = went.y;
            part.left = went.left;
            part.fed = to;
            if (min === undefined ? Date.now() - began > 6 : part.y >= min) break;
        }
        if (part.left < files.length) return;
        board._build = null;
        board.plan = { cells: out.cells, rows: out.rows, heads: out.heads, height: Math.max(0, part.y) };
    }
    // where a file lies on the sheet, for the marks of the scroll bar
    function placeOf(index) {
        const cell = board.plan.cells[index];
        // asked by a binding, so it lays nothing: until the rest is there, the share of files
        return cell ? cell.y : board.plan.height * index / Math.max(1, board.entries.length);
    }

    function _ratio(entry) {
        const shape = Backend.shapes[entry.path];
        const kind = Files.artKind(entry);
        return kind === "image" || kind === "video" || kind === "document"
            ? Plan.ratio(shape ? shape.width : 0, shape ? shape.height : 0, kind) : Plan.shapeOf(kind);
    }
    // asked at one of two sizes, so a tile that grows a little keeps its picture
    function pictureSize(entry) { return Math.round(board.look.tallest * (board._ratio(entry) > 1.6 ? 2.8 : 1.6)); }

    function _title(group) {
        const words = Qt.locale();
        return group.kind === "today" ? I18n.tr("Today") : group.kind === "yesterday" ? I18n.tr("Yesterday")
            : !group.when ? I18n.tr("Unknown date")
            : group.when.toLocaleDateString(words, group.kind === "day" ? "dddd d MMMM" : group.kind === "month" ? "MMMM" : "MMMM yyyy");
    }

    // how: { fresh: another folder, quiet: nothing rises, born: { path: file } }.
    // Returns the tiles that were born with the places they go to.
    function _lay(how) {
        const held = board.held;
        board._stale = false;
        const files = board.entries;
        const marks = board.drawn ? board.drawn.marks : {};
        const piece = how.fresh && files.length > 500 && !board.listed && !board.drawn && !board.dated && board.fit <= 0;
        const ratios = piece ? null : files.map(board._ratio);
        const look = board.listed ? board.look : Object.assign({ names: piece ? [] : files.map(file => (marks[file.path] && marks[file.path].fresh || Files.fileName(file)).length * board.letter), deep: piece ? false : files.some(file => marks[file.path] && marks[file.path].fresh) }, board.look);
        const resized = board.windowWidth !== board._lastWidth;
        board._lastWidth = board.windowWidth;
        const old = board.plan;
        // what the reader looks at stays where it is when files above it change
        const top = Math.max(0, board.contentY);
        const anchor = !how.fresh && top > 0 ? Plan.span(old.rows, top + 8, top + 8).first : -1;
        const anchored = anchor >= 0 ? Object.keys(board._at).find(path => board._at[path] === anchor) : undefined;
        const from = anchored !== undefined ? old.cells[anchor].y - top : 0;

        // the groups of a job stand where the days would
        const groups = board.drawn && board.drawn.groups
            && board.drawn.groups.reduce((sum, group) => sum + group.count, 0) === files.length
            ? board.drawn.groups.map(group => {
                const title = group.kind === "trash" ? I18n.tr("To the Trash") : group.kind === "stay" ? I18n.tr("Stays here") : group.title;
                return { title: title, count: group.count, isNew: group.isNew, alone: group.kind === "stay",
                    wide: heading.advanceWidth(title + (group.isNew ? "  " + I18n.tr("New") : "")) };
            }) : null;
        let plan = null, at = null;
        board._days = false;
        board._break();
        if (piece) {
            const part = board._build = { files: files, look: look, marks: marks, ratios: [], at: at = {},
                out: { cells: [], rows: [], heads: [], height: 0 }, y: look.top, left: 0, fed: 0, done: 0 };
            board._laying = true;
            board._rest(board.height * 1.6 + look.top);
            if (board._build) builder.restart();
            else builder.stop();
            // the bar and the wheel need a height now: as if the rest were like what is laid
            plan = !board._build ? board.plan : { cells: part.out.cells, rows: part.out.rows, heads: part.out.heads,
                height: look.top + (part.y - look.top) * files.length / Math.max(1, part.left) };
        }
        else if (board.listed) plan = Plan.lines(ratios, look, groups);
        else if (groups) plan = Plan.tiles(ratios, look, groups);
        else if (board._days = board.dated && !!board.facts && files.every(file => board.facts.dateOf(file) !== undefined))
            plan = Plan.tiles(ratios, look, Plan.days(files, board.facts.dateOf, new Date())
                .map(group => { const title = board._title(group); return { title: title, count: group.count, wide: heading.advanceWidth(title) }; }));
        else plan = Plan.tiles(ratios, look);
        if (I18n.rtl && !piece) for (const cell of plan.cells) {
            cell.x = board.width - cell.x - cell.w;
            cell.ax = cell.w - cell.ax - cell.aw;
            cell.nx = cell.w - cell.nx - cell.nw;
        }
        const known = how.fresh ? {} : board._at;
        if (!at) {
            at = {};
            files.forEach((file, i) => at[file.path] = i);
        }
        board._at = at;
        // a shorter sheet moves its own top: the files for that are made below
        board._laying = true;
        board.plan = plan;
        if (how.fresh) board.contentY = 0;
        else if (anchored !== undefined && at[anchored] !== undefined)
            board.contentY = Math.max(0, Math.min(plan.cells[at[anchored]].y - from, board.contentHeight - board.height));
        const were = how.fresh ? undefined : old.cells[known[held]], will = plan.cells[at[held]];
        if (were && will && Math.abs(were.y - top - will.y + board.contentY) > 1) board._keep(held);
        else board._note();
        board._laying = false;

        const moves = [];
        // Over a list of its keys: Qt's for-in now and then loses its place in an
        // object that is deleted from, and files of the last folder stayed here.
        for (const path of Object.keys(board._tiles)) {
            const tile = board._tiles[path];
            const i = at[path];
            if (i === undefined) { board._leave(path, tile, how.fresh); continue; }
            // a sheet that comes back still has its files, dressed and with their pictures
            if (how.fresh) board._wake(tile, true);
            board._dress(tile, files[i], i);
            const to = plan.cells[i];
            if (!how.fresh && tile.cell && !resized && !Plan.same(tile.cell, to)) moves.push([tile, tile.cell, to, path]);
            else tile.place(to);
        }
        const born = board._fill(how, known);
        const drew = board._drew;
        board._drew = false;
        board._settled = 1;
        if (moves.length) Clock.run(board._move, Clock.big, v => {
            if (drew) board._settled = v;
            // one that left the screen meanwhile is another file's by now
            for (const [tile, a, b, path] of moves) if (board._tiles[path] === tile) tile.place(v === 1 ? b : Plan.blend(a, b, v));
        });
        else Clock.stop(board._move);
        board._warm(true);
        return born;
    }

    // Files that got other names keep their tiles, so they glide to their places.
    function became(moved) {
        board._whole();
        const tiles = {}, at = {};
        for (const path in board._at) at[moved[path] || path] = board._at[path];
        for (const path of Object.keys(board._tiles)) {
            const tile = board._tiles[path], to = moved[path];
            tiles[to || path] = tile;
            if (!to) continue;
            Backend.carry(path, to);
            tile.modelData = Object.assign({}, tile.modelData, { path: to, name: to.slice(to.lastIndexOf("/") + 1) });
            tile.fresh = "";
        }
        board._tiles = tiles;
        board._at = at;
    }

    // ── the items ──
    Component { id: maker; FileTile { } }

    function _dress(tile, entry, i) {
        tile.index = i;
        const was = tile.modelData;
        if (!was || was.path !== entry.path || was.name !== entry.name || was.kind !== entry.kind || was.linkKind !== entry.linkKind
            || was.relative !== entry.relative) tile.modelData = entry;
        tile.row = board.listed;
        tile.letter = board.letter;
        tile.known = board.known;
        tile.places = board.places;
        tile.pictureSize = board.pictureSize(entry);
        tile.isSelected = board.marked.has(entry.path);
        tile.carried = board.cut.has(entry.path);
        board._tellJob(tile, entry.path);
        tile.mark = tile.goes ? "trash" : board._sign(entry);
        tile.settle(board.plan.cells[i], board.look.tall);
        if (board.listed) board._state(tile);
    }
    function _state(tile) {
        const stat = board.statOf(tile.modelData.path);
        const peek = Backend.covers[tile.modelData.path];
        const folder = tile.preview.isFolder;
        const when = stat && !stat.error ? Files.when(stat.modified, new Date(), TimeFormat.format) : null;
        tile.facts = [I18n.tr(tile.modelData.detail || ""),
            folder ? (peek ? (peek.peek.count === 1 ? I18n.tr("1 item") : I18n.tr("%1 items").arg(peek.peek.count + (peek.peek.more ? "+" : ""))) : "")
                : stat && !stat.error ? Files.formatSize(stat.size) : "",
            when ? I18n.tr(when.day) + (when.time ? ", " + when.time : "") : ""];
    }
    function _tell() { for (const path in board._tiles) board._state(board._tiles[path]); }

    function _take(i, cell, seen) {
        const entry = board.entries[i];
        const kind = entry.kind === "dir" ? 1 : 0;
        let tile = board._pool[kind].pop() || board._pool[1 - kind].pop();
        if (!tile) {
            tile = maker.createObject(board.contentItem, { transfer: board.transfer, live: Qt.binding(() => board.live) });
            tile.opened.connect(() => board.opened(tile.modelData.path));
            tile.picked.connect(modifiers => board.picked(tile.modelData.path, modifiers));
            tile.contextRequested.connect((source, x, y) => board.contextRequested(tile.modelData.path, source, x, y));
            tile.shaped.connect(ratio => board._learn(tile.modelData, ratio));
        }
        board._wake(tile, seen);
        board._tiles[entry.path] = tile;
        board._dress(tile, entry, i);
        tile.place(cell);
        return tile;
    }
    function _wake(tile, seen) {
        tile.standIn = "";
        tile.priority = seen ? 0 : 1;
        tile.idle = false;
        tile.visible = true;
        tile.opacity = 1;
        tile.scale = 1;
        tile.z = 0;
        tile.pos.rise = 0;
        tile.words = 1;
    }
    function _put(tile) {
        tile.idle = true;
        tile.visible = false;
        // ponytail: a pool of one screen; the rest is made anew
        const pool = board._pool[tile.preview.isFolder ? 1 : 0];
        if (pool.length < 100) pool.push(tile);
        else tile.destroy();
    }
    function _leave(path, tile, atOnce) {
        delete board._tiles[path];
        if (atOnce) return board._put(tile);
        tile.idle = true;
        Clock.run(Clock.name(), [1, 28], v => { tile.opacity = 1 - v; tile.scale = 1 - 0.1 * v; }, () => board._put(tile));
    }

    // Make what should be there; what was not known before comes up from below.
    // As many as a frame has time for come at once, the rest of the screen and
    // then its surroundings a few at a time, so no folder is too full to open.
    property int _risen: 0
    function _fill(how, known) {
        const plan = board.plan;
        const top = board.contentY, tall = Math.max(1, board.height);
        const seen = Plan.span(plan.rows, top, top + tall);
        const near = Plan.span(plan.rows, top - tall * 0.6, top + tall * 1.6);
        const born = [];
        if (how) board._risen = 0;
        const began = Date.now();
        for (let i = seen.first; i <= seen.last; i++) {
            const path = board.entries[i].path;
            const there = board._tiles[path];
            const flies = how && how.born && how.born[path] !== undefined;
            if (there && !(how && how.fresh)) { there.priority = 0; continue; }
            if (!there && !flies && Date.now() - began > (how ? 7 : 12)) continue;
            const tile = there || board._take(i, plan.cells[i], true);
            if (!how || known[path] !== undefined || Clock.still) continue;
            if (flies) {
                tile.standIn = how.born[path].file || "";
                tile.z = 3;
                born.push({ tile: tile, path: path, cell: plan.cells[i] });
            } else if (!how.quiet) board._rise(tile);
        }
        for (const path of Object.keys(board._tiles)) {
            const i = board._at[path];
            // one that is held is the hand's: without it the drag would end
            if (board._tiles[path].hitArea && board._tiles[path].hitArea.pressed) continue;
            if (i === undefined || i < near.first || i > near.last) { board._put(board._tiles[path]); delete board._tiles[path]; }
        }
        surroundings.seen = seen;
        surroundings.near = near;
        surroundings.rise = !!how;
        surroundings.restart();
        return born;
    }
    function _rise(tile) {
        const wait = 0.03 + Math.min(board._risen++, 12) * 0.022;
        tile.opacity = 0;
        tile.pos.rise = 14;
        Clock.run(Clock.name(), Clock.small, v => tile.pos.rise = 14 * (1 - v), null, wait);
        Clock.run(Clock.name(), [1, 26], v => { if (!tile.idle) tile.opacity = v; }, null, wait);
    }
    Timer {
        id: surroundings
        property var seen: null
        property var near: null
        property bool rise: false
        interval: 6
        onTriggered: {
            const began = Date.now();
            const make = (span, first) => {
                for (let i = span.first; i <= span.last; i++) {
                    const entry = board.entries[i];
                    if (!entry || board._tiles[entry.path]) continue;
                    if (Date.now() - began > 4) return false;
                    const tile = board._take(i, board.plan.cells[i], first);
                    if (first && rise && !Clock.still) board._rise(tile);
                }
                return true;
            };
            if (!make(seen, true) || !make(near, false)) restart();
        }
    }
    function _follow() {
        if (board._stale || board._laying) return;
        if (board._build && board.contentY + board.height > board._build.y) board._whole();
        board._fill(null, null);
        board._warm(false);
    }

    // a list says how much is in a folder as soon as that is known
    Connections {
        target: Backend
        enabled: board.listed
        function onCovered(path) { if (board._tiles[path]) board._state(board._tiles[path]); }
    }
    // the desktop went from 12 to 24 hours or back, or to the words of another country
    Connections {
        target: TimeFormat
        enabled: board.listed
        function onIs24hChanged() { board._tell(); }
        function onLocaleChanged() { board._tell(); }
    }

    // The real shape of a film or a page is known once its picture is there. It
    // is for the next time the folder opens: a tile on screen never moves for it.
    function _learn(entry, ratio) {
        const known = Backend.shapes[entry.path];
        if (!(ratio > 0) || known && known.width > 0 && Math.abs(known.width / known.height / ratio - 1) < 0.06) return;
        Backend.shapes[entry.path] = { path: entry.path, width: ratio * 1000, height: 1000, guessed: true };
    }
    // the shapes of the pictures further down, a batch at a time
    property bool _asking: false
    function measure() {
        if (board._asking || !board.live) return;
        const paths = [];
        for (const entry of board.entries) {
            if (entry.kind !== "image" || Backend.shapes[entry.path]) continue;
            paths.push(entry.path);
            if (paths.length === Backend.shapesBatch) break;
        }
        if (!paths.length) return;
        board._asking = true;
        Backend.pictureShapes(paths, stilled => {
            board._asking = false;
            // one that cannot be read is not asked about again, but a read the disk
            // stopped for a press is not an answer
            if (!stilled) for (const path of paths) if (!Backend.shapes[path]) Backend.shapes[path] = { path: path, width: 0, height: 0 };
            // The window had those of the first screens before it opened the
            // folder, so one new plan at the end moves nothing the reader sees.
            if (board.entries.some(entry => entry.kind === "image" && !Backend.shapes[entry.path])) board.measure();
            else return board._soon();
            // what is on screen gets its own shape at once
            if (paths.some(path => board._tiles[path])) board._soon();
        }, true);
    }

    // ── pictures ahead of the reader ──
    property int _heading: 1
    property real _lastY: 0
    property bool _ask: false
    function _warm(anew) {
        board._heading = anew ? 1 : Prefetch.direction(board._lastY, board.contentY, board._heading);
        board._lastY = board.contentY;
        board._ask = true;
    }
    // a throttle and no debounce: a flick keeps warming rows while it moves
    Timer {
        interval: 100
        repeat: true
        running: board.live && board.visible
        onTriggered: {
            if (!board._ask) return;
            board._ask = false;
            board.measure();
            const tall = board.height, top = board.contentY;
            const down = board._heading > 0;
            const span = Plan.span(board.plan.rows, top - tall * (down ? 1 : 3), top + tall * (down ? 4 : 2));
            const seen = Plan.span(board.plan.rows, top, top + tall);
            const want = i => {
                const entry = board.entries[i];
                if (!entry || !Prefetch.eligible(entry.kind)) return;
                const size = board.pictureSize(entry);
                if (!Backend.thumbnailReady(entry.path, size) && !Backend.thumbnailPending(entry.path, size)) Backend.thumbnail(entry.path, size, 1, null);
            };
            for (let i = seen.last + 1; i <= span.last; i++) want(i);
            for (let i = seen.first - 1; i >= span.first; i--) want(i);
        }
    }

    // ── what others ask ──
    function itemAtIndex(index) {
        board.flush();
        if (board._build && board._build.left <= index) board._whole();
        const entry = board.entries[index], near = surroundings.seen;
        // one on screen whose turn has not come yet
        if (entry && !board._tiles[entry.path] && near && index >= near.first && index <= near.last) board._take(index, board.plan.cells[index], true);
        return entry && board._tiles[entry.path] || null;
    }
    function itemAt(x, y) {
        for (const path in board._tiles) {
            const tile = board._tiles[path];
            if (x >= tile.x && x < tile.x + tile.width && y >= tile.y && y < tile.y + tile.height) return tile;
        }
        return null;
    }
    function indexOf(path) {
        if (board._build && board._build.at[path] === undefined) board._whole();
        return board._at[path] === undefined ? -1 : board._at[path];
    }
    readonly property int firstIndex: { void plan; return Math.max(0, Plan.span(plan.rows, contentY + 4, contentY + height).first); }
    readonly property int lastIndex: { void plan; return Plan.span(plan.rows, contentY, contentY + height).last; }

    // Bring a file into sight, clear of the bar at the foot. mode is GridView's.
    function positionViewAtIndex(index, mode) {
        board.flush();
        if (board._build && board._build.left <= index) board._whole();
        const cell = board.plan.cells[index];
        if (!cell) return;
        board.cancelFlick();
        const room = board.height - board.footRoom;
        const top = cell.y - board.look.top / 2, foot = cell.y + cell.h + 8;
        let y = board.contentY;
        if (mode === GridView.Beginning) y = top;
        else if (mode === GridView.Center) y = cell.y + cell.h / 2 - room / 2;
        else if (mode === GridView.End) y = foot - room;
        else if (top < y) y = top;
        else if (foot > y + room) y = Math.min(top, foot - room);
        board.contentY = Math.max(0, Math.min(y, board.contentHeight - board.height));
    }
    // where an arrow key lands from a file
    function step(index, move) {
        board.flush();
        // any key may want a file past what is laid, and a row of a partial
        // plan is not the last row of the folder
        if (board._build) board._whole();
        const way = !I18n.rtl ? move : move === "left" ? "right" : move === "right" ? "left" : move;
        return Plan.step(board.plan, index, way, Math.max(1, board.height - board.footRoom));
    }
    function positionViewAtBeginning() { board.flush(); board.contentY = 0; }

    PadScroll {}
    FontMetrics { id: heading; font.family: Lithic.font.sans; font.pixelSize: 14; font.weight: Font.Bold }
    Repeater {
        model: board.plan.heads
        Label {
            id: head
            required property var modelData
            objectName: "boardHead"
            x: I18n.rtl ? board.width - modelData.x - width : modelData.x
            y: modelData.y
            opacity: Math.max(0, Math.min(1, 2 * board._settled - 1))
            text: modelData.title
            textFormat: Text.PlainText
            typeRole: "row"
            font.pixelSize: 14
            font.weight: Font.Bold
            // a folder that the job makes
            Loader {
                active: !!head.modelData.isNew
                anchors.left: parent.right
                anchors.leftMargin: 8
                // on the baseline of the heading
                y: item ? head.baselineOffset - item.baselineOffset : 0
                sourceComponent: Label { text: I18n.tr("New"); typeRole: "caption"; ink: Tone.accent }
            }
        }
    }
}
