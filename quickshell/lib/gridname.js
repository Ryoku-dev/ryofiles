// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Display only. Keep the original name intact for selection and file operations.
// Prefer filename separators and camelCase boundaries to splitting a word.
// An extension stays with its dot, on the next line if it has to.
function breakAt(text, fit, camelCase) {
    var dot = 0;
    for (var i = fit; i > 1; --i) {
        if (text[i - 1] === "." && /^[A-Za-z0-9]{1,5}$/.test(text.slice(i))) {
            dot = i - 1;
            continue;
        }
        if (/[\s_.+&=,;:)\]}-]/.test(text[i - 1]) || /[([{]/.test(text[i]))
            return i;
        if (camelCase && /[a-z]/.test(text[i - 1]) && /[A-Z]/.test(text[i]))
            return i;
    }
    return dot || fit;
}

// Shaping changes at a line break, especially for joined letters. Check
// the finished line and ask Qt for a shorter one if it grew too wide.
function fitLine(text, width, metrics, camelCase, last) {
    var available = width;
    while (available > 0) {
        var line;
        if (last) {
            line = metrics.lastLine(text, available);
        } else {
            var fit = metrics.prefixLength(text, available);
            if (fit <= 0) return "";
            line = fit >= text.length ? text : text.slice(0, breakAt(text, fit, camelCase));
        }
        var excess = Math.max(metrics.advanceWidth(line), metrics.boundingRect(line).width) - width;
        if (excess <= 0) return line;
        available -= Math.ceil(excess);
    }
    return "";
}

function layout(name, width, limit, metrics) {
    if (width <= 0 || !name) return "";
    var rest = name.replace(/[\r\n\u2028\u2029]/g, "↵");
    var camelCase = !/\s/.test(rest);
    var lines = [];
    while (rest && lines.length < limit) {
        var line = fitLine(rest, width, metrics, camelCase, lines.length === limit - 1);
        if (!line) {
            lines.push(metrics.lastLine(rest, width));
            break;
        }
        lines.push(line);
        rest = rest.slice(line.length);
    }
    return lines.join("\n");
}

if (typeof module !== "undefined" && module.exports)
    module.exports = { layout: layout };
