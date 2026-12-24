// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// The little picture of something kept, and how it moves under the pointer. A
// search is a sheet under a lens, a workspace a stack of tabs that fans out, a
// recipe a chain of signs that hop one after another. A glass is the lens
// alone, for a folder of searches.
import QtQuick
import Lithic
import "Singletons"

Item {
    id: root
    property string kind: "search"
    // what is on it: the sign of what is looked for, or of the first steps
    property var signs: []
    // 0 at rest, 1 under the pointer; it may swing over
    property real lifted: 0
    implicitWidth: 46
    implicitHeight: 40

    component Sheet: CutRect {
        design: Lithic.style.shape === "round" ? "native" : ""
        cut: 5
        fill: Tone.folderFront
        strokeWidth: 1.1
        strokeColor: Tone.folderLine
    }

    Loader {
        anchors.fill: parent
        sourceComponent: root.kind === "workspace" ? tabs : root.kind === "recipe" ? chain : root.kind === "glass" ? glassOnly : lens
    }

    // the lens: a pane of glass with a magnifier, which swings up under the pointer.
    // inner is the sign of what is looked for, when it stands on a folder.
    component Glass: Item {
        property string inner: ""
        property real lifted: 0
        Rectangle {
            x: 21 - 5 * lifted
            y: 15 - 5 * lifted
            width: 17
            height: 17
            radius: 8.5
            color: Lithic.alpha(Tone.pane, 0.72)
            scale: glass.scale
        }
        Sign {
            visible: parent.inner !== ""
            x: 24 - 5 * lifted
            y: 18 - 5 * lifted
            name: parent.inner
            size: 11
            weight: 2
            ink: Lithic.fg2
            scale: glass.scale
        }
        Sign {
            id: glass
            x: 18 - 5 * lifted
            y: 12 - 5 * lifted
            name: "search"
            size: 26
            weight: 1.9
            ink: Tone.accent
            scale: 1 + 0.1 * lifted
        }
    }

    Component {
        id: lens
        Item {
            Sheet {
                x: 5
                y: 2
                width: 29
                height: 35
                fill: Tone.chosenFill
                rotation: -5 - 4 * root.lifted
                Sign { anchors.centerIn: parent; anchors.verticalCenterOffset: -3; name: root.signs[0] || "description"; size: 16; ink: Lithic.fg2 }
            }
            Glass { lifted: root.lifted }
        }
    }
    // the lens alone, to lie on a folder
    Component { id: glassOnly; Glass { lifted: root.lifted; inner: root.signs[0] || "description" } }
    Component {
        id: tabs
        Item {
            Repeater {
                model: 3
                Item {
                    required property int index
                    // the last one lies in front
                    readonly property real away: 2 - index
                    x: 3 + 2 * away + 1.5 * away * root.lifted
                    y: 12 - 5 * away - 2 * away * root.lifted
                    width: 36 - 4 * away
                    height: 26
                    rotation: -3 * away * root.lifted
                    transformOrigin: Item.Bottom
                    Sheet {
                        width: 15
                        height: 11
                        cut: 3
                        fill: parent.index === 2 ? Tone.accent : Tone.folderBack
                        strokeWidth: parent.index === 2 ? 0 : 1.1
                    }
                    Sheet {
                        y: 5
                        width: parent.width
                        height: 21
                        fill: parent.index === 2 ? Tone.chosenFill : Tone.folderBack
                    }
                }
            }
        }
    }
    Component {
        id: chain
        Item {
            readonly property var steps: root.signs.length ? root.signs.slice(0, 3) : ["add"]
            Rectangle {
                visible: parent.steps.length > 1
                x: 10
                y: 19
                width: 13 * (parent.steps.length - 1)
                height: 1.5
                color: Tone.folderLine
            }
            Repeater {
                model: parent.steps
                Sheet {
                    required property string modelData
                    required property int index
                    // each hops a little after the one before it
                    readonly property real hop: Math.sin(Math.PI * Math.max(0, Math.min(1, root.lifted * 1.8 - index * 0.35)))
                    x: 13 * index
                    y: 10 + (index % 2 ? 6 : -3) - 6 * hop
                    width: 20
                    height: 20
                    fill: index === 0 ? Tone.accent : index === 1 ? Tone.chosenFill : Tone.folderBack
                    strokeWidth: index === 0 ? 0 : 1.1
                    Sign { anchors.centerIn: parent; name: modelData; size: 13; weight: 2; ink: parent.index === 0 ? Tone.accentInk : Lithic.fg }
                }
            }
        }
    }
}
