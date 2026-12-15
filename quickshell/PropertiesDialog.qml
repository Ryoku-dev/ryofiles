// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Read-only properties for one item, one folder or a group. The shape comes
// from the shell's print language: a lead, a title, hairline cards and rows
// with the value parked on the right. QML only formats what properties.js has
// already summarised.
import QtQuick
import QtQuick.Controls as Controls
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"
import "lib/files.js" as Files

Dialog {
    id: dialog

    property var summary: null

    signal closedByUser()

    readonly property string displayTitle: {
        if (!dialog.summary) return I18n.tr("Properties");
        if (dialog.summary.kind === "group")
            return I18n.tr("%1 items").arg(dialog.summary.count || 0);
        return dialog.summary.title || I18n.tr("Properties");
    }
    dialogWidth: 540
    padding: Config.viewBase.padding
    bottomPadding: Config.viewBase.padding
    closePolicy: Controls.Popup.CloseOnEscape | Controls.Popup.CloseOnPressOutside
    actions: []
    onClosed: dialog.closedByUser()

    function openFor(model) {
        dialog.summary = model || null;
        dialog.open();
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

    Column {
        width: parent ? parent.width : 0
        spacing: LithicTokens.space.s1

        Item {
            width: parent.width
            height: 36

            Label {
                anchors.left: parent.left
                anchors.leftMargin: LithicTokens.space.s4
                anchors.top: parent.top
                anchors.topMargin: LithicTokens.space.s1
                // a mono stamp, its kanji and its rule are Lithic's; the others title it plainly
                text: Tone.engraved ? I18n.tr("Properties").toUpperCase() : I18n.tr("Properties")
                typeRole: Tone.engraved ? "proof" : "section"
                inkRole: Tone.engraved ? "fg3" : "fg"
                font.family: Tone.engraved ? Lithic.font.mono : token.family
                font.letterSpacing: Tone.engraved ? 2 : 0
            }

            Label {
                visible: Tone.engraved
                anchors.right: parent.right
                anchors.rightMargin: LithicTokens.space.s4
                anchors.top: parent.top
                anchors.topMargin: 4
                text: dialog.summary && dialog.summary.kind === "group" ? "選"
                    : dialog.summary && dialog.summary.kind === "folder" ? "場" : "同"
                typeRole: "title"
                inkRole: "fg3"
                opacity: 0.5
            }

            Rectangle {
                visible: Tone.engraved
                anchors.left: parent.left
                anchors.leftMargin: LithicTokens.space.s4
                anchors.right: parent.right
                anchors.rightMargin: LithicTokens.space.s4
                anchors.bottom: parent.bottom
                height: 1
                color: Tone.line
            }
        }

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
                font.pixelSize: 20
                font.weight: Font.Medium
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

        Item {
            width: parent.width
            height: 28

            Item {
                id: closeButton
                anchors.right: parent.right
                width: 80
                height: 28

                CutRect {
                    anchors.fill: parent
                    cut: Tone.rowCut
                    fill: closeHover.containsMouse ? Tone.hover : "transparent"
                    strokeWidth: 1
                    strokeColor: Tone.cardStroke
                }

                Label {
                    anchors.centerIn: parent
                    text: I18n.tr("Close")
                    typeRole: "row"
                    inkRole: closeHover.containsMouse ? "fg" : "fg2"
                }

                MouseArea {
                    id: closeHover
                    anchors.fill: parent
                    hoverEnabled: true
                    onClicked: dialog.close()
                }
            }
        }
    }
}
