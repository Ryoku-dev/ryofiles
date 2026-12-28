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
    // the field takes a password
    property bool secret: false
    property string help: ""
    // names already used here; typing one keeps the dialog open and says so
    property var taken: []

    // Enter confirms what one Undo brings back; anything else starts on Cancel.
    property bool undoable: false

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
        field.errorText = "";
        dialog.open();
        if (dialog.needsText)
            field.forceActiveFocus();
        // a rename keeps the extension unless you ask for it
        if (selected)
            field.select(0, selected);
    }

    function complain(text) { field.errorText = text; }

    function submit() {
        if (dialog.needsText && field.text !== dialog.initialText && dialog.taken.includes(field.text)) {
            field.errorText = I18n.tr("Something with that name is already there");
            field.forceActiveFocus();
            return;
        }
        const text = field.text;
        dialog._submitted = true;
        dialog.close();
        dialog.confirmed(text);
    }

    // Without a field the keyboard starts on a button, and shows which one.
    onOpened: {
        if (dialog.needsText) return;
        let button = dialog.contentItem.Window.activeFocusItem;
        if (button && dialog.undoable) button = button.nextItemInFocusChain();
        if (!button) return;
        button.forceActiveFocus(Qt.TabFocusReason);
        if (button.focusReason !== undefined) button.focusReason = Qt.TabFocusReason;
    }

    onClosed: {
        dialog.undoable = false;
        dialog.secret = false;
        dialog.help = "";
        dialog.taken = [];
        field.text = "";
        if (!dialog._submitted)
            dialog.dismissed();
        dialog._submitted = false;
    }

    Column {
        width: parent ? parent.width : 0
        spacing: LithicTokens.space.s3

        Label {
            objectName: "operationLabel"
            width: parent.width
            text: dialog.fieldLabel
            typeRole: dialog.needsText ? "detail" : "body"
            inkRole: "fg2"
            // It holds a file's name. The field's own label has one line and would run out of the dialog.
            visible: dialog.fieldLabel.length > 0
            wrapMode: Text.Wrap
            elide: Text.ElideNone
        }

        TextField {
            id: field
            width: parent.width
            Accessible.name: dialog.fieldLabel
            helpText: dialog.help
            secret: dialog.secret
            text: dialog.initialText
            onTextEdited: errorText = ""
            visible: dialog.needsText
            onAccepted: dialog.submit()
        }
    }
}
