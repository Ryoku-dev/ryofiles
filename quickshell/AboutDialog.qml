// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

import QtQuick
import Lithic
import Ryoku.Ui.Singletons
import "Singletons"

Dialog {
    id: dialog
    objectName: "aboutDialog"
    property bool reading: false
    property bool linkFailed: false
    readonly property string repository: "https://github.com/clem612/ryofiles"

    title: reading ? I18n.tr("GNU GPLv3") : I18n.tr("About Ryofiles")
    onClosed: {
        reading = false;
        linkFailed = false;
    }

    Column {
        width: parent.width
        spacing: LithicTokens.space.s3

        Column {
            width: parent.width
            visible: !dialog.reading
            spacing: LithicTokens.space.s2
            Label {
                objectName: "aboutVersion"
                text: I18n.tr("Version %1 (pre-alpha)").arg(Config.version)
                typeRole: "label"
                inkRole: "fg2"
            }
            Label {
                width: parent.width
                text: I18n.tr("Copyright © 2026 Ryofiles contributors")
                wrapMode: Text.Wrap
                elide: Text.ElideNone
            }
            Label {
                width: parent.width
                text: I18n.tr("You can share and modify Ryofiles under the GNU General Public License, version 3 only. Ryofiles comes without warranty.")
                wrapMode: Text.Wrap
                elide: Text.ElideNone
            }
        }

        LicenseView {
            id: license
            width: parent.width
            height: dialog.parent ? Math.min(dialog.parent.height / 2, dialog.width) : 0
            visible: dialog.reading
        }

        Flow {
            width: parent.width
            spacing: LithicTokens.space.s2
            Plaque {
                id: toggle
                objectName: "viewLicense"
                kind: "tonal"
                text: dialog.reading ? I18n.tr("Back") : I18n.tr("View license")
                onClicked: {
                    dialog.reading = !dialog.reading;
                    if (dialog.reading) license.focusText();
                    else toggle.forceActiveFocus(Qt.TabFocusReason);
                }
            }
            Plaque {
                objectName: "sourceCode"
                visible: !dialog.reading
                kind: "quiet"
                glyph: "open_in_new"
                text: I18n.tr("Source code")
                onClicked: dialog.linkFailed = !Qt.openUrlExternally(dialog.repository)
            }
            Plaque {
                objectName: "closeAbout"
                text: I18n.tr("Close")
                kind: "gold"
                onClicked: dialog.close()
            }
        }

        Label {
            width: parent.width
            visible: !dialog.reading && dialog.linkFailed
            text: I18n.tr("Could not open the browser. Source code is at %1").arg(dialog.repository)
            inkRole: "jasper"
            wrapMode: Text.Wrap
            elide: Text.ElideNone
        }
    }
}
