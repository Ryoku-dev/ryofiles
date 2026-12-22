// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Pure summary shape for the properties dialog. QML owns translation and
// formatting; this module only turns one batched stat reply into sections.
function basename(path) {
    const cut = String(path || "").lastIndexOf("/");
    return cut >= 0 ? path.slice(cut + 1) : (path || "");
}

function dirname(path) {
    const cut = String(path || "").lastIndexOf("/");
    if (cut <= 0) return "/";
    return path.slice(0, cut);
}

function unique(values) {
    const seen = [];
    for (const value of values) {
        if (value && seen.indexOf(value) < 0) seen.push(value);
    }
    return seen;
}

function sharedParent(paths) {
    let parts = dirname(paths[0]).split("/");
    for (const path of paths.slice(1)) {
        const next = dirname(path).split("/");
        let same = 0;
        while (same < parts.length && same < next.length && parts[same] === next[same])
            same++;
        parts = parts.slice(0, same);
    }
    return parts.join("/") || "/";
}

function row(label, value, kind) {
    return { label: label, value: value, kind: kind || "text" };
}

function section(title, gloss, rows) {
    return { title: title, gloss: gloss, rows: rows };
}

// Replace a directory's inode size with its recursive size and keep the walk's
// counts separately. Direct child counts stay as stat reported them.
function mergeSizes(stats, sizes) {
    const byPath = {};
    for (const size of sizes || []) {
        if (size && !size.error && size.path) byPath[size.path] = size;
    }
    return (stats || []).map(stat => {
        const size = byPath[stat.path];
        if (!size) return stat;
        return Object.assign({}, stat, {
            size: size.size,
            recursiveFiles: size.files,
            recursiveFolders: size.folders
        });
    });
}

function formatOctal(mode) {
    if (typeof mode !== "number" || mode < 0 || mode > 0o777) return "";
    return "0" + (mode & 0o777).toString(8).padStart(3, "0");
}

function hasPermBit(mode, bit) {
    return typeof mode === "number" && mode >= 0 && ((mode & bit) === bit);
}

function togglePermBit(mode, bit) {
    if (typeof mode !== "number" || mode < 0) return -1;
    return (mode & 0o777) ^ bit;
}

function permissionsInfo(paths, good, options) {
    if (!paths.length || !good.length || good.length !== paths.length) {
        return { editable: false, paths: [], mode: -1, text: "", octal: "", reason: "unavailable" };
    }
    if (options && options.atTrash) {
        return { editable: false, paths: paths.slice(), mode: -1, text: "", octal: "", reason: "trash" };
    }
    if (good.some(stat => stat.kind === "link")) {
        return {
            editable: false, paths: paths.slice(), mode: -1,
            text: good.length === 1 ? (good[0].permissions || "") : "Mixed",
            octal: "", reason: "link"
        };
    }
    if (good.some(stat => typeof stat.mode !== "number" || stat.mode < 0 || stat.mode > 0o777)) {
        return {
            editable: false, paths: paths.slice(), mode: -1,
            text: good.length === 1 ? (good[0].permissions || "") : "",
            octal: "", reason: "unavailable"
        };
    }
    const firstMode = good[0].mode;
    const sameMode = good.every(stat => stat.mode === firstMode);
    if (!sameMode) {
        return {
            editable: false, paths: paths.slice(), mode: -1,
            text: "Mixed", octal: "", reason: "mixed"
        };
    }
    return {
        editable: true,
        paths: paths.slice(),
        mode: firstMode,
        text: good[0].permissions || "",
        octal: formatOctal(firstMode),
        reason: ""
    };
}

function applyPermissionUpdate(summary, mode, permissions) {
    if (!summary) return summary;
    const nextSections = (summary.sections || []).map(sec => {
        if (sec.title !== "Ownership") return sec;
        return Object.assign({}, sec, {
            rows: (sec.rows || []).map(r => r.label === "Permissions"
                ? Object.assign({}, r, { value: permissions })
                : r)
        });
    });
    const prevPerms = summary.permissions || {};
    return Object.assign({}, summary, {
        sections: nextSections,
        permissions: Object.assign({}, prevPerms, {
            mode: mode,
            text: permissions,
            octal: formatOctal(mode)
        })
    });
}

function summarize(paths, stats, options) {
    const list = (paths || []).filter(path => !!path);
    const good = (stats || []).filter(stat => stat && !stat.error);
    if (!list.length) return { kind: "none", title: "", count: 0, hero: null, sections: [], permissions: permissionsInfo([], [], options) };
    const perms = permissionsInfo(list, good, options);

    if (list.length === 1) {
        const stat = good[0] || {};
        const folder = stat.kind === "dir";
        const identity = [
            row("Location", dirname(list[0]), "mono"),
            row("Type", stat.kind || "", "kind")
        ];
        if (options && options.originalPath)
            identity.push(row("Original location", options.originalPath, "mono"));
        // A link shows where it points without resolving the target's contents.
        if (stat.kind === "link")
            identity.push(row("Target", stat.target || "", "mono"));
        identity.push(row("Modified", stat.modified || 0, "date"));
        return {
            kind: folder ? "folder" : "item",
            title: basename(list[0]),
            count: 1,
            hero: { value: stat.size || 0, note: folder ? "recursive" : "on disk" },
            permissions: perms,
            sections: [
                section("Identity", "同", identity),
                section("Ownership", "権", [
                    row("Owner", stat.owner || ""),
                    row("Group", stat.group || ""),
                    row("Permissions", stat.permissions || "", "mono")
                ]),
                folder ? section("Contents", "内", [
                    row("Files inside (all levels)", stat.recursiveFiles || 0, "mono"),
                    row("Folders inside (all levels)", stat.recursiveFolders || 0, "mono")
                ]) : null
            ].filter(Boolean)
        };
    }

    const owners = unique(good.map(stat => stat.owner));
    const permissions = unique(good.map(stat => stat.permissions));
    const total = good.reduce((sum, stat) => sum + (stat.size || 0), 0);
    const folders = good.filter(stat => stat.kind === "dir");
    const insideFiles = folders.reduce((sum, stat) => sum + (stat.recursiveFiles || 0), 0);
    const insideFolders = folders.reduce((sum, stat) => sum + (stat.recursiveFolders || 0), 0);
    const sections = [
        section("Identity", "同", [
            row("Shared parent", sharedParent(list), "mono"),
            row("Type", "mixed", "kind")
        ]),
        section("Selection", "選", [
            row("Selected files", good.filter(stat => stat.kind !== "dir").length, "mono"),
            row("Selected folders", folders.length, "mono")
        ]),
        section("Ownership", "権", [
            row("Owner", owners.length === 1 ? owners[0] : "Mixed"),
            row("Group", unique(good.map(stat => stat.group)).length === 1
                ? good[0].group : "Mixed"),
            row("Permissions", permissions.length === 1 ? permissions[0] : "Mixed", "mono")
        ])
    ];
    if (folders.length)
        sections.push(section("Contents", "内", [
            row("Inside chosen folders", insideFiles + " · " + insideFolders, "mono")
        ]));

    return {
        kind: "group",
        title: "",
        count: list.length,
        hero: { value: total, note: "selected" },
        permissions: perms,
        sections: sections
    };
}

if (typeof module !== "undefined" && module.exports) {
    module.exports = {
        basename: basename, dirname: dirname, sharedParent: sharedParent,
        summarize: summarize, mergeSizes: mergeSizes,
        formatOctal: formatOctal, hasPermBit: hasPermBit, togglePermBit: togglePermBit,
        applyPermissionUpdate: applyPermissionUpdate
    };
}
