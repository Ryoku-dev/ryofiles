// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// What was kept, as cards in rows, and what can be kept now at their end. The
// arrows walk over the cards; up from the first row leaves them.
import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"

FocusScope {
    id: root
    objectName: "keptShelf"

    // [{ id, kind, name, hint, signs }], and [{ key, kind, name, hint, signs }] to begin
    property var list: []
    property var offers: []
    // the one Enter in the find bar opens
    property int marked: -1
    // the workspace that is open now
    property int current: 0
    // how far the i-th has come in, 0 to 1
    property var came: i => 1
    // taller than this it scrolls
    property real most: 3 * 66 - 8
    signal chosen(int id)
    signal offered(string key)
    signal renamed(int id, string name)
    signal editWanted(int id)
    signal forgetWanted(int id)
    signal released()

    readonly property int count: list.length + offers.length
    readonly property int columns: Math.max(1, Math.floor((width + 8) / (180 + 8)))
    implicitHeight: Math.min(most, grid.height)

    // a changed list makes its cards anew: the keys go back to where they were
    property int _at: 0
    onListChanged: Qt.callLater(() => { if (root.activeFocus) root.count ? root._to(root._at) : root.released(); })

    property bool typing: false
    function enter() { root._to(0); }
    // the card of a thing just kept, its name ready to be changed
    function rename(id) {
        const at = root.list.findIndex(item => item.id === id);
        if (at < 0) return;
        root._to(at);
        const card = cards.itemAt(at);
        if (card) card.rename();
    }
    // Escape: out of a name, then out of the cards
    function stepOut() {
        if (!root.activeFocus) return false;
        const card = root._on();
        if (card && card.changing) card.keep(false);
        else root.released();
        return true;
    }
    function _on() {
        for (let n = 0; n < cards.count; n++) {
            const card = cards.itemAt(n);
            if (card && (card.activeFocus || card.changing)) return card;
        }
        return null;
    }
    function _to(i) {
        const card = cards.itemAt(Math.max(0, Math.min(root.count - 1, i)));
        if (!card) return;
        root._at = card.index;
        card.forceActiveFocus(Qt.TabFocusReason);
        view.contentY = Math.max(card.y + card.height - view.height, Math.min(view.contentY, card.y));
    }
    function _step(event) {
        const card = root._on(), i = card ? card.index : -1;
        if (!card || card.changing) return;
        const side = I18n.rtl ? -1 : 1;
        const by = { [Qt.Key_Left]: -side, [Qt.Key_Right]: side, [Qt.Key_Up]: -root.columns, [Qt.Key_Down]: root.columns }[event.key];
        if (!by) return;
        event.accepted = true;
        if (by === -root.columns && i < root.columns) root.released();
        else if (i + by < root.count + (by === root.columns ? root.columns : 0) && i + by >= 0) root._to(i + by);
    }
    Keys.onPressed: event => root._step(event)

    Flickable {
        id: view
        anchors.fill: parent
        // the ring round a card stays whole
        anchors.margins: -4
        contentWidth: width
        contentHeight: grid.height + 8
        clip: contentHeight > height
        interactive: contentHeight > height
        boundsBehavior: Flickable.StopAtBounds
        PadScroll {}
        Behavior on contentY { enabled: !view.moving; NumberAnimation { duration: Tone.quick; easing.type: Easing.OutCubic } }
        Grid {
            id: grid
            x: 4
            y: 4
            width: root.width
            columns: root.columns
            spacing: 8
            Repeater {
                id: cards
                model: root.list.concat(root.offers)
                KeptCard {
                    id: card
                    required property var modelData
                    required property int index
                    objectName: offer ? "offer-" + modelData.key : "kept-" + modelData.id
                    width: (root.width - 8 * (root.columns - 1)) / root.columns
                    offer: modelData.id === undefined
                    kind: modelData.kind
                    text: modelData.name
                    hint: modelData.hint || ""
                    signs: modelData.signs || []
                    marked: !offer && modelData.id === root.marked
                    isOpen: !offer && modelData.id === root.current && kind === "workspace"
                    opacity: root.came(index)
                    transform: Translate { y: 12 * (1 - root.came(card.index)) }
                    onChangingChanged: root.typing = changing
                    onClicked: offer ? root.offered(modelData.key) : root.chosen(modelData.id)
                    onRenamed: name => root.renamed(modelData.id, name)
                    onEditWanted: kind === "recipe" ? root.editWanted(modelData.id) : card.rename()
                    onForgetWanted: root.forgetWanted(modelData.id)
                }
            }
        }
    }
}
