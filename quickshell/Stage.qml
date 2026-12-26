// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Two papers take turns. The one in front shows the open folder. When another
// folder opens, the old one keeps what it held and the new one comes: out of
// the folder that was opened, or from under the sheet that folds back into it.
import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/board.js" as Plan

Item {
    id: stage

    required property FileDrag transfer
    // what the front paper shows
    property var entries: []
    property var marked: new Set()
    property var cut: new Set()
    property var signs: ({})
    property var drawn: null
    property int layout: 0
    property var facts: null
    property int newFacts: 0
    property bool places: false
    property string title: ""
    property string count: ""
    property bool closable: false
    property string closeLabel: ""
    property string emptyText: ""
    property bool emptyIsError: false
    property rect place: Qt.rect(0, 0, 100, 100)
    property real windowWidth: 0
    property real footRoom: 0
    property real barX: 0
    property real barWidth: 0
    property real depth: 0
    // Home in place of files. It has its own item, which knows its folders.
    property bool overview: false
    property Item home: null
    signal opened(string path)
    signal picked(string path, int modifiers)
    signal contextRequested(string path, var source, real x, real y)
    signal closed()

    property bool _first: true
    readonly property Paper front: _first ? first : second
    readonly property Paper back: _first ? second : first
    readonly property Board board: front.board
    // the buttons over the sheet come and go with its words
    readonly property real head: overview ? 0 : front.head * front.opacity
    // what lies beside the sheet, the way and the view, stays while folders change
    readonly property real beside: leavingHome ? head : overview ? 0 : 1
    readonly property real edge: front.grown === 1 ? front.pose.x + front.pose.w : place.x + place.width
    readonly property bool turning: _turn !== null
    readonly property bool fromHome: _turn !== null && _turn.home
    readonly property bool leavingHome: fromHome && !overview

    component Side: Paper {
        id: side
        transfer: stage.transfer
        shown: !stage.overview
        floor: stage.height
        barX: stage.barX
        barWidth: stage.barWidth
        depth: stage.depth
        Binding { target: side; when: side.front; restoreMode: Binding.RestoreNone; property: "place"; value: stage.place }
        Binding { target: side; when: side.front; restoreMode: Binding.RestoreNone; property: "title"; value: stage.title }
        Binding { target: side; when: side.front; restoreMode: Binding.RestoreNone; property: "count"; value: stage.count }
        Binding { target: side; when: side.front; restoreMode: Binding.RestoreNone; property: "closable"; value: stage.closable }
        Binding { target: side; when: side.front; restoreMode: Binding.RestoreNone; property: "closeLabel"; value: stage.closeLabel }
        Binding { target: side; when: side.front; restoreMode: Binding.RestoreNone; property: "emptyText"; value: stage.emptyText }
        Binding { target: side; when: side.front; restoreMode: Binding.RestoreNone; property: "emptyIsError"; value: stage.emptyIsError }
        Binding { target: side.board; when: side.front; restoreMode: Binding.RestoreNone; property: "layout"; value: stage.layout }
        Binding { target: side.board; when: side.front; restoreMode: Binding.RestoreNone; property: "places"; value: stage.places }
        Binding { target: side.board; when: side.front; restoreMode: Binding.RestoreNone; property: "facts"; value: stage.facts }
        Binding { target: side.board; when: side.front; restoreMode: Binding.RestoreNone; property: "marked"; value: stage.marked }
        Binding { target: side.board; when: side.front; restoreMode: Binding.RestoreNone; property: "cut"; value: stage.cut }
        Binding { target: side.board; when: side.front; restoreMode: Binding.RestoreNone; property: "signs"; value: stage.signs }
        Binding { target: side.board; when: side.front; restoreMode: Binding.RestoreNone; property: "drawn"; value: stage.drawn }
        Binding { target: side.board; when: side.front; restoreMode: Binding.RestoreNone; property: "entries"; value: stage.entries }
        Binding { target: side.board; when: side.front; restoreMode: Binding.RestoreNone; property: "newFacts"; value: stage.newFacts }
        Binding { target: side.board; when: side.front; restoreMode: Binding.RestoreNone; property: "footRoom"; value: stage.footRoom }
        Binding { target: side.board; when: side.front; restoreMode: Binding.RestoreNone; property: "windowWidth"; value: stage.windowWidth }
        onClosed: stage.closed()
        Component.onCompleted: {
            board.opened.connect(stage.opened);
            board.picked.connect(stage.picked);
            board.contextRequested.connect(stage.contextRequested);
        }
    }
    Side { id: first; front: stage._first }
    Side { id: second; front: !stage._first }

    // the drawing of the folder a sheet folds into, over its last stretch
    // it shrinks by scale: a new size would cut its outline and load its fonts in every frame
    FolderArt { id: lid; visible: opacity > 0; opacity: 0; width: 138; height: 113; z: 4; transform: Scale { id: lidSize } }

    // Home comes and goes in place of its files as well
    onOverviewChanged: {
        if (stage._turn || !stage.front.settled && !stage.home) return;
        stage.turn("", "", true);
        stage._turn = Object.assign({}, stage._turn, { home: !stage.overview });
        Qt.callLater(stage.land);
    }

    // ── one folder after another ──
    property var _turn: null
    readonly property string _also: Clock.name()
    readonly property string _fade: Clock.name()

    // Call before the new folder's files are there, and land() after.
    // from and to are paths; a turn to the side is one between tabs.
    function turn(from, to, aside) {
        stage.settle();
        const old = stage.front;
        stage._turn = { from: from, to: to, aside: !!aside, home: stage.overview };
        old.leaving = true;
        old.board.live = false;
        stage._first = !stage._first;
        const paper = stage.front;
        paper.leaving = false;
        paper.settled = false;
        paper.put(Object.assign({}, paper.rest, { o: 0 }));
    }
    function _under(parent, path) {
        return parent !== path && (parent === "/" ? path.charAt(0) === "/" : path.startsWith(parent + "/"));
    }
    // the folder on a sheet that leads to a path
    function _door(parent, path) {
        const rest = path.slice(parent === "/" ? 1 : parent.length + 1).split("/")[0];
        return (parent === "/" ? "" : parent) + "/" + rest;
    }
    function _rect(item, x, y, w, h) {
        const r = item.mapToItem(stage, x, y, w, h);
        return { x: r.x, y: r.y, w: r.width, h: r.height };
    }
    // the pictures that look out of a folder, by path: where each stands
    function _peeks(art) {
        const out = {};
        art.prints.forEach((print, i) => {
            const seat = art.seat(i);
            out[print.path] = Object.assign(stage._rect(art, seat.x, seat.y, seat.w, seat.h), { turn: seat.turn, file: print.file });
        });
        return out;
    }
    // A file on a sheet that grows goes in a straight line on the screen.
    function _along(paper, tile, a, b, pose, v) {
        const k = pose.k;
        const w = Plan.mix(a.w, b.w, v) / k, h = Plan.mix(a.h, b.h, v) / k;
        tile.artWidth = tile.artHeight * w / Math.max(1, h);
        tile.place({
            x: (Plan.mix(a.x, b.x, v) - pose.x) / k, y: (Plan.mix(a.y, b.y, v) - pose.y) / k - paper.lid + paper.board.contentY,
            w: w, h: h + 28, ax: 0, ay: 0, aw: w, ah: h, nx: 1, ny: h + 6, turn: Plan.mix(a.turn || 0, b.turn || 0, v)
        });
    }

    // Finish at once whatever still moves.
    function settle() {
        const turn = stage._turn;
        if (!turn) return;
        Clock.stop(stage._also);
        Clock.stop(stage._fade);
        stage.front.halt();
        stage._end();
    }
    function _end() {
        const turn = stage._turn;
        if (!turn) return;
        stage._turn = null;
        if (turn.hidden) turn.hidden.opacity = 1;
        if (turn.finish) turn.finish();
        lid.opacity = 0;
        const paper = stage.front, old = stage.back;
        paper.head = 1;
        paper.z = 1;
        paper.settled = true;
        paper.put(paper.rest);
        old.halt();
        old.put(Object.assign({}, old.pose, { o: 0 }));
        old.head = 1;
        old.z = 0;
        if (stage.home) stage.home.fading = 1;
    }

    function land() {
        const turn = stage._turn;
        if (!turn) return;
        const paper = stage.front, old = stage.back;
        const rest = paper.rest;
        paper._window = stage.windowWidth;
        old.z = 1;
        paper.z = 2;
        if (stage.overview) return stage._landHome(turn, paper, old);

        // down: the folder itself becomes the sheet, with the pictures that looked out of it
        const card = turn.aside || !turn.from || !stage._under(turn.from, turn.to) ? null
            : turn.home ? stage.home && stage.home.folder(stage._door(turn.from, turn.to))
            : old.board.itemAtIndex(old.board.indexOf(stage._door(turn.from, turn.to)));
        const cardArt = !card ? null : card.preview ? card.preview.art : card;
        if (cardArt && cardArt.seat) {
            const at = stage._rect(cardArt, 0, 0, cardArt.width, cardArt.height);
            const straight = stage._door(turn.from, turn.to) === turn.to;
            const pose = { x: at.x, y: at.y, w: at.w, h: at.h, k: at.w / rest.w, o: 1, tab: at.w * 0.36, bay: 0 };
            const seats = straight ? stage._peeks(cardArt) : {};
            paper.put(pose);
            const born = paper.board._lay({ fresh: true, born: seats });
            const moves = born.map(one => {
                const cell = one.cell;
                const to = { x: rest.x + cell.x + cell.ax, y: rest.y + paper.lid + cell.y + cell.ay - paper.board.contentY, w: cell.aw, h: cell.ah };
                return [one.tile, seats[one.path], to, cell];
            });
            for (const one of moves) one[0].words = 0;
            Clock.run(stage._fade, [1, 20], v => { for (const one of moves) one[0].words = v; }, null, 0.1);
            card.opacity = 0;
            turn.hidden = card;
            turn.finish = () => { for (const [tile, , , cell] of moves) { tile.settle(cell, paper.board.look.tall); tile.place(cell); tile.z = 0; tile.words = 1; } };
            paper.head = 0;
            const before = old.pose.o;
            paper.go(rest, (v, now) => {
                for (const [tile, a, b, cell] of moves) {
                    if (stage.layout > 0) tile.place(Plan.blend(stage._local(paper, a, now), cell, v));
                    else stage._along(paper, tile, a, b, now, v);
                }
            });
            Clock.run(stage._also, Clock.big, v => {
                paper.head = Math.max(0, Math.min(1, v * 2.2 - 0.7));
                const left = Math.max(0, Math.min(1, 1.2 - 1.5 * v));
                if (turn.home) stage.home.fading = left;
                else old.pose = Object.assign({}, old.pose, { o: before * left });
            }, stage._end);
            return;
        }

        paper.put(rest);
        const up = !turn.aside && !turn.home && turn.from && stage._under(turn.to, turn.from);
        paper.board._lay({ fresh: true, quiet: up });
        const door = up ? paper.board.indexOf(stage._door(turn.to, turn.from)) : -1;
        if (door >= 0) paper.board.positionViewAtIndex(door, GridView.Contain);
        const folder = door >= 0 ? paper.board.itemAtIndex(door) : null;
        if (folder && folder.preview.isFolder && old.pose.o > 0.5) return stage._fold(turn, paper, old, folder, folder.preview.art);

        // no way between them: the new sheet rises over the old one
        paper.put(Object.assign({}, rest, { y: rest.y + 26, o: 0 }));
        paper.go(rest, null, stage._end);
        const before = old.pose.o;
        Clock.run(stage._fade, [1, 26], v => {
            if (turn.home) stage.home.fading = 1 - v;
            else old.pose = Object.assign({}, old.pose, { o: before * (1 - v) });
        });
    }
    function _local(paper, r, pose) {
        const k = pose.k;
        return { x: (r.x - pose.x) / k, y: (r.y - pose.y) / k - paper.lid + paper.board.contentY, w: r.w / k, h: r.h / k + 28,
            ax: 0, ay: 0, aw: r.w / k, ah: r.h / k, nx: 1, ny: r.h / k + 6, turn: r.turn || 0 };
    }

    // up: the sheet folds back into its folder, and its pictures slide in behind the flap
    function _fold(turn, paper, old, folder, art) {
        const at = stage._rect(art, 0, 0, art.width, art.height);
        const start = Object.assign({}, old.pose);
        const to = { x: at.x, y: at.y, w: at.w, h: at.h, k: at.w / (start.w / start.k), o: 1, tab: at.w * 0.36, bay: 0 };
        const seats = stage._door(turn.to, turn.from) === turn.from ? stage._peeks(art) : {};
        const moves = [], others = [];
        for (const path in old.board._tiles) {
            const tile = old.board._tiles[path];
            if (!seats[path] || !tile.preview.dragImage) { others.push(tile); continue; }
            tile.z = 3;
            moves.push([tile, stage._rect(tile.pos, 0, 0, tile.pos.width, tile.pos.height), seats[path]]);
        }
        folder.opacity = 0;
        turn.hidden = folder;
        lid.peek = art.peek;
        lid.prints = art.prints;
        lid.glyph = art.glyph;
        old.z = 3;
        if (paper) paper.put(Object.assign({}, paper.pose, { o: 0 }));
        Clock.run(stage._fade, [1, 34], v => { for (const tile of others) tile.opacity = 1 - v; });
        for (const one of moves) one[0].words = 0;
        old.go(to, (v, pose) => { for (const [tile, a, b] of moves) stage._along(old, tile, a, b, pose, v); });
        Clock.run(stage._also, Clock.big, v => {
            const pose = old.pose, shut = v > 0.985;
            old.head = Math.max(0, 1 - v * 4);
            if (paper) paper.pose = Object.assign({}, paper.rest, { o: Math.max(0, Math.min(1, v * 2.6 - 0.1)) });
            lid.x = pose.x;
            lid.y = pose.y;
            lidSize.xScale = pose.w / lid.width;
            lidSize.yScale = pose.h / lid.height;
            lid.opacity = shut ? 0 : Math.max(0, Math.min(1, (v - 0.62) / 0.2));
            folder.opacity = shut ? 1 : 0;
            old.pose = Object.assign({}, pose, { o: Math.max(0, Math.min(1, (0.96 - v) / 0.1)) });
        }, stage._end);
    }

    // Home is not a paper: its tiles come up one after another
    function _landHome(turn, paper, old) {
        paper.put(paper.rest);
        const card = !turn.aside && !turn.home && turn.from && stage.home && stage._under(turn.to, turn.from)
            ? stage.home.folder(stage._door(turn.to, turn.from)) : null;
        if (card && old.pose.o > 0.5) {
            stage._fold(turn, null, old, card, card);
            stage.home.rise();
            return;
        }
        const before = turn.home ? 0 : old.pose.o;
        if (stage.home) stage.home.rise();
        Clock.run(stage._fade, [1, 26], v => old.pose = Object.assign({}, old.pose, { o: before * (1 - v) }), stage._end);
    }
}
