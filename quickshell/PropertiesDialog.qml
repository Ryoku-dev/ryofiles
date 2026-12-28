// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Properties for one item, one folder or a group. The chrome (title, Close)
// comes from the shared Dialog; the body keeps the print-language cards with
// the value parked on the right. QML only formats what properties.js has
// already summarised.
import QtQuick
import QtQuick.Controls as Controls
import QtQuick.Templates as T
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/files.js" as Files
import "lib/properties.js" as Properties

Dialog {
    id: dialog
    objectName: "propertiesDialog"

    property var summary: null
    property bool permissionsBusy: false
    property string permissionsError: ""

    signal closedByUser()
    signal permissionsRequested(var paths, int mode)

    readonly property string displayTitle: {
        if (!dialog.summary) return I18n.tr("Properties");
        if (dialog.summary.kind === "group")
            return I18n.tr("%1 items").arg(dialog.summary.count || 0);
        return dialog.summary.title || I18n.tr("Properties");
    }
    title: I18n.tr("Properties")
    dialogWidth: 540
    // as far from the edge as in every other dialog, where the window is tall enough
    padding: parent && parent.height < 740 ? Config.viewBase.padding : Lithic.style.size.dialogPadding
    closePolicy: Controls.Popup.CloseOnEscape | Controls.Popup.CloseOnPressOutside
    actions: [{ text: I18n.tr("Close"), kind: "gold" }]
    onClosed: dialog.closedByUser()

    function openFor(model) {
        dialog.permissionsBusy = false;
        dialog.permissionsError = "";
        dialog.summary = model || null;
        dialog.open();
    }

    function updateSummary(model) {
        dialog.summary = model || null;
    }

    function exact(value) {
        return String(value || 0).replace(/\B(?=(\d{3})+(?!\d))/g, ",");
    }

    function noteText(note) {
        if (note === "recursive") return I18n.tr("Recursive");
        if (note === "on disk") return I18n.tr("On disk");
        return I18n.tr("Selected");
    }

    function display(entry) {
        if (!entry) return "";
        if (entry.kind === "kind") {
            if (entry.value === "dir") return I18n.tr("Folder");
            if (entry.value === "link") return I18n.tr("Link");
            if (entry.value === "mixed") return I18n.tr("Mixed");
            return I18n.tr("File");
        }
        if (entry.kind === "size") return Files.formatSize(entry.value);
        if (entry.kind === "date") return Files.formatDate(entry.value);
        return String(entry.value === undefined || entry.value === null ? "" : entry.value);
    }

    // where the window is lower than the facts are long they scroll, and Close stays in sight
    Flickable {
        id: sheet
        objectName: "propertiesSheet"
        readonly property var sizes: Lithic.style.size
        width: parent ? parent.width : 0
        height: implicitHeight
        implicitHeight: Math.min(facts.height, !dialog.parent ? facts.height
            : dialog.parent.height - 2 * (sizes.dialogMargin + dialog.padding) - sizes.dialogTitleGap - sizes.dialogActionsGap - sizes.plaqueHeight - 40)
        contentHeight: facts.height
        interactive: contentHeight > height
        clip: interactive
        boundsBehavior: Flickable.StopAtBounds
        PadScroll {}
        T.ScrollBar.vertical: FileScrollBar {
            parent: rail
            view: sheet
            padding: 0
        }
        // the keys bring what they reach into sight
        readonly property Item held: Window.activeFocusItem
        onHeldChanged: {
            let item = held;
            while (item && item !== facts) item = item.parent;
            if (!item) return;
            const y = held.mapToItem(facts, 0, 0).y;
            contentY = Math.max(0, Math.min(contentHeight - height, Math.max(y + held.height + 8 - height, Math.min(contentY, y - 8))));
        }

        Column {
            id: facts
            width: sheet.width
            spacing: LithicTokens.space.s2

            CutRect {
                width: parent.width
                height: 80
                cut: Tone.cardCut
                fill: Tone.card
                strokeWidth: 1
                strokeColor: Tone.cardStroke

                CutRect {
                    anchors.left: parent.left
                    anchors.leftMargin: LithicTokens.space.s4
                    anchors.verticalCenter: parent.verticalCenter
                    width: 38
                    height: 38
                    cut: Tone.cardCut
                    fill: Tone.hover
                    strokeWidth: 1
                    strokeColor: Tone.cardStroke

                    Glyph {
                        anchors.centerIn: parent
                        name: dialog.summary && dialog.summary.kind === "group" ? "select_all"
                            : dialog.summary && dialog.summary.kind === "folder" ? "folder" : "description"
                        size: 24
                        ink: Tone.accent
                    }
                }

                Label {
                    anchors.left: parent.left
                    anchors.leftMargin: LithicTokens.space.s4 + 52
                    anchors.right: parent.right
                    anchors.rightMargin: LithicTokens.space.s4
                    anchors.top: parent.top
                    anchors.topMargin: 6
                    text: dialog.displayTitle
                    typeRole: "title"
                    inkRole: "fg"
                    elide: Text.ElideRight
                }

                Label {
                    anchors.left: parent.left
                    anchors.leftMargin: LithicTokens.space.s4 + 52
                    anchors.top: parent.top
                    anchors.topMargin: 32
                    text: dialog.summary && dialog.summary.hero
                        ? Files.formatSize(dialog.summary.hero.value) : ""
                    typeRole: "row"
                    inkRole: "fg2"
                }

                Label {
                    anchors.left: parent.left
                    anchors.leftMargin: LithicTokens.space.s4 + 52
                    anchors.top: parent.top
                    anchors.topMargin: 50
                    text: dialog.summary && dialog.summary.hero
                        ? dialog.exact(dialog.summary.hero.value) + " bytes · "
                            + dialog.noteText(dialog.summary.hero.note)
                        : ""
                    typeRole: Tone.engraved ? "proof" : "detail"
                    inkRole: "fg3"
                    font.family: Tone.engraved ? Lithic.font.mono : token.family
                }
            }

            Repeater {
                model: dialog.summary ? dialog.summary.sections : []

                PropertiesSection {
                    width: parent.width
                    section: modelData
                    host: dialog
                }
            }

            // The Access card always shows so the dialog never goes quiet about
            // permissions: editable items draw the toggles, everything else draws
            // the reason instead.
            Item {
                id: accessCard
                objectName: "permissionsEditor"
                width: parent.width
                visible: !!(dialog.summary && dialog.summary.permissions)
                readonly property var perms: dialog.summary ? dialog.summary.permissions : null
                readonly property bool editable: !!(perms && perms.editable)
                readonly property int rowH: 34
                height: cardBody.height + cardBody.anchors.topMargin + LithicTokens.space.s1

                CutRect {
                    anchors.fill: parent
                    cut: Tone.cardCut
                    // toned like the sections above it where the style draws no hairline
                    fill: Tone.engraved ? "transparent" : Tone.card
                    strokeWidth: 1
                    strokeColor: Tone.cardStroke
                }

                Column {
                    id: cardBody
                    anchors.left: parent.left
                    anchors.right: parent.right
                    anchors.top: parent.top
                    anchors.leftMargin: LithicTokens.space.s4
                    anchors.rightMargin: LithicTokens.space.s4
                    anchors.topMargin: LithicTokens.space.s1
                    spacing: 0

                    Item {
                        width: parent.width
                        height: 26

                        Label {
                            anchors.left: parent.left
                            anchors.verticalCenter: parent.verticalCenter
                            text: Tone.engraved ? I18n.tr("Access").toUpperCase() : I18n.tr("Access")
                            typeRole: Tone.engraved ? "proof" : "group"
                            inkRole: Tone.engraved ? "fg3" : "fg2"
                            font.family: Tone.engraved ? Lithic.font.mono : token.family
                            font.letterSpacing: Tone.engraved ? 2 : 0
                        }

                        Label {
                            objectName: "permissionsOctal"
                            anchors.right: parent.right
                            anchors.verticalCenter: parent.verticalCenter
                            text: accessCard.editable && accessCard.perms ? accessCard.perms.octal : ""
                            typeRole: "proof"
                            inkRole: "fg2"
                            font.family: Lithic.font.mono
                        }
                    }

                    Rectangle {
                        visible: Tone.engraved
                        width: parent.width
                        height: 1
                        color: Tone.line
                    }

                    Item {
                        id: permissionsRows
                        objectName: "permissionsRows"
                        width: parent.width
                        height: visible ? 3 * accessCard.rowH : 0
                        visible: accessCard.editable

                        Repeater {
                            model: [
                                { key: "owner", label: I18n.tr("Owner"), read: 0o400, write: 0o200, exec: 0o100 },
                                { key: "group", label: I18n.tr("Group"), read: 0o040, write: 0o020, exec: 0o010 },
                                { key: "other", label: I18n.tr("Others"), read: 0o004, write: 0o002, exec: 0o001 }
                            ]

                            Item {
                                id: permRow
                                required property var modelData
                                required property int index
                                anchors.left: parent.left
                                anchors.right: parent.right
                                height: accessCard.rowH
                                y: index * accessCard.rowH

                                Label {
                                    anchors.left: parent.left
                                    anchors.verticalCenter: parent.verticalCenter
                                    text: permRow.modelData.label
                                    typeRole: "row"
                                    inkRole: "fg3"
                                }

                                Row {
                                    anchors.right: parent.right
                                    anchors.verticalCenter: parent.verticalCenter
                                    spacing: LithicTokens.space.s1

                                    Repeater {
                                        model: [
                                            { key: "read", label: I18n.tr("Read"), bit: permRow.modelData.read },
                                            { key: "write", label: I18n.tr("Write"), bit: permRow.modelData.write },
                                            { key: "exec", label: I18n.tr("Execute"), bit: permRow.modelData.exec }
                                        ]

                                        Plaque {
                                            required property var modelData
                                            readonly property int modeValue: accessCard.perms ? accessCard.perms.mode : -1
                                            readonly property bool bitOn: Properties.hasPermBit(modeValue, modelData.bit)
                                            objectName: "perm_" + permRow.modelData.key + "_" + modelData.key
                                            small: true
                                            kind: bitOn ? "gold" : "quiet"
                                            text: modelData.label
                                            enabled: !dialog.permissionsBusy && modeValue >= 0
                                            accessibleName: permRow.modelData.label + " " + modelData.label
                                            Accessible.role: Accessible.CheckBox
                                            Accessible.checked: bitOn
                                            onClicked: {
                                                const next = Properties.togglePermBit(modeValue, modelData.bit);
                                                if (next >= 0 && accessCard.perms && accessCard.perms.paths.length)
                                                    dialog.permissionsRequested(accessCard.perms.paths, next);
                                            }
                                        }
                                    }
                                }

                                Rectangle {
                                    anchors.left: parent.left
                                    anchors.right: parent.right
                                    anchors.bottom: parent.bottom
                                    visible: Tone.engraved && permRow.index < 2
                                    height: 1
                                    color: Tone.line
                                    opacity: 0.5
                                }
                            }
                        }
                    }

                    Label {
                        objectName: "permissionsHint"
                        width: parent.width
                        visible: !accessCard.editable
                        topPadding: LithicTokens.space.s2
                        text: {
                            const reason = accessCard.perms ? accessCard.perms.reason : "";
                            if (reason === "link") return I18n.tr("Permissions cannot be edited on a shortcut");
                            if (reason === "mixed") return I18n.tr("Select items with matching permissions to edit them together");
                            if (reason === "trash") return I18n.tr("Restore items from Trash to edit permissions");
                            return I18n.tr("Permissions are not available for this selection");
                        }
                        typeRole: "body"
                        inkRole: "fg3"
                        wrapMode: Text.Wrap
                        elide: Text.ElideNone
                    }
                }
            }

            Label {
                objectName: "permissionsErrorLabel"
                width: parent.width
                leftPadding: LithicTokens.space.s4
                rightPadding: LithicTokens.space.s4
                visible: dialog.permissionsError.length > 0
                text: dialog.permissionsError
                typeRole: "body"
                inkRole: "jasper"
                wrapMode: Text.Wrap
                elide: Text.ElideNone
            }
        }
    }
    Item {
        id: rail
        x: I18n.rtl ? -width - 4 : sheet.width + 4
        width: Tone.scrollThumb
        height: sheet.height
        visible: sheet.interactive
    }
}
