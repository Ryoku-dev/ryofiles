// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

import QtQuick
import QtQuick.Templates as T
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"

// Both the toolbar and the View menu operate on the live size setting.
Popover {
    id: popup
    menuFocus: false
    closePolicy: T.Popup.CloseOnEscape | T.Popup.CloseOnPressOutsideParent
    onOpened: slider.forceActiveFocus(Qt.PopupFocusReason)

    CutRect {
        implicitWidth: Math.max(Lithic.style.size.menuWidthMin, 220)
        implicitHeight: controls.implicitHeight + 2 * LithicTokens.space.s3
        part: "menu"
        shadow: "menu"
        fill: Tone.menuFill
        strokeColor: Tone.menuStroke
        strokeWidth: LithicTokens.size.hairline

        Column {
            id: controls
            anchors.centerIn: parent
            width: parent.width - 2 * LithicTokens.space.s2
            spacing: LithicTokens.space.s1

            Item {
                width: parent.width
                height: Math.max(title.implicitHeight, summary.implicitHeight)
                Label {
                    id: title
                    anchors.left: parent.left
                    anchors.leftMargin: LithicTokens.space.s2
                    anchors.right: summary.left
                    anchors.rightMargin: LithicTokens.space.s2
                    anchors.verticalCenter: parent.verticalCenter
                    text: I18n.tr("View size")
                    typeRole: "row"
                }
                Label {
                    id: summary
                    anchors.right: parent.right
                    anchors.rightMargin: LithicTokens.space.s2
                    anchors.verticalCenter: parent.verticalCenter
                    text: Config.sizeSummary
                    typeRole: "detail"
                    numeric: true
                }
            }

            Row {
                width: parent.width
                spacing: LithicTokens.space.s1

                Plaque {
                    part: "iconButton"
                    id: smaller
                    small: true
                    width: height
                    anchors.verticalCenter: parent.verticalCenter
                    kind: "quiet"
                    glyph: "remove"
                    accessibleName: I18n.tr("Decrease view size")
                    enabled: Config.sizeStep > 1
                    onClicked: Config.setSizeStep(Config.sizeStep - 1)
                }
                Slider {
                    id: slider
                    width: parent.width - smaller.width - larger.width - 2 * parent.spacing
                    anchors.verticalCenter: parent.verticalCenter
                    accessibleName: title.text
                    plane: Tone.menuFill
                    from: 1
                    to: Config.sizeCount
                    stepSize: 1
                    snapMode: T.Slider.SnapAlways
                    live: true
                    Binding on value { value: Config.sizeStep }
                    onMoved: Config.setSizeStep(value)
                    // the engraved style's slider has no handle of its own; a
                    // round design's face carries the knob
                    handle: CutRect {
                        visible: Tone.engraved
                        implicitWidth: Tone.engraved ? LithicTokens.size.sliderHandleWidth : 0
                        implicitHeight: Tone.engraved ? LithicTokens.size.sliderHandleHeight : 0
                        x: slider.leftPadding + slider.visualPosition * (slider.availableWidth - width)
                        anchors.verticalCenter: parent.verticalCenter
                        fill: Lithic.fg
                        cut: LithicTokens.cut.small
                    }
                }
                Plaque {
                    part: "iconButton"
                    id: larger
                    small: true
                    width: height
                    anchors.verticalCenter: parent.verticalCenter
                    kind: "quiet"
                    glyph: "add"
                    accessibleName: I18n.tr("Increase view size")
                    enabled: Config.sizeStep < Config.sizeCount
                    onClicked: Config.setSizeStep(Config.sizeStep + 1)
                }
            }
        }
    }
}
