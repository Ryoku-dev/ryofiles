// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// What a line in the find bar asks for: "photos in lisbon over 5 mb" is a
// kind, a place and a size, and the words that are left are a name. All of it
// is read here, by plain rules. One word alone is always a name, so a folder
// called Music is found by typing music.
// ponytail: English words only; give each language its own list when one asks
var kinds = {
    image: ["photo", "photos", "picture", "pictures", "image", "images"],
    dir: ["folder", "folders"],
    document: ["document", "documents", "doc", "docs", "pdf", "pdfs"],
    text: ["note", "notes", "script", "scripts", "code"],
    audio: ["sound", "sounds", "music", "song", "songs", "audio"],
    video: ["video", "videos", "film", "films", "movie", "movies"],
    archive: ["archive", "archives", "zip", "zips"]
};
var labels = { image: "Images", dir: "Folders", document: "Documents", text: "Text", audio: "Audio", video: "Video", archive: "Archives" };
var times = [[/\btoday\b/, "today", "Today"], [/\b(this|last|past) week\b/, "7d", "Last 7 days"],
    [/\b(this|last|past) month\b/, "30d", "Last 30 days"], [/\bthis year\b/, "year", "This year"]];
var filler = ["the", "a", "my", "all", "from", "in", "of", "with", "files", "file", "that", "are"];

function _plain(text) { return text.replace(/[.*+?^${}()|[\]\\]/g, "\\$&"); }

// places: [{ name, path }], the folders a line may name. names: words the
// reader wants taken as part of a name after all.
// Returns { text, filters, root, chips: [{ kind, label, words }] }; filters
// holds only what was asked for.
function parse(line, places, names) {
    const keep = names || [];
    let rest = " " + String(line || "").trim() + " ";
    const out = { text: String(line || "").trim(), filters: {}, root: "", chips: [] };
    if (out.text.indexOf(" ") < 0) return out;
    const low = () => rest.toLowerCase();
    const take = (found, chip) => {
        chip.words = found[0].trim();
        if (keep.indexOf(chip.words.toLowerCase()) >= 0) return false;
        rest = rest.slice(0, found.index) + " " + rest.slice(found.index + found[0].length);
        out.chips.push(chip);
        return true;
    };
    const known = (places || []).slice().sort((a, b) => b.name.length - a.name.length);
    for (const place of known) {
        const found = low().match(new RegExp("\\s(from|in) " + _plain(place.name.toLowerCase()) + "(?=\\s)"));
        if (!found) continue;
        if (take(found, { kind: "place", label: place.name })) out.root = place.path;
        break;
    }
    const size = low().match(/\s(over|above|larger than|bigger than|under|below|smaller than) (\d+(?:\.\d+)?) ?(kb|mb|gb)(?=\s)/);
    if (size) {
        const most = /under|below|smaller/.test(size[1]);
        const mb = Number(size[2]) * (size[3] === "gb" ? 1024 : size[3] === "kb" ? 1 / 1024 : 1);
        if (take(size, { kind: most ? "max" : "min", label: size[2] + " " + size[3].toUpperCase() }))
            out.filters[most ? "maxSize" : "minSize"] = String(Math.round(mb * 1000) / 1000);
    }
    for (const time of times) {
        const found = low().match(time[0]);
        if (!found) continue;
        if (take(found, { kind: "date", label: time[2] })) out.filters.date = time[1];
        break;
    }
    kindSearch: for (const kind in kinds) for (const word of kinds[kind]) {
        const found = low().match(new RegExp("\\s" + word + "(?=\\s)"));
        if (!found) continue;
        if (take(found, { kind: "type", label: labels[kind] })) out.filters.type = kind;
        break kindSearch;
    }
    const words = rest.trim().split(/\s+/).filter(word => word);
    out.text = (out.chips.length ? words.filter(word => filler.indexOf(word.toLowerCase()) < 0) : words).join(" ");
    return out;
}

if (typeof module !== "undefined" && module.exports) module.exports = { parse: parse, labels: labels };
