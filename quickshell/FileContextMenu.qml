// The right-click menu over the file list. It follows the documented Lithic
// menu pattern: per-item hover fills with 160 ms in and 100 ms out, applied
// correctly in both directions. Only Ryofiles owns this copy.
import QtQuick
import Lithic
import Ryoku.Ui.Singletons

FocusScope {
    id: fileMenu

    property string filePath: ""
    property int focusedIndex: -1
    property bool canPaste: false
    property int selectionCount: 0
    property bool atTrash: false
    // The target is a real folder that can be pinned, and whether the tree
    // already shows it.
    property bool isFolder: false
    property bool alreadyPlaced: false
    // Blank space can pin the open folder unless it is Trash or already pinned.
    property bool canPinCurrent: false

    signal action(string name, string path)

    function buildItems() {
        var list = [];
        if (!fileMenu.filePath) {
            if (fileMenu.canPaste)
                list.push({ label: I18n.tr("Paste"), action: "paste" });
            if (fileMenu.canPinCurrent) {
                if (list.length) list.push({ divider: true });
                list.push({
                    label: I18n.tr("Add Current Folder to Places"), action: "pinCurrent"
                });
            }
            if (fileMenu.atTrash) {
                if (list.length) list.push({ divider: true });
                // OB-024: blank space in Trash offers Empty Trash, not a second trash action.
                list.push({
                    label: I18n.tr("Empty Trash"), action: "emptyTrash", danger: true
                });
            }
            return list;
        }

        // OB-025: an item already in Trash cannot be trashed again.
        var removal = fileMenu.atTrash
            ? { label: I18n.tr("Delete permanently"), action: "deleteTrashItem", danger: true }
            : { label: I18n.tr("Move to Trash"), action: "trash", danger: true };

        if (fileMenu.selectionCount > 1) {
            list.push(
                { label: I18n.tr("Copy"), action: "copy" },
                { label: I18n.tr("Cut"), action: "cut" },
                { divider: true },
                removal,
                { divider: true },
                { label: I18n.tr("Properties"), action: "properties" }
            );
            return list;
        }

        list.push(
            { label: I18n.tr("Open"), action: "open" },
            { divider: true },
            { label: I18n.tr("Rename"), action: "rename" },
            { label: I18n.tr("Copy"), action: "copy" },
            { label: I18n.tr("Cut"), action: "cut" }
        );
        if (fileMenu.canPaste)
            list.push({ label: I18n.tr("Paste"), action: "paste" });
        if (fileMenu.isFolder)
            list.push({
                label: I18n.tr("Add to Places"), action: "pin",
                disabled: fileMenu.alreadyPlaced
            });
        list.push(
            { divider: true },
            { label: I18n.tr("Properties"), action: "properties" },
            { divider: true },
            removal
        );
        return list;
    }

    property var items: buildItems()

    implicitWidth: Math.max(LithicTokens.size.menuWidthMin,
                            Math.min(LithicTokens.size.menuWidthMax, 200))
    width: implicitWidth
    implicitHeight: LithicTokens.size.menuPaddingVertical * 2
                    + items.reduce((sum, entry) => sum + (entry.divider
                        ? LithicTokens.size.hairline : LithicTokens.size.menuItem), 0)
    height: implicitHeight
    activeFocusOnTab: true
    Accessible.role: Accessible.PopupMenu

    function moveFocus(step) {
        if (!items.length)
            return;
        let next = focusedIndex;
        for (let attempt = 0; attempt < items.length; ++attempt) {
            next = (next + step + items.length) % items.length;
            if (!items[next].divider && !items[next].disabled) {
                focusedIndex = next;
                const row = menuRows.itemAt(next);
                if (row) {
                    row.keyboardFocus = true;
                    row.forceActiveFocus(Qt.TabFocusReason);
                }
                return;
            }
        }
    }

    function activateFocused() {
        if (items[focusedIndex] && !items[focusedIndex].divider
                && !items[focusedIndex].disabled)
            trigger(focusedIndex);
    }

    function trigger(index) {
        const entry = items[index];
        if (entry && entry.action && !entry.disabled)
            fileMenu.action(entry.action, fileMenu.filePath);
        fileMenu.visible = false;
    }

    function resetRows() {
        for (let i = 0; i < menuRows.count; ++i) {
            const row = menuRows.itemAt(i);
            if (!row)
                continue;
            row.hovered = false;
            row.pressed = false;
            row.keyboardFocus = false;
        }
    }

    Keys.onUpPressed: moveFocus(-1)
    Keys.onDownPressed: moveFocus(1)
    Keys.onPressed: event => {
        if (event.key === Qt.Key_Home) {
            focusedIndex = -1;
            moveFocus(1);
            event.accepted = true;
        } else if (event.key === Qt.Key_End) {
            focusedIndex = 0;
            moveFocus(-1);
            event.accepted = true;
        }
    }
    Keys.onReturnPressed: activateFocused()
    Keys.onEnterPressed: activateFocused()
    Keys.onSpacePressed: activateFocused()

    onVisibleChanged: {
        if (!visible) return;
        focusedIndex = -1;
        resetRows();
        fileMenu.forceActiveFocus(Qt.OtherFocusReason);
    }

    CutRect {
        anchors.fill: parent
        z: -1
        fill: Lithic.stone4
        strokeColor: Lithic.vein
        strokeWidth: LithicTokens.size.hairline
        cut: LithicTokens.cut.menu
    }

    Column {
        anchors.fill: parent
        anchors.margins: LithicTokens.size.menuPaddingVertical
        spacing: 0

        Repeater {
            id: menuRows
            model: fileMenu.items

            Item {
                id: row
                required property var modelData
                required property int index

                readonly property bool divider: !!modelData.divider
                readonly property bool danger: !!modelData.danger
                readonly property bool disabled: !!modelData.disabled
                property bool hovered: false
                property bool pressed: false
                property bool keyboardFocus: false

                function applyFill() {
                    // Set the duration before changing fill so the animation
                    // starts with the new state's timing, not the old one's.
                    fillBehavior.duration = Lithic.duration(hovered
                        ? LithicTokens.motion.hoverIn : LithicTokens.motion.hoverOut);
                    if (pressed) {
                        plane.fill = Lithic.pressRow(Lithic.stone4, 1);
                        return;
                    }
                    if (hovered) {
                        plane.fill = Lithic.hoverPlane(Lithic.stone4, 1);
                        return;
                    }
                    plane.fill = "transparent";
                }

                width: parent.width
                height: divider ? LithicTokens.size.hairline : LithicTokens.size.menuItem
                focus: fileMenu.focusedIndex === index && !divider
                activeFocusOnTab: !divider && !disabled
                Accessible.name: divider ? "" : (modelData.label || "")

                onHoveredChanged: applyFill()
                onPressedChanged: applyFill()
                onActiveFocusChanged: {
                    if (activeFocus)
                        fileMenu.focusedIndex = index;
                }
                Component.onCompleted: applyFill()

                CutRect {
                    id: plane
                    anchors.fill: parent
                    visible: !row.divider
                    fill: "transparent"
                    cut: 0

                    ChiselColorBehavior on fill {
                        id: fillBehavior
                        duration: Lithic.duration(LithicTokens.motion.hoverOut)
                    }
                }

                Rectangle {
                    anchors.left: parent.left
                    anchors.leftMargin: LithicTokens.size.menuDividerInset
                    anchors.right: parent.right
                    anchors.rightMargin: LithicTokens.size.menuDividerInset
                    anchors.verticalCenter: parent.verticalCenter
                    visible: row.divider
                    height: LithicTokens.size.hairline
                    color: Lithic.vein
                }

                Item {
                    anchors.fill: parent
                    anchors.leftMargin: LithicTokens.size.menuInset
                    anchors.rightMargin: LithicTokens.size.menuInset
                    visible: !row.divider

                    Glyph {
                        id: icon
                        anchors.left: parent.left
                        anchors.verticalCenter: parent.verticalCenter
                        name: row.modelData.glyph || ""
                        visible: name !== ""
                        size: LithicTokens.size.menuIcon
                        ink: Lithic.fg2
                    }
                    Label {
                        anchors.left: parent.left
                        anchors.leftMargin: icon.visible ? icon.width + LithicTokens.space.s2 : 0
                        anchors.verticalCenter: parent.verticalCenter
                        text: row.modelData.label || ""
                        typeRole: "label"
                        ink: row.disabled ? Lithic.fg3
                            : row.danger ? Lithic.jasper : Lithic.fg
                        elide: Text.ElideRight
                    }
                }

                FocusRing {
                    anchors.fill: parent
                    keyboardFocusVisible: row.keyboardFocus
                    cut: 0
                }

                MouseArea {
                    anchors.fill: parent
                    enabled: !row.divider && !row.disabled
                    hoverEnabled: !row.divider && !row.disabled
                    onContainsMouseChanged: row.hovered = containsMouse
                    onPressedChanged: {
                        row.pressed = pressed;
                        if (pressed)
                            row.keyboardFocus = false;
                    }
                    onClicked: fileMenu.trigger(row.index)
                }
            }
        }
    }
}
