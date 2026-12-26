// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Settings sidebar matching HubSidebar + NavTree + NavOutline: brand title,
// search field, travelling selection wash across pages, section outline under
// the active page, search results across all pages, and Updates at the foot.
import QtQuick
import QtQuick.Templates as T
import Lithic
import Ryoku.Ui as RyokuUi
import Ryoku.Ui.Singletons
import ".."
import "../Singletons"

Rectangle {
    id: root

    property int currentTab: 0
    property int currentSection: 0
    property var outline: []
    property var pages: []
    property var searchIndex: []
    property bool updateAvailable: false
    property string versionText: ""

    readonly property alias searchField: searchField
    readonly property string query: searchField.text.trim()
    readonly property bool searching: root.query.length > 0

    property int resultCursor: 0
    readonly property var results: {
        if (!root.searching) return [];
        const q = root.query.toLowerCase();
        const terms = q.split(/\s+/).filter(t => t.length > 0);
        const matches = [];
        for (let i = 0; i < root.searchIndex.length; i++) {
            const entry = root.searchIndex[i];
            const hay = (entry.label + " " + (entry.detail || "") + " " + (entry.crumb || "") + " " + (entry.kw || "")).toLowerCase();
            if (terms.every(t => hay.indexOf(t) >= 0))
                matches.push(entry);
        }
        return matches.slice(0, 24);
    }
    onResultsChanged: root.resultCursor = 0

    signal pageSelected(int tab)
    signal sectionSelected(int index)
    signal searchPicked(var entry)

    function focusSearch() {
        searchField.forceActiveFocus(Qt.ShortcutFocusReason);
        searchField.selectAll();
    }

    function clearSearch() {
        searchField.clear();
    }

    function moveResult(delta) {
        if (root.results.length === 0) return;
        root.resultCursor = Math.max(0, Math.min(root.results.length - 1, root.resultCursor + delta));
    }

    function pickCurrentResult() {
        if (root.results.length > 0 && root.results[root.resultCursor])
            root.searchPicked(root.results[root.resultCursor]);
    }

    color: Tone.side
    clip: true

    // Title line: RyokuMark + Settings (and Japanese gloss in engraved mode).
    Item {
        id: head
        x: 12
        y: 8
        width: root.width - 20
        height: Tone.engraved ? 40 : 48

        RyokuMark {
            id: brand
            anchors.left: parent.left
            anchors.leftMargin: Tone.engraved ? 2 : Tone.navInset
            anchors.verticalCenter: parent.verticalCenter
            width: 20
            height: 18
            ink: Lithic.fg
            accent: Tone.accent
        }

        Label {
            anchors.left: brand.right
            anchors.leftMargin: 10
            anchors.right: parent.right
            anchors.rightMargin: 4
            anchors.verticalCenter: parent.verticalCenter
            text: I18n.tr("Settings") + (Tone.engraved && UiPreferences.showJapaneseGloss ? "  設定" : "")
            typeRole: Tone.engraved ? "group" : "section"
            inkRole: Tone.engraved ? "fg2" : "fg"
            font.capitalization: Tone.engraved ? Font.AllUppercase : Font.MixedCase
            font.letterSpacing: Tone.engraved ? 1.6 : 0
            elide: Text.ElideRight
        }
    }

    Search {
        id: searchField
        objectName: "settingsSearch"
        x: Tone.engraved ? 10 : 12
        y: head.y + head.height + (Tone.engraved ? 2 : 4)
        width: root.width - x * 2
        height: Tone.engraved ? 36 : Math.min(44, implicitHeight)
        placeholderText: I18n.tr("Search settings")
        shortcutHint: "/"
        accessibleName: I18n.tr("Search settings")
        Keys.onUpPressed: root.moveResult(-1)
        Keys.onDownPressed: root.moveResult(1)
        Keys.onReturnPressed: root.pickCurrentResult()
        Keys.onEnterPressed: root.pickCurrentResult()
    }

    Item {
        id: body
        anchors.top: searchField.bottom
        anchors.topMargin: 10
        anchors.bottom: foot.top
        anchors.bottomMargin: 4
        x: 4
        width: root.width - 8

        Flickable {
            id: tree
            anchors.fill: parent
            contentWidth: width
            contentHeight: navCol.implicitHeight + 8
            clip: true
            boundsBehavior: Flickable.StopAtBounds
            opacity: root.searching ? 0 : 1
            visible: opacity > 0
            Behavior on opacity { NumberAnimation { duration: Tone.quick; easing.type: Easing.OutCubic } }

            RyokuUi.WheelScroll { acceptedDevices: PointerDevice.Mouse }
            PadScroll {}

            // Travelling liquid selection wash across pages (0, 1, 3), matching Hub's NavTree.
            // Uses reactive pageBlock.y + navRow.y so collapsing outlines never strand the wash.
            property int _lastTab: root.currentTab
            property bool animateMark: false
            Component.onCompleted: {
                mark.key = "tab:" + root.currentTab;
                mark.jump();
                Qt.callLater(() => tree.animateMark = true);
            }
            Connections {
                target: root
                function onCurrentTabChanged() {
                    const fromFoot = tree._lastTab === 2;
                    tree._lastTab = root.currentTab;
                    mark.key = "tab:" + root.currentTab;
                    if (fromFoot)
                        mark.jump();
                }
            }

            LiquidMark {
                id: mark
                objectName: "settingsNavMark"
                // built rows are counted: Settings loads in the background, so
                // the first look can come before the row exists
                property int built: 0
                readonly property Item activeHolder: {
                    void mark.built;
                    for (let i = 0; i < pageRepeater.count; i++) {
                        const holder = pageRepeater.itemAt(i);
                        if (holder && holder.pageTab === root.currentTab)
                            return holder;
                    }
                    return null;
                }
                visible: !!activeHolder
                animate: tree.animateMark
                targetX: Tone.navEdge
                targetWidth: Math.max(0, tree.width - Tone.navEdge * 2)
                targetY: activeHolder ? activeHolder.treeY : 0
                targetHeight: activeHolder ? activeHolder.rowItem.height : 0
                part: "nav"
                fill: Tone.select
            }

            Column {
                id: navCol
                width: tree.width
                spacing: 2

                Repeater {
                    id: pageRepeater
                    model: root.pages.filter(p => p.tab !== 2)
                    onItemAdded: mark.built++

                    delegate: Column {
                        id: pageBlock
                        required property var modelData
                        readonly property int pageTab: modelData.tab
                        readonly property alias rowItem: navRow
                        readonly property real treeY: pageBlock.y + navRow.y
                        readonly property bool active: root.currentTab === modelData.tab
                        readonly property bool showOutline: active && root.outline.length >= 2
                        width: navCol.width

                        SettingsNavRow {
                            id: navRow
                            objectName: "nav_" + pageBlock.modelData.id
                            width: pageBlock.width
                            numeral: pageBlock.modelData.number
                            glyph: pageBlock.modelData.glyph
                            gloss: pageBlock.modelData.gloss
                            text: pageBlock.modelData.title
                            selected: pageBlock.active
                            wash: false
                            onClicked: root.pageSelected(pageBlock.modelData.tab)
                        }

                        // Active page's sections hung under its row, matching Hub's NavOutline.
                        Item {
                            id: outlineWrap
                            width: pageBlock.width
                            height: pageBlock.showOutline ? outlineList.implicitHeight + 4 : 0
                            visible: height > 0
                            clip: true
                            Behavior on height {
                                NumberAnimation { duration: Tone.unfold; easing.type: Easing.OutCubic }
                            }

                            readonly property real rowHeight: Tone.engraved ? 26 : 32
                            readonly property real textStart: Tone.engraved ? 55 : Tone.navText + 12

                            Rectangle {
                                visible: Tone.engraved
                                anchors.left: parent.left
                                anchors.leftMargin: 36
                                y: 0
                                width: 1
                                height: Math.max(0, outlineList.implicitHeight - outlineWrap.rowHeight / 2)
                                color: Tone.guide
                            }

                            Column {
                                id: outlineList
                                width: parent.width

                                Repeater {
                                    model: pageBlock.showOutline ? root.outline : []
                                    delegate: T.AbstractButton {
                                        id: outlineLine
                                        required property string modelData
                                        required property int index
                                        readonly property bool here: outlineLine.index === root.currentSection
                                        width: outlineList.width
                                        height: Math.max(outlineWrap.rowHeight, outlineTitle.implicitHeight + 10)
                                        hoverEnabled: true
                                        focusPolicy: Qt.TabFocus
                                        Accessible.role: Accessible.Button
                                        Accessible.name: outlineLine.modelData
                                        onClicked: root.sectionSelected(outlineLine.index)

                                        background: Item {
                                            CutRect {
                                                anchors.fill: parent
                                                anchors.leftMargin: Tone.engraved ? 46 : Tone.navText - 4
                                                anchors.rightMargin: Tone.navEdge
                                                part: "nav"
                                                pressSource: outlineLine
                                                fill: outlineLine.down ? Tone.press : Tone.hover
                                                opacity: outlineLine.hovered || outlineLine.visualFocus ? 1 : 0
                                                Behavior on opacity { NumberAnimation { duration: Tone.quick } }
                                                FocusRing {
                                                    anchors.fill: parent
                                                    keyboardFocusVisible: outlineLine.visualFocus
                                                    part: "nav"
                                                }
                                            }
                                        }

                                        contentItem: Item {
                                            Rectangle {
                                                visible: Tone.engraved
                                                anchors.left: parent.left
                                                anchors.leftMargin: 36 - width / 2 + 0.5
                                                anchors.verticalCenter: parent.verticalCenter
                                                width: outlineLine.here ? 7 : 5
                                                height: width
                                                radius: width / 2
                                                color: outlineLine.here ? Tone.accent : Tone.side
                                                border.width: outlineLine.here ? 0 : 1
                                                border.color: outlineLine.hovered ? Lithic.fg2 : Tone.guide
                                                Behavior on width { NumberAnimation { duration: Tone.move; easing.type: Easing.OutBack; easing.overshoot: 2 } }
                                                Behavior on color { ColorAnimation { duration: Tone.quick } }
                                            }
                                            Label {
                                                id: outlineTitle
                                                wrapMode: Text.Wrap
                                                maximumLineCount: 2
                                                anchors.left: parent.left
                                                anchors.leftMargin: outlineWrap.textStart + (Tone.engraved && outlineLine.hovered && !outlineLine.here ? 2 : 0)
                                                anchors.right: parent.right
                                                anchors.rightMargin: Tone.engraved ? 10 : Tone.navEdge + 12
                                                anchors.verticalCenter: parent.verticalCenter
                                                text: outlineLine.modelData
                                                typeRole: Tone.engraved ? "caption" : "detail"
                                                ink: outlineLine.here ? (Tone.engraved ? Lithic.fg : Tone.accent)
                                                    : outlineLine.hovered ? Lithic.fg2
                                                    : Tone.engraved ? Lithic.fg3 : Lithic.fg2
                                                font.weight: !outlineLine.here ? Font.Normal : Tone.engraved ? Font.DemiBold : Font.Medium
                                                Behavior on anchors.leftMargin { NumberAnimation { duration: Tone.move; easing.type: Easing.OutCubic } }
                                                Behavior on ink { ColorAnimation { duration: Tone.quick } }
                                            }
                                        }
                                    }
                                }
                            }
                        }
                    }
                }
            }
        }

        ScrollRail {
            flickable: tree
            visible: tree.visible && overflowing
            anchors.top: parent.top
            anchors.bottom: parent.bottom
            anchors.right: parent.right
            anchors.rightMargin: -3
        }

        Flickable {
            id: resultsFlick
            anchors.fill: parent
            anchors.leftMargin: 4
            anchors.rightMargin: 4
            contentWidth: width
            contentHeight: resultsCol.implicitHeight + 8
            clip: true
            boundsBehavior: Flickable.StopAtBounds
            opacity: root.searching ? 1 : 0
            visible: opacity > 0
            Behavior on opacity { NumberAnimation { duration: Tone.quick; easing.type: Easing.OutCubic } }

            Column {
                id: resultsCol
                width: resultsFlick.width
                spacing: 2

                Label {
                    visible: root.results.length === 0
                    width: parent.width
                    padding: LithicTokens.space.s3
                    text: I18n.tr("No settings match \u201c%1\u201d").arg(root.query)
                    typeRole: "detail"
                    inkRole: "fg3"
                    wrapMode: Text.Wrap
                    elide: Text.ElideNone
                }

                Repeater {
                    model: root.results
                    delegate: T.AbstractButton {
                        id: hit
                        required property var modelData
                        required property int index
                        readonly property bool chosen: hit.index === root.resultCursor
                        readonly property bool lit: hit.hovered || hit.visualFocus || hit.chosen
                        width: resultsCol.width
                        height: hitText.implicitHeight + 14
                        hoverEnabled: true
                        focusPolicy: Qt.TabFocus
                        onClicked: root.searchPicked(hit.modelData)

                        background: CutRect {
                            anchors.fill: parent
                            part: "nav"
                            fill: hit.chosen ? Tone.select : hit.down ? Tone.press : hit.lit ? Tone.hover : "transparent"
                            Behavior on fill { ColorAnimation { duration: Tone.quick } }
                        }

                        contentItem: Column {
                            id: hitText
                            anchors.left: parent.left
                            anchors.leftMargin: 10
                            anchors.right: parent.right
                            anchors.rightMargin: 10
                            anchors.verticalCenter: parent.verticalCenter
                            spacing: 2

                            Label {
                                width: parent.width
                                text: hit.modelData.label
                                typeRole: "label"
                                ink: hit.chosen ? Tone.selectInk : Lithic.fg
                                elide: Text.ElideRight
                            }
                            Label {
                                width: parent.width
                                text: hit.modelData.crumb
                                typeRole: "caption"
                                ink: hit.chosen ? Tone.selectInk : Lithic.fg3
                                opacity: hit.chosen ? 0.85 : 1
                                elide: Text.ElideRight
                            }
                        }
                    }
                }
            }
        }
    }

    Rectangle {
        anchors.bottom: foot.top
        x: 12
        width: root.width - 24
        height: 1
        color: Tone.line
        opacity: tree.contentHeight > tree.height && !tree.atYEnd ? 1 : 0
        Behavior on opacity { NumberAnimation { duration: Tone.quick } }
    }

    Item {
        id: foot
        anchors.bottom: parent.bottom
        anchors.bottomMargin: 8
        x: 4
        width: root.width - 8
        height: updatesRow.height

        SettingsNavRow {
            id: updatesRow
            objectName: "nav_updates"
            width: parent.width
            numeral: "05"
            glyph: "system_update"
            gloss: "更"
            text: I18n.tr("Updates")
            selected: root.currentTab === 2
            notch: root.updateAvailable
            trailing: root.updateAvailable ? "" : root.versionText
            wash: selected
            onClicked: root.pageSelected(2)
        }
    }
}
