// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Turns the backend's pieces into the small markup Qt's text draws. Every word
// from a file is escaped here, so a file cannot bring markup of its own.

function escaped(text) {
    return String(text).replace(/&/g, "&amp;").replace(/</g, "&lt;")
        .replace(/>/g, "&gt;").replace(/"/g, "&quot;");
}

// Qt folds blanks together. A line of code keeps them; the last blank of a run
// stays a real one, so a long line can still break there.
function spaced(text) {
    return escaped(text).replace(/^ +/, run => "&nbsp;".repeat(run.length))
        .replace(/ {2,}/g, run => "&nbsp;".repeat(run.length - 1) + " ");
}

// One line of code. inks maps a piece's kind to a colour.
function codeLine(pieces, inks) {
    let out = "";
    let start = true;
    for (let i = 0; i < pieces.length; i++) {
        const kind = pieces[i][0];
        // Only a run at the very start of the line is indentation.
        const words = start ? spaced(pieces[i].slice(1))
            : escaped(pieces[i].slice(1)).replace(/ {2,}/g, run => "&nbsp;".repeat(run.length - 1) + " ");
        const ink = inks[kind];
        out += ink ? "<font color=\"" + ink + "\">" + words + "</font>" : words;
        start = false;
    }
    return out;
}

function plainLine(pieces) {
    let out = "";
    for (let i = 0; i < pieces.length; i++) out += pieces[i].slice(1);
    return out;
}

function plainText(lines) {
    return lines.map(plainLine).join("\n");
}

// Only a web address opens from a page. Anything else a link names (a file, a
// command, a script) stays words.
function webAddress(link) {
    return /^https?:\/\/[^\s"<>]+$/i.test(link) ? link : "";
}

// The words of a Markdown item. look: { link, code, plate, mono, size }.
function words(pieces, look) {
    let out = "";
    for (let i = 0; i < pieces.length; i++) {
        const text = pieces[i].slice(1);
        switch (pieces[i][0]) {
        case "b": out += "<b>" + escaped(text) + "</b>"; break;
        case "i": out += "<i>" + escaped(text) + "</i>"; break;
        case "B": out += "<b><i>" + escaped(text) + "</i></b>"; break;
        case "s": out += "<s>" + escaped(text) + "</s>"; break;
        case "c":
            out += "<span style=\"font-family:'" + look.mono + "'; color:" + look.code
                + "; font-size:" + look.size + "px; background-color:" + look.plate + "\">\u2009" + escaped(text) + "\u2009</span>";
            break;
        case "l": {
            const at = text.indexOf("\n");
            const link = webAddress(text.slice(0, at));
            const label = escaped(text.slice(at + 1));
            out += link ? "<a href=\"" + escaped(link) + "\" style=\"color:" + look.link + "\">" + label + "</a>"
                : "<span style=\"color:" + look.link + "\">" + label + "</span>";
            break;
        }
        default: out += escaped(text);
        }
    }
    return out;
}

// Whether the reader should be asked about an entry. The backend decides what
// is text; this only leaves out what never is.
function mayRead(kind) {
    return kind === "text" || kind === "file" || kind === "link";
}

if (typeof module !== "undefined" && module.exports) {
    module.exports = {
        escaped: escaped,
        codeLine: codeLine,
        plainLine: plainLine,
        plainText: plainText,
        webAddress: webAddress,
        words: words,
        mayRead: mayRead
    };
}
