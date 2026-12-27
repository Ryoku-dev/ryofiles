// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Loaded only in the disposable checkout made by clock.sh.
import QtQuick
import QtTest
import Quickshell
import Quickshell.Io
import Ryoku.Ui.Singletons
import "Singletons"

ShellRoot {
    FloatingWindow {
        implicitWidth: 980
        implicitHeight: 700
        MainWindow {
            id: main
            anchors.fill: parent
        }
        FileView { id: desktop; path: Quickshell.env("XDG_CONFIG_HOME") + "/ryoku/shell.json" }

        TestCase {
            when: main.usingBackend && main.files.length === 6

            function at(hour, minute, days) {
                const date = new Date();
                date.setDate(date.getDate() - (days || 0));
                date.setHours(hour, minute, 0, 0);
                return date;
            }
            function set(whole, lang) {
                desktop.setText(JSON.stringify({ language: lang ? lang.code : "en", formatLocale: lang ? lang.locale : "en_US", general: { clock_format_24_h: whole } }));
                tryVerify(() => TimeFormat.is24h === whole && I18n.lang === (lang ? lang.code : "en"));
            }
            function labels(item) {
                if (!item || !item.visible) return [];
                return (typeof item.text === "string" && item.text ? [item] : []).concat(...Array.from(item.children || []).map(labels));
            }
            // is this time to be read in there, whole?
            function told(item, date) {
                const time = TimeFormat.format(date);
                const found = labels(item).filter(label => label.text.includes(time));
                return found.length > 0 && found.every(label => !label.truncated && label.contentWidth <= label.width + 1);
            }
            function missing(item, dates) { return dates.filter(date => !told(item, date)).map(date => TimeFormat.format(date)).join(", "); }

            function test_clock() {
                verify(I18n.langs.length >= 30, "the languages of Ryoku are there");
                const here = main.currentPath;
                const days = [at(0, 5), at(12, 5), at(17, 14), at(23, 58, 1)];

                // 1. Every language, in a usual and in a small window: no time is
                // without its half of the day, also in the rows that were there before.
                const bad = [], alone = [];
                const day = /^\d{4}-\d\d-\d\d$/;
                for (const width of [980, 640]) {
                    main.Window.window.width = width;
                    tryCompare(main, "width", width);
                    for (const layout of [Config.listLayout, Config.detailsLayout]) {
                        main.chooseLayout(layout);
                        const dates = layout === Config.listLayout ? days : days.concat(new Date(2025, 11, 31, 22, 48));
                        for (const lang of I18n.langs) {
                            set(false, lang);
                            for (let i = 0; i < 20 && missing(main.activeListing, dates); ++i) wait(25);
                            const lost = missing(main.activeListing, dates);
                            if (lost && labels(main.activeListing).filter(label => day.test(label.text) && !label.truncated).length >= dates.length) alone.push(lang.code + " " + width);
                            else if (lost) bad.push(lang.code + " " + width + (layout === Config.listLayout ? " list: " : " table: ") + lost);
                        }
                    }
                }
                compare(bad.join("; "), "");
                // "12:05 da manhã" asks for more than all columns can give there
                compare(alone.join("; "), "pt 640");
                main.Window.window.width = 980;
                tryCompare(main, "width", 980);

                // 2. A column drawn too narrow for the time says the day alone.
                set(false);
                Config.layout.detailWidths = JSON.stringify({ name: 500, type: 100, size: 100, modified: 90 });
                tryVerify(() => labels(main.activeListing).some(label => label.text === "2025-12-31"), 5000, "the day alone");
                verify(!labels(main.activeListing).some(label => label.text.includes("10:48")));
                Config.layout.detailWidths = "{}";

                // 3. What changed last, Home and the question about a file that is there twice.
                main.clearSelection();
                const latest = () => findChild(main, "paneLatest");
                for (const whole of [false, true, false]) {
                    set(whole);
                    tryVerify(() => latest() && latest().visible && !missing(latest(), [days[2], days[1]]), 5000, "changed last: " + TimeFormat.format(days[2]));
                }
                main.transferFiles("copy", [here + "/note.txt"], here + "/target");
                const conflict = findChild(main, "conflictDialog");
                tryVerify(() => conflict.visible && conflict.sides[1]);
                for (const whole of [true, false]) {
                    set(whole);
                    tryVerify(() => !missing(conflict.contentItem, [days[2], at(16, 44)]), 5000, "the question: " + TimeFormat.format(days[2]));
                }
                conflict.choose("skip");
                tryVerify(() => !conflict.visible);
                main.navigate(main.homePath);
                const home = findChild(main, "home");
                for (const whole of [false, true, false]) {
                    set(whole);
                    tryVerify(() => main.overview && !missing(home, [days[2]]), 5000, "Home: " + TimeFormat.format(days[2]));
                }
                console.log("Clock passed");
                Qt.quit();
            }
        }
    }
}
