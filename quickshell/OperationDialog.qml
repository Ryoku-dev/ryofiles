// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// One small prompt for file operations: rename, destination or confirmation.
// The shape and controls come from Lithic, so the dialog follows the live style.
import QtQuick
import QtQuick.Controls as Controls
import Lithic
import Ryoku.Ui.Singletons

Dialog {
    id: dialog

    property string prompt: ""
    property string fieldLabel: ""
    property string initialText: ""
    property string confirmLabel: "Confirm"
    property string cancelLabel: I18n.tr("Cancel")
    property bool needsText: true
    property bool busy: false

    signal confirmed(string text)
    // Closing without confirming (Cancel, Escape or an outside press) tells
    // flows that treat a dismissal as an answer, like the update prompt.
    signal dismissed()

    property bool _submitted: false

    title: dialog.prompt
    dialogWidth: 460
    closePolicy: dialog.busy ? 0 : (Controls.Popup.CloseOnEscape | Controls.Popup.CloseOnPressOutside)
    actions: [
        { text: dialog.cancelLabel, kind: "quiet", enabled: !dialog.busy },
        { text: dialog.confirmLabel, kind: "gold", enabled: !dialog.busy && (!dialog.needsText || field.text.length > 0), closeOnTrigger: false }
    ]
    onActionTriggered: index => {
        if (index === 1)
            dialog.submit();
    }

    function openFor(prompt, label, initial, confirm, withField, cancel, selected) {
        dialog.prompt = prompt;
        dialog.fieldLabel = label;
        dialog.initialText = initial || "";
        dialog.confirmLabel = confirm;
        dialog.cancelLabel = cancel || I18n.tr("Cancel");
        dialog.needsText = withField !== false;
        field.text = dialog.initialText;
        dialog.open();
        if (dialog.needsText)
            field.forceActiveFocus();
        // a rename keeps the extension unless you ask for it
        if (selected)
            field.select(0, selected);
    }

    function submit() {
        dialog._submitted = true;
        dialog.close();
        dialog.confirmed(field.text);
    }

    onClosed: {
        if (!dialog._submitted)
            dialog.dismissed();
        dialog._submitted = false;
    }

    Column {
        width: parent ? parent.width : 0
        spacing: LithicTokens.space.s3

        Label {
            width: parent.width
            text: dialog.fieldLabel
            typeRole: "body"
            inkRole: "fg2"
            // RF-003: confirmations have no field, so show the label when it has text.
            visible: dialog.fieldLabel.length > 0
            wrapMode: Text.Wrap
            elide: Text.ElideNone
        }

        TextField {
            id: field
            width: parent.width
            label: dialog.fieldLabel
            text: dialog.initialText
            visible: dialog.needsText
            onAccepted: dialog.submit()
        }
    }
}
