// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Whether the desktop puts an X on the window by itself. desktop is what
// ~/.config/ryoku/desktop.json holds, session names the desktop that runs.
function hasBar(session, desktop) {
    if (session === "umbriel") return desktop?.desktop?.appearance?.titleBars === true;
    if (session === "hyprland") {
        const bars = desktop?.wm?.hyprland?.plugins?.hyprbars;
        // its buttons can be off, and they are on when nobody said
        return bars?.enabled === true && bars.buttons !== false;
    }
    return false;
}

if (typeof module !== "undefined" && module.exports) {
    module.exports = { hasBar: hasBar };
}
