// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// The right-click menu over the file list. It follows the documented Lithic
// menu pattern: per-item hover fills with 160 ms in and 100 ms out, applied
// correctly in both directions. Only Ryofiles owns this copy.
import QtQuick
import QtQuick.Templates as T
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"

FocusScope {
    id: fileMenu

    property string filePath: ""
    property int focusedIndex: -1
    property bool canPaste: false
    property bool canCreate: false
    property bool canUndo: false
    property bool canRedo: false
    property string undoLabel: I18n.tr("Undo")
    property string redoLabel: I18n.tr("Redo")
    property Item submenu: null
    property Item sideMenu: null
    readonly property bool appsWait: !!sideMenu && sideMenu.blocked === true
    property int selectionCount: 0
    property bool atTrash: false
    property bool canRestore: false
    // The target is a real folder that can be pinned, and whether the tree
    // already shows it.
    property bool isFolder: false
    property bool isArchive: false
    // a picture the desktop can show
    property bool isWallpaper: false
    // git has something to say about it
    property bool differs: false
    property bool alreadyPlaced: false
    // Blank space can pin the open folder unless it is Trash or already pinned.
    property bool canPinCurrent: false

    // A search hit can be shown in the folder that holds it.
    property bool inSearch: false

    signal action(string name, string path)
    // The menu closed while it still had the keyboard, so someone must take it.
    signal released()

    function buildItems() {
        var list = [];
        const create = { label: I18n.tr("Create New"), action: "createNew", submenu: true };
        if (!fileMenu.filePath) {
            if (fileMenu.canCreate) {
                list.push(create);
                if (fileMenu.canPaste) list.push({ divider: true });
            }
            if (fileMenu.canPaste)
                list.push({ label: I18n.tr("Paste"), action: "paste" });
            if (list.length) list.push({ divider: true });
            list.push(
                { label: fileMenu.undoLabel, action: "undo", disabled: !fileMenu.canUndo },
                { label: fileMenu.redoLabel, action: "redo", disabled: !fileMenu.canRedo }
            );
            list.push({ divider: true }, { label: I18n.tr("Select All"), action: "selectAll" });
            if (fileMenu.canPinCurrent) {
                list.push({ divider: true });
                list.push({
                    label: I18n.tr("Add Folder to Places"), action: "pinCurrent"
                });
            }
            if (fileMenu.atTrash) {
                list.push({ divider: true });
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
            if (fileMenu.atTrash) {
                list.push({
                    label: I18n.tr("Restore"), action: "restore",
                    disabled: !fileMenu.canRestore
                });
                list.push({ divider: true });
            }
            list.push(
                { label: I18n.tr("Copy"), action: "copy" },
                { label: I18n.tr("Cut"), action: "cut" }
            );
            if (!fileMenu.atTrash)
                list.push({ label: I18n.tr("Keep on the Shelf"), action: "shelve" }, { label: I18n.tr("Compress"), action: "compress" }, { label: I18n.tr("Recipes"), action: "recipes" });
            list.push(
                { divider: true },
                { label: fileMenu.undoLabel, action: "undo", disabled: !fileMenu.canUndo },
                { label: fileMenu.redoLabel, action: "redo", disabled: !fileMenu.canRedo },
                { divider: true },
                removal,
                { divider: true },
                { label: I18n.tr("Properties"), action: "properties" }
            );
            return list;
        }

        if (fileMenu.atTrash) {
            list.push({
                label: I18n.tr("Restore"), action: "restore",
                disabled: !fileMenu.canRestore
            });
            list.push({ divider: true });
        }
        list.push({ label: I18n.tr("Open"), action: "open" });
        if (!fileMenu.isFolder && !fileMenu.atTrash)
            list.push({
                label: I18n.tr("Open With"), action: "openWith", submenu: true,
                panel: fileMenu.sideMenu, disabled: fileMenu.appsWait
            });
        if (fileMenu.isFolder)
            list.push({ label: I18n.tr("Open in New Tab"), action: "openInNewTab" }, { label: I18n.tr("Open Beside"), action: "openBeside" }, { label: I18n.tr("What Fills It"), action: "space" });
        if (fileMenu.isArchive && !fileMenu.atTrash)
            list.push({ label: I18n.tr("Extract"), action: "extract" });
        if (fileMenu.isWallpaper && !fileMenu.atTrash)
            list.push({ label: I18n.tr("Set as Wallpaper"), action: "wallpaper" });
        if (fileMenu.differs)
            list.push({ label: I18n.tr("Show Changes"), action: "changes" });
        if (fileMenu.inSearch)
            list.push({ label: I18n.tr("Show in Folder"), action: "reveal" });
        list.push({ divider: true });
        if (fileMenu.canCreate && fileMenu.isFolder) {
            list.push(create);
            list.push({ divider: true });
        }
        list.push(
            { label: I18n.tr("Rename"), action: "rename" },
            { label: I18n.tr("Copy"), action: "copy" },
            { label: I18n.tr("Cut"), action: "cut" }
        );
        if (!fileMenu.atTrash)
            list.push({ label: I18n.tr("Keep on the Shelf"), action: "shelve" }, { label: I18n.tr("Compress"), action: "compress" }, { label: I18n.tr("Recipes"), action: "recipes" });
        if (fileMenu.canPaste)
            list.push({ label: I18n.tr("Paste"), action: "paste" });
        if (fileMenu.isFolder)
            list.push({
                label: I18n.tr("Add to Places"), action: "pin",
                disabled: fileMenu.alreadyPlaced
            });
        list.push(
            { divider: true },
            { label: fileMenu.undoLabel, action: "undo", disabled: !fileMenu.canUndo },
            { label: fileMenu.redoLabel, action: "redo", disabled: !fileMenu.canRedo },
            { divider: true },
            { label: I18n.tr("Properties"), action: "properties" },
            { divider: true },
            removal
        );
        return list;
    }

    property var items: buildItems()

    implicitWidth: Math.max(Lithic.style.size.menuWidthMin,
                            Math.min(Lithic.style.size.menuWidthMax, 200))
    width: implicitWidth
    implicitHeight: Tone.menuPad * 2
                    + items.reduce((sum, entry) => sum + (entry.divider
                        ? LithicTokens.size.hairline : Tone.menuItem), 0)
                    + Math.max(0, items.length - 1) * Tone.menuItemGap
    height: implicitHeight
    activeFocusOnTab: true
    Accessible.role: Accessible.PopupMenu

    function containsPress(source, x, y) {
        if (!visible) return false;
        return contains(mapFromItem(source, x, y)) || (!!submenu && submenu.containsPress(source, x, y))
            || (!!sideMenu && sideMenu.containsPress(source, x, y));
    }

    function panel(index) {
        return items[index]?.panel || submenu;
    }

    function focusRow(index) {
        focusedIndex = index;
        const row = menuRows.itemAt(index);
        if (row) {
            if (viewport.interactive) {
                rows.forceLayout();
                if (row.y < viewport.contentY) viewport.contentY = row.y;
                else if (row.y + row.height > viewport.contentY + viewport.height)
                    viewport.contentY = row.y + row.height - viewport.height;
            }
            row.keyboardFocus = true;
            row.forceActiveFocus(Qt.TabFocusReason);
        }
    }

    function moveFocus(step) {
        if (!items.length)
            return;
        let next = focusedIndex;
        for (let attempt = 0; attempt < items.length; ++attempt) {
            next = (next + step + items.length) % items.length;
            if (!items[next].divider && !items[next].disabled) {
                focusRow(next);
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
        if (entry?.toggle) {
            entry.toggle(index);
            return;
        }
        if (entry?.submenu && panel(index) && !entry.disabled) {
            panel(index).openFor(menuRows.itemAt(index), true);
            return;
        }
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
        const side = panel(focusedIndex);
        if (side && items[focusedIndex]?.submenu
                && event.key === (side.opensLeft ? Qt.Key_Left : Qt.Key_Right)) {
            trigger(focusedIndex);
            event.accepted = true;
        } else if (event.key === Qt.Key_Home) {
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
        if (!visible) {
            if (submenu) submenu.visible = false;
            if (sideMenu) sideMenu.visible = false;
            viewport.contentY = 0;
            // A hidden child scope must not take the next menu's keystrokes.
            focusedIndex = -1;
            const held = activeFocus;
            focus = false;
            if (held) released();
            return;
        }
        focusedIndex = -1;
        resetRows();
        fileMenu.forceActiveFocus(Qt.OtherFocusReason);
    }

    CutRect {
        anchors.fill: parent
        z: -1
        part: "menu"
        shadow: "menu"
        fill: Tone.menuFill
        strokeColor: Tone.menuStroke
        strokeWidth: LithicTokens.size.hairline
    }

    Item {
        id: track
        anchors.right: parent.right
        anchors.top: parent.top
        anchors.bottom: parent.bottom
        anchors.margins: Tone.menuPad
        width: visible ? Math.max(LithicTokens.space.s2, Tone.scrollThumb) : 0
        visible: viewport.interactive
    }
    Flickable {
        id: viewport
        objectName: "menuViewport"
        anchors.fill: parent
        anchors.margins: Tone.menuPad
        anchors.rightMargin: Tone.menuPad + track.width
        contentHeight: rows.implicitHeight
        contentWidth: width
        clip: interactive
        interactive: contentHeight > height
        boundsBehavior: Flickable.StopAtBounds
        T.ScrollBar.vertical: FileScrollBar {
            parent: track
            view: viewport
            padding: 0
            Accessible.name: I18n.tr("Scroll menu")
        }
    }
    Column {
        id: rows
        parent: viewport.contentItem
        width: viewport.width
        spacing: Tone.menuItemGap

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
                readonly property bool expanded: !!modelData.submenu && !!fileMenu.panel(index)?.visible
                property bool hovered: false
                property bool pressed: false
                property bool keyboardFocus: false

                function applyFill() {
                    // Set the duration before changing fill so the animation
                    // starts with the new state's timing, not the old one's.
                    const hover = hovered || expanded;
                    const ink = row.danger ? Lithic.jasper : Lithic.fg;
                    fillBehavior.duration = Lithic.duration(hover
                        ? Lithic.style.motion.hoverIn : Lithic.style.motion.hoverOut);
                    if (pressed) {
                        plane.fill = Tone.menuPress;
                        return;
                    }
                    if (keyboardFocus && Lithic.style.alpha.focusFill > 0) {
                        plane.fill = Lithic.stateFill(Tone.menuFill, ink, hover, false, true);
                        return;
                    }
                    if (hover) {
                        plane.fill = Tone.menuHover;
                        return;
                    }
                    plane.fill = "transparent";
                }

                width: parent.width
                height: divider ? LithicTokens.size.hairline : Tone.menuItem
                focus: fileMenu.focusedIndex === index && !divider
                activeFocusOnTab: !divider && !disabled
                Accessible.name: divider ? "" : modelData.label + (modelData.extension ? " " + modelData.extension : "")

                onExpandedChanged: applyFill()
                onHoveredChanged: applyFill()
                onPressedChanged: applyFill()
                onKeyboardFocusChanged: applyFill()
                onActiveFocusChanged: {
                    if (activeFocus)
                        fileMenu.focusedIndex = index;
                    else
                        keyboardFocus = false;
                }
                Component.onCompleted: applyFill()

                CutRect {
                    id: plane
                    anchors.fill: parent
                    anchors.leftMargin: Tone.menuItemInset
                    anchors.rightMargin: Tone.menuItemInset
                    visible: !row.divider
                    part: "menuItem"
                    fill: "transparent"

                    ChiselColorBehavior on fill {
                        id: fillBehavior
                        duration: Lithic.duration(Lithic.style.motion.hoverOut)
                    }
                }

                Rectangle {
                    anchors.left: parent.left
                    anchors.leftMargin: Tone.menuDividerInset
                    anchors.right: parent.right
                    anchors.rightMargin: Tone.menuDividerInset
                    anchors.verticalCenter: parent.verticalCenter
                    visible: row.divider
                    height: LithicTokens.size.hairline
                    color: Tone.divider
                }

                Item {
                    anchors.fill: parent
                    anchors.leftMargin: Tone.menuInset
                    anchors.rightMargin: Tone.menuInset
                    visible: !row.divider

                    Glyph {
                        id: icon
                        anchors.left: parent.left
                        anchors.verticalCenter: parent.verticalCenter
                        name: row.modelData.glyph || (mark.art === "" ? row.modelData.fallback || "" : "")
                        visible: name !== ""
                        size: Tone.menuIcon
                        ink: row.disabled ? Lithic.fg3
                            : row.danger ? Lithic.jasper : Lithic.fg2
                    }
                    Image {
                        id: mark
                        readonly property string art: Icons.path(row.modelData.icon || "", "")
                        anchors.left: parent.left
                        anchors.verticalCenter: parent.verticalCenter
                        visible: art !== "" && !icon.visible
                        source: art
                        sourceSize.width: Tone.menuIcon * 2
                        sourceSize.height: Tone.menuIcon * 2
                        width: Tone.menuIcon
                        height: Tone.menuIcon
                        fillMode: Image.PreserveAspectFit
                        asynchronous: true
                    }
                    Label {
                        anchors.left: parent.left
                        anchors.leftMargin: icon.visible || mark.visible
                            ? Tone.menuIcon + Tone.menuGap : 0
                        anchors.right: parent.right
                        anchors.rightMargin: arrow.visible ? arrow.width + Tone.menuGap
                            : suffix.visible ? suffix.width + Tone.menuGap : 0
                        anchors.verticalCenter: parent.verticalCenter
                        text: row.modelData.label || ""
                        typeRole: "label"
                        ink: row.disabled ? Lithic.fg3
                            : row.danger ? Lithic.jasper : Lithic.fg
                        elide: Text.ElideRight
                    }
                    Glyph {
                        id: arrow
                        visible: !!row.modelData.submenu
                        anchors.right: parent.right
                        anchors.verticalCenter: parent.verticalCenter
                        name: fileMenu.panel(row.index)?.opensLeft ? "chevron_left" : "chevron_right"
                        size: Tone.menuIcon
                        ink: Lithic.fg2
                    }
                    Label {
                        id: suffix
                        anchors.right: parent.right
                        anchors.verticalCenter: parent.verticalCenter
                        text: row.modelData.extension || ""
                        visible: text.length > 0
                        typeRole: "monoSm"
                        inkRole: "fg2"
                    }
                }

                FocusRing {
                    anchors.fill: plane
                    keyboardFocusVisible: row.keyboardFocus
                    part: "menuItem"
                }

                MouseArea {
                    anchors.fill: parent
                    enabled: !row.divider && !row.disabled
                    hoverEnabled: !row.divider && !row.disabled
                    onContainsMouseChanged: row.hovered = containsMouse
                    // Opening a menu under a stationary cursor must not
                    // dismiss a submenu the keyboard just entered.
                    onPositionChanged: {
                        const side = fileMenu.panel(row.index);
                        if (containsMouse && side) side.hoverRow(row)
                    }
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
