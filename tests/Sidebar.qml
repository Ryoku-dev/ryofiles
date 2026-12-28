// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Loaded only in the disposable checkout made by sidebar.sh.
import QtQuick
import QtTest
import Quickshell
import Ryoku.Ui.Singletons
import "Singletons"

ShellRoot {
    FloatingWindow {
        implicitWidth: 1280
        implicitHeight: 800
        MainWindow {
            id: main
            anchors.fill: parent
        }

        Case {
            when: main.usingBackend && main.devices.length > 0 && main.shownFiles.length > 0
            property var bar
            readonly property string home: Quickshell.env("HOME")

            function part(name) { return findChild(bar, name); }
            function row(name) { return findChild(bar, "place-" + name); }
            function there(item) { return item.mapToItem(bar, 0, 0); }
            // a drive's row is built anew when the words change, so it is looked up again
            function rowFor(dev) {
                let found = null;
                (function walk(item) {
                    if (found) return;
                    if (item.objectName === "deviceRow" && item.device && item.device.device === dev) found = item;
                    for (const child of item.children) walk(child);
                })(bar);
                return found;
            }
            function settled(open) { tryCompare(bar, "fold", open ? 1 : 0); wait(350); }

            function test_sidebar() {
                bar = findChild(main, "ryofilesSidebar");
                const phase = Quickshell.env("SIDEBAR_PHASE");
                if (phase !== "damaged" && phase !== "unknown") {
                    main.navigate(home + "/Documents");
                    tryCompare(main, "currentPath", home + "/Documents");
                }
                this["run_" + phase]();
                Config.settle();
                console.log("Sidebar " + phase + " passed");
                Qt.quit();
            }

            // the icons, as they always were
            function bare() {
                compare(bar.open, false);
                compare(bar.width, 38);
                compare(there(row("~")).y, 0);
                compare(there(row("~/Videos")).y, 220);
                compare(row("~").width, 38);
                compare(row("~").height, 38);
                verify(!part("group-places").visible);
                verify(!row("today").visible);
                verify(row("today").activeFocusOnTab === undefined || !row("today").enabled);
                compare(there(part("trashPlace")).y, bar.height - 38);
                compare(there(part("newTabButton")).y, bar.height - 82);
                compare(there(part("sideToggle")).y, bar.height - 126);
            }

            function run_first() {
                bare();
                // the button takes its word when Home gives way to the folder
                settled(false);
                const stage = findChild(main, "stage"), ask = findChild(main, "askButton");
                const before = { sheet: stage.place.x, width: stage.place.width, ask: ask.mapToItem(null, 0, 0).x };

                // the switch at the edge
                mouseClick(part("sideToggle"));
                settled(true);
                compare(bar.width, FrameMetrics.sideWidth);
                compare(Config.sideOpen, true);
                compare(stage.place.x, before.sheet + FrameMetrics.sideWidth - 38);
                compare(stage.place.x + stage.place.width, before.sheet + before.width, "the right edge stays");
                compare(ask.mapToItem(null, 0, 0).x, before.ask, "the Ask button stays");
                const order = ["group-places", "place-~", "place-~/Downloads", "place-~/Pictures", "place-~/Documents", "place-~/Videos",
                    "group-remote", "place-/mnt", "group-recent", "place-today", "place-", "group-devices", "deviceRow"].map(part);
                for (let i = 1; i < order.length; i++) verify(there(order[i]).y > there(order[i - 1]).y, order[i].objectName + " comes after " + order[i - 1].objectName);
                order.forEach(item => verify(item.visible && item.opacity === 1, item.objectName + " shows"));
                // no two rows share a line
                for (let i = 1; i < order.length; i++) verify(there(order[i]).y >= there(order[i - 1]).y + order[i - 1].height, order[i].objectName + " stands clear");

                // Tab and the arrows go by what the eye sees
                part("group-places").forceActiveFocus(Qt.TabFocusReason);
                for (let i = 1; i < order.length; i++) {
                    keyClick(i % 2 ? Qt.Key_Down : Qt.Key_Tab);
                    verify(order[i].activeFocus, order[i].objectName + " has the keys");
                }
                keyClick(Qt.Key_Backtab, Qt.ShiftModifier);
                verify(part("group-devices").activeFocus);

                // Left folds the group from any of its rows, Right unfolds it
                row("~/Pictures").forceActiveFocus(Qt.TabFocusReason);
                keyClick(Qt.Key_Left);
                verify(part("group-places").activeFocus);
                tryCompare(row("~/Pictures"), "visible", false);
                verify(row("~/Documents").visible, "the open folder keeps its row");
                keyClick(Qt.Key_Right);
                tryCompare(row("~/Pictures"), "opacity", 1);
                // the press that folds a group unfolds it again
                mouseClick(part("group-places"));
                tryCompare(row("~/Pictures"), "visible", false);
                mouseClick(part("group-places"));
                tryCompare(row("~/Pictures"), "opacity", 1);
                mouseClick(part("group-recent"));
                tryCompare(row("today"), "visible", false);
                compare(Config.sideShut.join(), "recent");

                // the key, also while a name is typed into the bar, which keeps it
                const field = findChild(main, "searchField");
                field.forceActiveFocus();
                keyClick(Qt.Key_F9);
                settled(false);
                verify(field.activeFocus && field.text === "");
                bare();
                compare(stage.place.x, before.sheet);
                keyClick(Qt.Key_F9);
                settled(true);
                // the menu says what it would do
                const menu = findChild(main, "viewMenuItems");
                compare(menu.items.find(item => item.menuAction === "toggleSide").label, "Close side bar");
                // it is stored as it is left: open, with Recent folded
            }

            // a new start
            function run_kept() {
                compare(bar.open, true);
                compare(bar.width, FrameMetrics.sideWidth, "it is there at once, with no move");
                compare(bar.width, 240);
                compare(Config.sideShut.join(), "recent");
                verify(!row("today").visible);
                verify(row("~").visible);

                // places
                mouseClick(row("~/Pictures"));
                tryCompare(main, "currentPath", home + "/Pictures");
                compare(bar.open, true);
                Config.setSideShut("places", true);
                bar.pin(home + "/A folder with a very long name that no side bar has room for");
                verify(!Config.sideShut.includes("places"), "a new pin opens its folded group");
                const pin = row(home + "/A folder with a very long name that no side bar has room for");
                verify(pin !== null);
                tryCompare(pin, "opacity", 1);
                verify(pin.shortened && there(pin).x + pin.width <= FrameMetrics.sideWidth);

                // today and this week are lit one at a time
                mouseClick(part("group-recent"));
                tryCompare(row("today"), "opacity", 1);
                for (const [date, lit, dark] of [["today", "today", ""], ["7d", "", "today"]]) {
                    mouseClick(row(lit));
                    tryCompare(main, "recentDate", date);
                    compare(row(lit).open, true, date + " is lit");
                    compare(row(dark).open, false, date + " is lit alone");
                }
                mouseClick(part("group-recent"));
                mouseClick(row("~/Pictures"));
                tryCompare(main, "currentPath", home + "/Pictures");
                tryCompare(main, "recentDate", "");

                // drives: a stick with its buttons, and one that goes
                const disk = main.devices.slice();
                const stick = { name: "SANDISK ULTRA", label: "SANDISK ULTRA", device: "/dev/sdz1", drive: "/dev/sdz", path: "/run/media/me/SANDISK", mounted: true, removable: true, unmountable: true, free: "12.4 GB", size: "31 GB", kind: "partition" };
                const spare = { name: "BACKUP", label: "BACKUP", device: "/dev/sdv1", drive: "/dev/sdv", path: "", mounted: false, removable: false, unmountable: false, free: "", size: "1.8 TB", kind: "partition" };
                const quiet = { name: "SILENT", label: "SILENT", device: "/dev/sdu1", drive: "/dev/sdu", path: "/run/media/me/SILENT", mounted: true, removable: false, unmountable: true, free: "", size: "", kind: "partition" };
                const same = row("~");
                main.devices = disk.concat(stick, spare, quiet);
                compare(row("~"), same, "a new drive builds no place anew");
                const all = [];
                (function walk(item) { if (item.objectName === "deviceRow") all.push(item); for (const child of item.children) walk(child); })(bar);
                compare(all.length, disk.length + 3);
                const last = all.find(item => item.device.device === "/dev/sdz1");
                tryCompare(last, "opacity", 1);
                let gone = "";
                bar.unmountRequested.connect(device => gone = device.device);
                main.devicesBusy = true; // so that the window itself does nothing
                mouseClick(findChild(last, "deviceUnmount"));
                compare(gone, "/dev/sdz1");
                compare(main.currentPath, home + "/Pictures", "the button is not the row");
                mouseClick(findChild(last, "deviceEject"));
                const eject = findChild(main, "ejectConfirm");
                tryVerify(() => eject.opened);
                keyClick(Qt.Key_Escape);
                // it gives the keys back only when it has faded out
                tryVerify(() => findChild(main, "fileListPane").activeFocus);
                main.devicesBusy = false;
                const shows = (item, words) => item.visible && item.text === words || Array.from(item.children).some(child => shows(child, words));
                verify(shows(last, "12.4 GB free"), "the free space is under the drive's name");
                // the name keeps the whole width up to the buttons, and is not cut
                compare(last.height, Tone.navRow + 8, "a drive's row stands higher");
                compare(row("~").height, Tone.navRow, "a place keeps its height");
                compare(last.shortened, false, "the whole name has room");
                const named = findChild(last, "rowName"), under = findChild(last, "rowNote");
                compare(named.text, "SANDISK ULTRA");
                compare(under.text, "12.4 GB free");
                verify(!shows(named, "12.4 GB free"), "it stands on its own line");
                const deep = last.mapToItem(bar, 0, 0), atName = named.mapToItem(bar, 0, 0), atUnder = under.mapToItem(bar, 0, 0);
                verify(atUnder.y >= atName.y + named.height - 1, "the free space lies under the name");
                compare(atUnder.x, atName.x, "it starts under the name");
                verify(atUnder.y + under.height <= deep.y + last.height + 0.5, "the second line stays inside the row");
                for (const tool of ["deviceUnmount", "deviceEject"]) {
                    const b = findChild(last, tool), at = b.mapToItem(bar, 0, 0);
                    verify(at.x >= atName.x + named.width - 0.5, tool + " comes after the words");
                    verify(at.x + b.width <= deep.x + last.width + 0.5, tool + " stays inside the row");
                    verify(Math.abs(at.y + b.height / 2 - (deep.y + last.height / 2)) <= 2, tool + " stands in the middle of the row");
                }
                // an unmounted drive says its size and that nothing is mounted there
                const spareRow = all.find(item => item.device.device === "/dev/sdv1");
                compare(findChild(spareRow, "rowNote").text, "1.8 TB  ·  not mounted");
                // one with no size and no free space keeps a single line, centred, as high
                const quietRow = all.find(item => item.device.device === "/dev/sdu1");
                const quietName = findChild(quietRow, "rowName");
                verify(!findChild(quietRow, "rowNote").visible, "nothing stands under its name");
                compare(quietRow.height, Tone.navRow + 8);
                const atQuiet = quietName.mapToItem(bar, 0, 0), quietRow0 = quietRow.mapToItem(bar, 0, 0);
                verify(Math.abs(atQuiet.y + quietName.height / 2 - (quietRow0.y + quietRow.height / 2)) <= 2, "its name stands in the middle");
                // and no two rows share a line
                const driven = all.filter(item => item.listed).sort((a, b) => a.y - b.y);
                for (let i = 1; i < driven.length; i++) verify(driven[i].y >= driven[i - 1].y + driven[i - 1].height - 0.5, "drive rows stand clear");

                // The line under a drive's name. A removable drive that is not mounted
                // has two buttons, so it has 136 px of room; with the size in front, German
                // needs 151 and Russian 146, so there the size steps out and the words
                // stand whole.
                main.devicesBusy = true;
                const promo = { name: "PROMO", label: "PROMO", device: "/dev/sdw1", drive: "/dev/sdw", path: "", mounted: false, removable: true, unmountable: false, free: "", size: "931.5G", kind: "partition" };
                // one on a real folder that no place names, to be the open place of its own
                const deepFolder = home + "/Attic";
                const kept = { name: "RYOKU", label: "RYOKU", device: "/dev/sdy1", drive: "/dev/sdy", path: deepFolder, mounted: true, removable: false, unmountable: true, free: "400 GB", size: "1 TB", kind: "partition" };
                main.devices = disk.concat(stick, spare, quiet, promo, kept);
                const words = () => { const r = rowFor("/dev/sdw1"), n = r && findChild(r, "rowNote"); return n ? n.text : ""; };
                compare(words(), "931.5G  ·  not mounted", "english has room for size and words");
                for (const [code, alone] of [["de", "nicht eingehängt"], ["ru", "не подключено"]]) {
                    I18n.configLang = code;
                    tryVerify(() => I18n.lang === code && words() === alone);
                    const said = rowFor("/dev/sdw1"), line = findChild(said, "rowNote");
                    verify(!line.truncated, alone + ": the line is not cut at all");
                    verify(!line.text.includes("931.5G"), alone + ": the size stepped out of it");
                    verify(said.Accessible.name.includes("931.5G"), alone + ": the spoken name keeps the size");
                    verify(said.whole === "931.5G  ·  " + alone, alone + ": the hover keeps the size");
                }
                I18n.configLang = "en";
                tryVerify(() => I18n.lang === "en" && words() === "931.5G  ·  not mounted");
                // the spoken name of a drive holds its free space
                compare(rowFor("/dev/sdz1").Accessible.name, "SANDISK ULTRA, 12.4 GB free");
                // the coloured plate takes the height of the row it stands under. The
                // places are opened by asking, not by clicking: in the other designs
                // this row sits under the edge of the list.
                main.navigate(deepFolder);
                tryCompare(main, "currentPath", deepFolder);
                tryCompare(part("sideWash"), "deep", 8, 5000, "a drive that is open gives its plate the extra height");
                compare(part("sideWash").height, Tone.navRow + 8);
                main.navigate(home);
                tryCompare(main, "currentPath", home);
                tryCompare(part("sideWash"), "deep", 0, 5000, "another place keeps the common height");
                compare(part("sideWash").height, Tone.navRow);
                main.navigate(home + "/Pictures");
                tryCompare(main, "currentPath", home + "/Pictures");

                // past the edge of its room, the list says so with the bar the
                // other lists have, in the margin outside the buttons. The poll
                // is held off so that these drives stay the drives it sees.
                main.devicesBusy = true;
                const far = [];
                for (let i = 0; i < 8; i++) far.push({ name: "DISK " + i, label: "DISK " + i, device: "/dev/sd" + i + "1", drive: "/dev/sd" + i, path: "/run/media/me/DISK" + i, mounted: true, removable: i === 7, unmountable: true, free: "4 GB", size: "8 GB", kind: "partition" });
                main.devices = disk.concat(stick, spare, quiet, far);
                const rail = part("sideRail"), sideBar = part("sideBar");
                verify(rail !== null && sideBar !== null, "the long list grows a bar of its own");
                const barList = sideBar.view, atRail = there(rail);
                verify(barList.contentHeight > barList.height, "the rows run past the edge");
                verify(rail.visible, "the bar shows that there is more below");
                compare(atRail.x + rail.width, FrameMetrics.sideWidth, "it stands in the margin of the rows");
                const grip = sideBar.contentItem.children[0];
                verify(grip.height > 0 && grip.height + 1 < rail.height, "the handle is shorter than its track");
                // it lies on nothing that can be pressed, and moves no row
                const shown = [];
                (function walk(item) { if (item.objectName === "deviceRow") shown.push(item); for (const child of item.children) walk(child); })(bar);
                compare(shown.length, disk.length + 11, "no drive loses its row to the bar");
                compare(row("~").width, FrameMetrics.sideWidth, "the bar takes no room from a row");
                const stickRow = shown.find(item => item.device.device === "/dev/sdz1");
                for (const tool of ["deviceUnmount", "deviceEject"]) {
                    const b = findChild(stickRow, tool);
                    verify(there(b).x + b.width <= atRail.x + 0.5, tool + " stays clear of the bar");
                }
                const fold = part("group-devices").contentItem.children.find(item => item.name === "expand_more");
                verify(there(fold).x + fold.width <= atRail.x + 0.5, "the arrow stays clear of the bar");
                verify(there(part("sideWash")).x + part("sideWash").width <= atRail.x + 0.5, "the plate stops before the bar");
                // the grey plate of a row and of a head stops at the same edge, and
                // a row that stands under the list keeps its plate whole. The rows of
                // a drive are built anew when the drives change, so both are looked up again.
                const greyPlates = () => {
                    const rows = [];
                    (function walk(item) { if (item.objectName === "deviceRow") rows.push(item); for (const child of item.children) walk(child); })(bar);
                    return [findChild(rows.find(item => item.device.device === "/dev/sdz1"), "rowPlate"),
                        findChild(part("group-devices"), "headPlate")];
                };
                const washEdge = () => there(part("sideWash")).x + part("sideWash").width;
                for (const plate of greyPlates()) {
                    verify(plate !== null, "the grey plate can be measured");
                    compare(there(plate).x + plate.width, washEdge(), "the grey plate ends where the coloured one does");
                }
                const lowPlate = findChild(part("trashPlace"), "rowPlate");
                compare(lowPlate.width, FrameMetrics.sideWidth, "the row under the list keeps its full plate");
                compare(there(lowPlate).x, 0, "and it starts at the edge");
                // the bar stands where the buttons end, so its click is the row's
                mouseClick(findChild(stickRow, "deviceEject"));
                const ask = findChild(main, "ejectConfirm");
                tryVerify(() => ask.opened);
                keyClick(Qt.Key_Escape);
                tryVerify(() => findChild(main, "fileListPane").activeFocus);
                // the narrow rail has no margin beside its icons: there the
                // bar is left out even when the icons run past the edge
                const crowd = far.slice();
                for (let i = 8; i < 40; i++) crowd.push({ name: "DISK " + i, label: "DISK " + i, device: "/dev/sd" + i + "1", drive: "/dev/sd" + i, path: "/run/media/me/DISK" + i, mounted: true, removable: false, unmountable: true, free: "4 GB", size: "8 GB", kind: "partition" });
                main.devices = disk.concat(stick, spare, quiet, crowd);
                mouseClick(part("sideToggle"));
                settled(false);
                verify(barList.contentHeight > barList.height, "the bare icons run past the edge too");
                verify(!rail.visible, "no bar lies over the bare icons");
                mouseClick(part("sideToggle"));
                settled(true);
                verify(rail.visible, "open again it says it scrolls");
                // right to left it stands on the other side
                I18n.configLang = "ar";
                tryVerify(() => I18n.rtl);
                verify(barList.contentHeight > barList.height, "right to left the rows run past too");
                verify(rail.visible, "right to left it still says so");
                compare(there(rail).x, 0, "the bar stands on the other side");
                const atPlate = there(part("sideWash"));
                verify(atPlate.x >= rail.width - 0.5 && atPlate.x + part("sideWash").width <= FrameMetrics.sideWidth + 0.5, "the plate makes room for it there");
                for (const plate of greyPlates()) {
                    verify(plate !== null, "the grey plate can be measured there");
                    compare(there(plate).x, rail.width, "right to left a grey plate starts after the bar");
                    compare(there(plate).x + plate.width, washEdge(), "and ends where the coloured one does");
                }
                compare(there(lowPlate).x, there(part("trashPlace")).x, "right to left the row under the list is not moved");
                compare(lowPlate.width, FrameMetrics.sideWidth, "and keeps its full plate");
                I18n.configLang = "en";
                tryVerify(() => !I18n.rtl);
                main.devices = disk;
                main.devicesBusy = false;
                verify(barList.contentHeight <= barList.height, "what is left has room");
                verify(!rail.visible, "with room to spare there is no bar");

                // right to left, the arrows that fold and unfold change places
                I18n.configLang = "ar";
                tryVerify(() => I18n.rtl);
                row("~/Documents").forceActiveFocus(Qt.TabFocusReason);
                keyClick(Qt.Key_Right);
                verify(Config.sideShut.includes("places"), "right folds, right to left");
                verify(part("group-places").activeFocus);
                keyClick(Qt.Key_Left);
                verify(!Config.sideShut.includes("places"), "left unfolds, right to left");
                I18n.configLang = "en";
                tryVerify(() => !I18n.rtl);

                // F9 waits while a dialog or the quick look is open
                const create = findChild(main, "createDialog");
                create.openFor(home + "/Pictures", true);
                tryCompare(create, "opened", true);
                keyClick(Qt.Key_F9);
                compare(Config.sideOpen, true, "F9 behind a dialog");
                keyClick(Qt.Key_Escape);
                tryCompare(create, "visible", false);
                const look = findChild(main, "look");
                look.show(main.shownFiles[0], null);
                tryCompare(look, "open", true);
                keyClick(Qt.Key_F9);
                compare(Config.sideOpen, true, "F9 behind the quick look");
                keyClick(Qt.Key_Escape);
                tryCompare(look, "open", false);

                // a narrow window: icons, and the side bar over the files for one pick
                const stage = findChild(main, "stage");
                main.Window.window.width = 900;
                tryVerify(() => main.width === 900);
                tryCompare(bar, "open", false);
                tryCompare(bar, "width", 38);
                const sheet = stage.place.x;
                wait(200); // a key in the frame that changes the window's size is lost
                keyClick(Qt.Key_F9);
                settled(true);
                compare(bar.width, FrameMetrics.sideWidth);
                compare(stage.place.x, sheet, "nothing moves under it");
                compare(Config.sideOpen, true, "opening it here is not the choice");
                // no press on it reaches what lies below, also between its parts
                const gap = there(part("sideToggle")).y - 4;
                for (const button of [Qt.LeftButton, Qt.RightButton, Qt.MiddleButton]) {
                    mouseClick(bar, 120, gap, button);
                    compare(bar.open, true, "a press on the bar stays on it");
                }
                keyClick(Qt.Key_F9);
                settled(false);
                compare(Config.sideOpen, true, "closing it here is not the choice");
                keyClick(Qt.Key_F9);
                settled(true);
                keyClick(Qt.Key_Escape);
                settled(false);
                compare(main.currentPath, home + "/Pictures", "Escape only put it away");
                mouseClick(part("sideToggle"));
                settled(true);
                mouseClick(main, 700, 400);
                settled(false);
                mouseClick(part("sideToggle"));
                settled(true);
                mouseClick(row("~/Documents"));
                tryCompare(main, "currentPath", home + "/Documents");
                settled(false);
                compare(Config.sideOpen, true, "none of that is the reader's choice");
                main.Window.window.width = 1280;
                tryVerify(() => main.width === 1280);
                compare(bar.open, true);
                Config.unpinPlace(home + "/A folder with a very long name that no side bar has room for");
                mouseClick(part("sideToggle"));
                settled(false);

                // closed by choice: over the files it opens all the same, and it
                // is not there any more after the window grew and shrank again
                main.Window.window.width = 900;
                tryVerify(() => main.width === 900);
                wait(200);
                keyClick(Qt.Key_F9);
                settled(true);
                compare(Config.sideOpen, false, "opening it here is not the choice");
                main.Window.window.width = 1280;
                tryVerify(() => main.width === 1280);
                settled(false);
                main.Window.window.width = 900;
                tryVerify(() => main.width === 900);
                compare(bar.open, false, "it does not stay over the files");
                main.Window.window.width = 1280;
                tryVerify(() => main.width === 1280);
            }

            // a drive row stays whole, and keeps the keys, when only its numbers move
            function run_stay() {
                main.Window.window.width = 1280;
                tryVerify(() => main.width === 1280);
                if (!bar.open) { mouseClick(part("sideToggle")); settled(true); }
                if (Config.sideShut.includes("devices")) Config.setSideShut("devices", false);
                const mk = (n, free, mounted) => ({ name: "MIKA " + n, label: "MIKA " + n, device: "/dev/mk" + n,
                    drive: "/dev/mk" + n, path: "/run/media/mika/" + n, mounted: mounted, removable: false,
                    unmountable: true, free: free, size: "8 GB", kind: "partition" });
                const rowFor = dev => {
                    let hit = null;
                    (function walk(item) {
                        if (item.objectName === "deviceRow" && item.device && item.device.device === dev) hit = item;
                        for (const child of item.children) walk(child);
                    })(bar);
                    return hit;
                };
                main.devicesBusy = true; // the window leaves these made-up drives alone
                main.devices = [mk(1, "1 GB", true), mk(2, "2 GB", true), mk(3, "3 GB", true)];
                wait(150);
                const r2 = rowFor("/dev/mk2");
                verify(r2 !== null, "the second drive has a row");
                r2.forceActiveFocus(Qt.TabFocusReason);
                verify(r2.activeFocus, "the second row holds the keys");

                // 1: only the second drive's free space moves
                main.devices = [mk(1, "1 GB", true), mk(2, "7 GB", true), mk(3, "3 GB", true)];
                wait(150);
                const s1 = rowFor("/dev/mk2");
                verify(s1 === r2, "new numbers build no row anew");
                verify(s1.activeFocus, "it still holds the keys");
                compare(findChild(s1, "rowNote").text, "7 GB free", "its second line shows the new number");

                // 2: a row is never lent to another drive: one that comes or goes makes the
                // rows anew, and each stands at once where a press will find it
                main.devices = [mk(1, "1 GB", true), mk(4, "4 GB", true), mk(2, "7 GB", true), mk(3, "3 GB", true)];
                compare(there(rowFor("/dev/mk4")).y - there(rowFor("/dev/mk1")).y, there(rowFor("/dev/mk2")).y - there(rowFor("/dev/mk4")).y);
                for (const n of [4, 2]) tryCompare(rowFor("/dev/mk" + n), "opacity", 1); // it fades in
                const told = [];
                bar.unmountRequested.connect(device => told.push(device.device));
                for (const n of [4, 2]) mouseClick(findChild(rowFor("/dev/mk" + n), "deviceUnmount"));
                compare(told.join(), "/dev/mk4,/dev/mk2", "a press meets the drive it is on");
                const kept = rowFor("/dev/mk2");
                kept.forceActiveFocus(Qt.TabFocusReason);
                verify(kept.activeFocus);

                // 3: the second drive comes unmounted: its row says so and offers Mount
                main.devices = [mk(1, "1 GB", true), mk(4, "4 GB", true), mk(2, "7 GB", false), mk(3, "3 GB", true)];
                wait(150);
                const s3 = rowFor("/dev/mk2");
                verify(findChild(s3, "rowNote").text.indexOf("not mounted") >= 0, "its note says it is not mounted");
                verify(findChild(s3, "deviceMount") !== null, "its button is Mount");
                verify(findChild(s3, "deviceUnmount") === null, "and no longer Unmount");

                // 4: a press meets the drive it went down on, or nothing
                told.length = 0;
                bar.mountRequested.connect(device => told.push("mount " + device.device));
                bar.mountPromptRequested.connect(device => told.push("ask " + device.device));
                bar.ejectRequested.connect(device => told.push("eject " + device.device));
                bar.navigate.connect(path => told.push("open " + path));
                const stick = more => Object.assign(mk(5, "1 GB", true), { removable: true }, more);
                const held = (before, name, after) => {
                    main.devices = [mk(1, "1 GB", true), before];
                    tryCompare(rowFor("/dev/mk5"), "opacity", 1);
                    const row = rowFor("/dev/mk5"), hit = name ? findChild(row, name) : row;
                    const at = hit.mapToItem(main, name ? hit.width / 2 : 30, hit.height / 2);
                    told.length = 0;
                    mousePress(main, at.x, at.y);
                    verify(hit.pressed, "the press is on " + (name || "the row"));
                    main.devices = [mk(1, "1 GB", true), after];
                    wait(60);
                    mouseRelease(main, at.x, at.y);
                    wait(60);
                    return told.join();
                };
                compare(held(stick(), "deviceUnmount", stick({ free: "6 GB" })), "/dev/mk5", "a number changes nothing");
                const others = [{ id: "B" }, { name: "OTHER", label: "OTHER" }, { size: "16 GB" }, { path: "/run/media/mika/other" }, { mounted: false, path: "" }];
                for (const name of ["deviceUnmount", "deviceEject", ""])
                    for (const other of others) compare(held(stick(), name, stick(other)), "", (name || "row") + " held while it became " + JSON.stringify(other));
                const out = { mounted: false, path: "" };
                for (const name of ["deviceMount", ""]) compare(held(stick(out), name, stick()), "", (name || "row") + " held while it was mounted");
                // Return goes by the same rule: the keys do not pass to the other stick
                main.devices = [stick()];
                rowFor("/dev/mk5").forceActiveFocus(Qt.TabFocusReason);
                main.devices = [stick({ id: "B" })];
                told.length = 0;
                keyClick(Qt.Key_Space);
                compare(told.join(), "");

                // 5: the keys stay on a drive while others come and go, and while it is mounted
                const at = () => { const item = main.Window.window.activeFocusItem; return item && item.railButton ? item.device ? item.device.device + " " + item.device.id : item.key : "nowhere"; };
                const lists = [["another one comes", [mk(1, "1 GB", true), stick({ id: "A" })], "/dev/mk5 A"], ["it goes again", [stick({ id: "A" })], "/dev/mk5 A"],
                    ["it is let go", [stick(Object.assign({ id: "A" }, out))], "/dev/mk5 A"], ["it is mounted", [stick({ id: "A" })], "/dev/mk5 A"],
                    ["another stick has its name", [stick({ id: "B" })], "nowhere"]];
                main.devices = [stick({ id: "A" })];
                wait(50);
                rowFor("/dev/mk5").forceActiveFocus(Qt.TabFocusReason);
                for (const [what, list, where] of lists) {
                    main.devices = list;
                    wait(50);
                    compare(at(), where, what);
                }
                rowFor("/dev/mk5").forceActiveFocus(Qt.TabFocusReason);
                main.devices = [];
                wait(50);
                compare(at(), "nowhere", "it is pulled out");
                // the files take no key either, though one of them is chosen
                const folder = main.currentPath, file = main.shownFiles[0].path;
                main.selectedPaths = [file];
                compare(main.selectedPath, file);
                told.length = 0;
                for (const key of [Qt.Key_Return, Qt.Key_Enter, Qt.Key_Space, Qt.Key_Backspace, Qt.Key_X, Qt.Key_Menu]) {
                    keyClick(key);
                    wait(100);
                    compare([told.join(), main.currentPath, main.selectedPath, main.drawer, at()].join(" | "), ["", folder, file, "", "nowhere"].join(" | "), "key " + key);
                }
                keyClick(Qt.Key_Down);
                verify(at() !== "nowhere", "the keys go on from there");
                // keys that are elsewhere stay there
                row("~").forceActiveFocus(Qt.TabFocusReason);
                main.devices = [stick()];
                wait(50);
                verify(row("~").activeFocus);
                main.devicesBusy = false;
            }

            // closed is remembered as well; files from before, damaged ones and
            // ones with words nobody knows open closed
            function run_closed() { bare(); }
            function run_before() { bare(); compare(Config.showHidden, true, "the rest of the file is read"); }
            function run_damaged() { bare(); wait(700); }
            function run_unknown() { bare(); compare(Config.sideShut.length, 0); wait(700); }
        }
    }
}
