// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// One row in the Places sidebar tree: a group header ("Places") or a place
// row ("Home"). Called by Sidebar.qml.

import QtQuick
import QtQuick.Templates as T
import Lithic
import Ryoku.Ui.Singletons
import "../Singletons"

// Kept local because the Hub row lacks this tree's full-width RTL washes;
// the row drawing otherwise stays the same.
T.AbstractButton {
    id: root

    property int depth: 0
    property string glyph: ""
    // the line's place in the index ("01"), drawn in mono instead of a mark
    property string numeral: ""
    // its Japanese gloss, shown while the desktop's glosses are on
    property string gloss: ""
    property bool folder: false
    property bool expanded: false
    property bool selected: false
    // a folder holding the open page while it is shut
    property bool holdsSelection: false
    property string trailing: ""
    property string trailingGlyph: ""
    // device rows show their one-click mount, unmount and eject actions as icons
    property bool mountable: false
    property bool unmountable: false
    property bool ejectable: false
    // a wide surface for placing hover tooltips beside the row's action icons
    property Item tooltipParent: null
    // a row outside the tree's travelling mark draws its own while it is the open page
    property bool wash: false
    property bool notch: false
    // Material's sidebar icon disc, coloured by its category's hue
    property int hue: 9

    readonly property bool _engraved: Tone.engraved
    readonly property bool _iconDisc: !root._engraved && Tone.segmented && root.glyph !== ""
    readonly property bool _categoryTone: Config.sidebarIconColours === "category"
    readonly property var _tone: Lithic.tonal(root.hue)
    // outside the engraved style a row is the style's own sidebar line: the
    // style's height, icon, inset and wash, and no ornament at all
    readonly property real indent: root._engraved ? root.depth * 22 : 0
    readonly property real subIndent: !root._engraved && root.depth > 0 ? Tone.navSubIndent : 0
    readonly property real edge: root._engraved ? root.indent + 4 : Tone.navEdge
    readonly property real textStart: Tone.navText
    readonly property bool _lit: root.hovered || root.visualFocus

    signal stepped(int direction)
    signal folded(bool open)
    signal contextRequested(real x, real y)
    signal mountClicked()
    signal unmountClicked()
    signal ejectClicked()

    TapHandler {
        acceptedButtons: Qt.RightButton
        onTapped: (point, button) => root.contextRequested(point.position.x, point.position.y)
    }

    implicitHeight: root._engraved ? (root.folder ? 34 : 30)
        : (root.folder ? Tone.navHeader : Tone.navRow)
    hoverEnabled: true
    focusPolicy: Qt.TabFocus
    Accessible.role: root.folder ? Accessible.ButtonDropDown : Accessible.Button
    Accessible.name: root.text

    Keys.onUpPressed: root.stepped(-1)
    Keys.onDownPressed: root.stepped(1)
    Keys.onRightPressed: if (root.folder && !root.expanded) root.folded(true)
    // Left on a page line goes back up to its folder, shutting it
    Keys.onLeftPressed: if (!root.folder || root.expanded) root.folded(false)
    Keys.onReturnPressed: root.clicked()
    Keys.onEnterPressed: root.clicked()

    // each plane is a CutRect, so a row's corners follow the design: cut for Lithic, a pill
    // for Material, a soft corner for the rest
    background: Item {
        CutRect {
            anchors.fill: parent
            anchors.leftMargin: root._engraved ? 0 : root.edge
            anchors.rightMargin: root._engraved ? 0 : root.edge
            part: "nav"
            fill: Tone.select
            opacity: root.wash ? 1 : 0
            Behavior on opacity { NumberAnimation { duration: Tone.quick } }
        }
        CutRect {
            anchors.fill: parent
            anchors.leftMargin: root._engraved ? 0 : root.edge
            anchors.rightMargin: root._engraved ? 0 : root.edge
            part: "nav"
            pressSource: root
            pressInk: root.selected ? Tone.selectInk : Lithic.fg
            fill: root.down ? Tone.press : Tone.hover
            opacity: root._lit || root.down ? 1 : 0
            Behavior on opacity {
                NumberAnimation {
                    duration: root._lit ? Tone.quick : Tone.quick * 2
                    easing.type: Easing.OutCubic
                }
            }
        }
        CutRect {
            visible: root.visualFocus
            anchors.fill: parent
            anchors.leftMargin: root._engraved ? 0 : root.edge
            anchors.rightMargin: root._engraved ? 0 : root.edge
            part: "nav"
            strokeWidth: root._engraved ? 1 : LithicTokens.size.focusRingWidth
            strokeColor: root._engraved ? Lithic.fg2 : Tone.focus
        }
        // the branch from the folder's guide to this leaf
        Rectangle {
            visible: root.depth > 0 && root._engraved
            anchors.left: parent.left
            anchors.leftMargin: root.indent - 6
            anchors.verticalCenter: parent.verticalCenter
            width: 8
            height: 1
            color: root.selected ? Tone.accent : Tone.guide
        }
        // the short accent bar of a style that marks its chosen line with one
        Rectangle {
            readonly property bool on: root.selected || root.holdsSelection
            visible: Tone.navBar > 0
            anchors.left: parent.left
            anchors.leftMargin: root.edge
            anchors.verticalCenter: parent.verticalCenter
            width: Tone.navBar
            height: on ? (root.down ? 10 : 16) : 0
            radius: width / 2
            color: Tone.accent
            Behavior on height { NumberAnimation { duration: Tone.move; easing.type: Easing.OutCubic } }
        }
    }

    contentItem: Item {
        id: body
        // the row leans in under the pointer
        property real lean: root._engraved && root._lit && !root.selected ? 2 : 0
        Behavior on lean {
            NumberAnimation { duration: Tone.move; easing.type: Easing.OutCubic }
        }

        // placed by anchors, so a right-to-left language mirrors the whole line
        Glyph {
            id: chevron
            visible: root.folder && root._engraved
            anchors.left: parent.left
            anchors.leftMargin: root.indent + Tone.navInset
            anchors.verticalCenter: parent.verticalCenter
            name: root.LayoutMirroring.enabled ? "chevron_left" : "chevron_right"
            size: 16
            ink: root._lit ? Lithic.fg : Lithic.fg3
            rotation: root.expanded ? (root.LayoutMirroring.enabled ? -90 : 90) : 0
            Behavior on rotation {
                NumberAnimation { duration: Tone.move; easing.type: Easing.OutBack; easing.overshoot: 1.6 }
            }
        }

        // Material's subrow icons stand on a still shape, coloured by the style's fixed
        // category hues or the wallpaper's accent
        MaterialShape {
            id: disc
            visible: root._iconDisc
            anchors.left: parent.left
            anchors.leftMargin: root.edge + Tone.navInset
            anchors.verticalCenter: parent.verticalCenter
            width: Tone.iconPlaqueSmall
            height: width
            shape: [MaterialShape.Cookie9, MaterialShape.Cookie4, MaterialShape.Sunny][((root.hue % 3) + 3) % 3]
            fill: root._categoryTone ? root._tone.fill : Tone.accent
            Behavior on fill { ColorAnimation { duration: Tone.quick } }

            Glyph {
                anchors.centerIn: parent
                name: root.glyph
                size: Tone.iconPlaqueIconSmall
                ink: root._categoryTone ? root._tone.ink : Tone.accentInk
                filled: root.selected || root.holdsSelection
                Behavior on ink { ColorAnimation { duration: Tone.quick } }
            }
        }

        Glyph {
            id: mark
            visible: root.glyph !== "" && (!root._engraved || root.numeral === "") && !root._iconDisc
            anchors.left: parent.left
            anchors.leftMargin: !root._engraved
                ? root.edge + Tone.navInset + root.subIndent
                : (root.folder ? root.indent + 8 + 16 + 6 : root.indent + 6) + body.lean
            anchors.verticalCenter: parent.verticalCenter
            name: root.glyph
            size: Tone.navGlyph
            // Lithic marks the open page in its sun; a round design inks it as its selection
            ink: root.selected ? Tone.selectInk
                : root.holdsSelection ? Tone.accent
                : root._lit ? Lithic.fg
                : root._engraved ? Lithic.fg2 : Tone.navInk
            font.variableAxes: ({ "FILL": root.selected || (root.folder && root.expanded) ? 1 : 0 })
            Behavior on ink {
                ColorAnimation { duration: Tone.quick }
            }
            scale: root._engraved && root.down ? 0.86 : 1
            Behavior on scale {
                NumberAnimation { duration: Tone.quick; easing.type: Easing.OutCubic }
            }
        }

        Label {
            id: number
            visible: root.numeral !== "" && root._engraved
            anchors.left: parent.left
            anchors.leftMargin: (root.folder ? root.indent + 8 + 16 + 4 : root.indent + 6) + body.lean
            anchors.baseline: name.baseline
            text: root.numeral
            typeRole: "monoSm"
            ink: root.selected || root.holdsSelection || (root.folder && root.expanded) ? Tone.accent : root._lit ? Lithic.fg : Lithic.fg3
            Behavior on ink {
                ColorAnimation { duration: Tone.quick }
            }
        }

        Label {
            id: name
            anchors.left: number.visible ? number.right
                : disc.visible ? disc.right
                : mark.visible ? mark.right : parent.left
            anchors.leftMargin: !root._engraved
                ? (disc.visible || mark.visible ? Tone.navGap : root.edge + Tone.navInset + root.subIndent)
                : number.visible || mark.visible ? 10 : root.indent + 8 + body.lean
            anchors.right: glossLabel.visible ? glossLabel.left : tail.left
            anchors.rightMargin: 6
            anchors.verticalCenter: parent.verticalCenter
            text: root.text
            typeRole: !root._engraved ? (root.folder ? "group" : "label")
                : root.numeral !== "" ? "group" : root.folder ? "label" : "detail"
            ink: root.selected ? Tone.selectInk
                : root.folder && !root._engraved
                    ? (root._lit || root.holdsSelection ? Lithic.fg : Lithic.fg3)
                : root._lit || root.holdsSelection || root.folder ? Lithic.fg
                : root._engraved ? Lithic.fg2 : Tone.navInk
            font.weight: !root._engraved ? token.weight : root.selected || root.folder ? Font.DemiBold : Font.Normal
            font.capitalization: root._engraved && root.numeral !== "" ? Font.AllUppercase : Font.MixedCase
            font.letterSpacing: root._engraved && root.numeral !== "" ? 1.4 : 0
        }

        // an index line's leader, from its name to its gloss or count
        Rectangle {
            visible: root._engraved && root.numeral !== "" && width > 6
            anchors.verticalCenter: parent.verticalCenter
            readonly property real start: I18n.rtl
                ? (glossLabel.visible ? glossLabel.x + glossLabel.width + 8 : tail.x + tail.width + 8)
                : name.x + name.contentWidth + 10
            readonly property real end: I18n.rtl
                ? name.x - 10
                : (glossLabel.visible ? glossLabel.x : tail.x) - 8
            x: start
            width: Math.max(0, end - start)
            height: 1
            color: root._lit || root.expanded ? Tone.guideLit : Tone.guide
            Behavior on color {
                ColorAnimation { duration: Tone.quick }
            }
        }

        // the line's Japanese gloss, its seal beside the Latin name
        Label {
            id: glossLabel
            visible: root._engraved && root.gloss !== "" && UiPreferences.showJapaneseGloss
            anchors.right: tail.left
            anchors.rightMargin: tail.width > 0 ? 8 : 0
            anchors.verticalCenter: parent.verticalCenter
            text: root.gloss
            typeRole: "caption"
            font.pixelSize: root.folder || root.numeral !== "" ? 12 : 11
            font.letterSpacing: 1
            ink: root.selected || root.holdsSelection || (root.folder && root.expanded) ? Tone.accent : root._lit ? Lithic.fg2 : Lithic.fg3
            Behavior on ink {
                ColorAnimation { duration: Tone.quick }
            }
        }

        Item {
            id: tail
            anchors.right: parent.right
            anchors.rightMargin: root._engraved ? 10 : root.edge + 12
            anchors.verticalCenter: parent.verticalCenter
            width: Math.max(fold.visible ? fold.width : 0,
                actions.visible ? actions.width + (count.visible ? 4 + count.implicitWidth : 0)
                    : (count.visible ? count.implicitWidth : 0),
                out.visible ? out.width : 0, dot.visible ? dot.width : 0)
            height: parent.height

            Item {
                id: actions
                visible: eject.visible || mount.visible || unmount.visible
                anchors.right: parent.right
                anchors.verticalCenter: parent.verticalCenter
                width: eject.visible
                    ? eject.width + ((mount.visible || unmount.visible) ? 2 + (mount.visible ? mount.width : unmount.width) : 0)
                    : (mount.visible ? mount.width : unmount.visible ? unmount.width : 0)
                height: 18

                Item {
                    id: eject
                    objectName: root.ejectable ? "deviceEject" : ""
                    visible: root.ejectable
                    anchors.right: parent.right
                    anchors.verticalCenter: parent.verticalCenter
                    width: 18
                    height: 18

                    CutRect {
                        anchors.fill: parent
                        cut: Tone.rowCut
                        fill: ejectPress.pressed ? Tone.press : Tone.hover
                        opacity: ejectPress.pressed || ejectPress.containsMouse ? 1 : 0
                        Behavior on opacity { NumberAnimation { duration: Tone.quick } }
                    }
                    Glyph {
                        anchors.centerIn: parent
                        name: "eject"
                        size: 14
                        ink: ejectPress.containsMouse ? Lithic.fg : Lithic.fg3
                    }
                    MouseArea {
                        id: ejectPress
                        anchors.fill: parent
                        hoverEnabled: true
                        cursorShape: Qt.PointingHandCursor
                        Accessible.name: I18n.tr("Eject")
                        onClicked: root.ejectClicked()
                    }
                }
                Item {
                    id: unmount
                    objectName: root.unmountable ? "deviceUnmount" : ""
                    visible: root.unmountable
                    anchors.right: eject.visible ? eject.left : parent.right
                    anchors.rightMargin: eject.visible ? 2 : 0
                    anchors.verticalCenter: parent.verticalCenter
                    width: 18
                    height: 18

                    CutRect {
                        anchors.fill: parent
                        cut: Tone.rowCut
                        fill: unmountPress.pressed ? Tone.press : Tone.hover
                        opacity: unmountPress.pressed || unmountPress.containsMouse ? 1 : 0
                        Behavior on opacity { NumberAnimation { duration: Tone.quick } }
                    }
                    Glyph {
                        anchors.centerIn: parent
                        name: "logout"
                        size: 14
                        ink: unmountPress.containsMouse ? Lithic.fg : Lithic.fg3
                    }
                    MouseArea {
                        id: unmountPress
                        anchors.fill: parent
                        hoverEnabled: true
                        cursorShape: Qt.PointingHandCursor
                        Accessible.name: I18n.tr("Unmount")
                        onClicked: root.unmountClicked()
                    }
                }
                Item {
                    id: mount
                    objectName: root.mountable ? "deviceMount" : ""
                    visible: root.mountable
                    anchors.right: eject.visible ? eject.left : parent.right
                    anchors.rightMargin: eject.visible ? 2 : 0
                    anchors.verticalCenter: parent.verticalCenter
                    width: 18
                    height: 18

                    CutRect {
                        anchors.fill: parent
                        cut: Tone.rowCut
                        fill: mountPress.pressed ? Tone.press : Tone.hover
                        opacity: mountPress.pressed || mountPress.containsMouse ? 1 : 0
                        Behavior on opacity { NumberAnimation { duration: Tone.quick } }
                    }
                    Glyph {
                        anchors.centerIn: parent
                        name: "login"
                        size: 14
                        ink: mountPress.containsMouse ? Lithic.fg : Lithic.fg3
                    }
                    MouseArea {
                        id: mountPress
                        anchors.fill: parent
                        hoverEnabled: true
                        cursorShape: Qt.PointingHandCursor
                        Accessible.name: I18n.tr("Mount")
                        onClicked: root.mountClicked()
                    }
                }
            }
            Glyph {
                id: fold
                visible: root.folder && !root._engraved
                anchors.right: parent.right
                anchors.verticalCenter: parent.verticalCenter
                name: "expand_more"
                size: Math.min(18, Tone.navGlyph)
                ink: root.selected ? Tone.selectInk
                    : root._lit || root.holdsSelection ? Lithic.fg : Lithic.fg3
                rotation: root.expanded ? 180 : 0
                Behavior on rotation {
                    NumberAnimation { duration: Tone.move; easing.type: Easing.OutCubic }
                }
            }
            Label {
                id: count
                objectName: actions.visible ? "deviceTrailing" : ""
                visible: root.trailing.length > 0 && !root.notch && !fold.visible
                anchors.right: actions.visible ? actions.left : parent.right
                anchors.rightMargin: actions.visible ? 4 : 0
                anchors.verticalCenter: parent.verticalCenter
                text: root.trailing
                typeRole: root._engraved ? "monoSm" : "detail"
                inkRole: "fg3"
                // a shut folder says how much it holds; an open one shows it instead
                opacity: !root.expanded ? 1 : root._lit ? 0.6 : 0
                Behavior on opacity { NumberAnimation { duration: Tone.quick } }
            }
            Glyph {
                id: out
                visible: root.trailingGlyph.length > 0
                anchors.right: parent.right
                anchors.verticalCenter: parent.verticalCenter
                name: root.trailingGlyph
                size: root._engraved ? 14 : 18
                ink: Lithic.fg3
                opacity: root._lit ? 1 : 0.6
            }
            Rectangle {
                id: dot
                visible: root.notch
                anchors.right: parent.right
                anchors.verticalCenter: parent.verticalCenter
                width: 8
                height: 8
                radius: 4
                color: Tone.accent
                SequentialAnimation on scale {
                    running: dot.visible && !Lithic.reduceMotion
                    loops: 3
                    NumberAnimation { from: 1; to: 1.5; duration: 420; easing.type: Easing.OutCubic }
                    NumberAnimation { from: 1.5; to: 1; duration: 520; easing.type: Easing.InOutCubic }
                }
            }
        }
    }

    RowTooltip {
        objectName: root.ejectable ? "deviceEjectTip" : ""
        holder: root.tooltipParent
        anchorItem: eject
        text: I18n.tr("Eject")
    }
    RowTooltip {
        objectName: root.unmountable ? "deviceUnmountTip" : ""
        holder: root.tooltipParent
        anchorItem: unmount
        text: I18n.tr("Unmount")
    }
    RowTooltip {
        objectName: root.mountable ? "deviceMountTip" : ""
        holder: root.tooltipParent
        anchorItem: mount
        text: I18n.tr("Mount")
    }
}
