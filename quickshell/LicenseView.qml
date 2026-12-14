// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

import QtQuick
import Quickshell
import Quickshell.Io
import Lithic
import Ryoku.Ui.Singletons

Item {
    id: root
    property bool failed: false

    function focusText() {
        view.cancelFlick();
        view.contentY = 0;
        view.forceActiveFocus(Qt.TabFocusReason);
    }

    // The checkout and both packages provide the same fixed resource.
    // No path comes from the file pane or the user's selection.
    FileView {
        id: license
        path: root.visible ? Quickshell.shellDir + "/../LICENSE" : ""
        printErrors: false
        onLoadFailed: root.failed = true
        onLoaded: root.failed = text().trim().length === 0
    }

    Flickable {
        id: view
        objectName: "licenseViewport"
        anchors.fill: parent
        anchors.rightMargin: rail.width + LithicTokens.space.s2
        boundsBehavior: Flickable.StopAtBounds
        clip: true
        contentWidth: width
        contentHeight: body.implicitHeight
        Keys.onPressed: event => {
            const end = Math.max(0, contentHeight - height);
            const line = body.lineHeight;
            let offset = contentY;
            switch (event.key) {
            case Qt.Key_Up: offset -= line; break;
            case Qt.Key_Down: offset += line; break;
            case Qt.Key_PageUp: offset -= height - line; break;
            case Qt.Key_PageDown: offset += height - line; break;
            case Qt.Key_Home: offset = 0; break;
            case Qt.Key_End: offset = end; break;
            default: return;
            }
            cancelFlick();
            contentY = Math.max(0, Math.min(end, offset));
            event.accepted = true;
        }
        Label {
            id: body
            objectName: "licenseText"
            width: view.width
            textFormat: Text.PlainText
            // Let Qt wrap each paragraph to the available width.
            text: root.failed ? I18n.tr("The local license file could not be read.")
                : !license.loaded ? I18n.tr("Loading license…")
                : license.text().split("\n\n").map((p, i) =>
                    p.trim().replace(/\n */g, i === 0 ? "\n" : " ")).join("\n\n")
            typeRole: "body"
            wrapMode: Text.Wrap
            elide: Text.ElideNone
        }
    }

    ScrollRail {
        id: rail
        anchors.right: parent.right
        height: parent.height
        flickable: view
    }
}
