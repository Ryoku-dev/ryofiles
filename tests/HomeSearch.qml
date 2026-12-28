// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Loaded only in the disposable checkout made by home-search.sh.
import QtQuick
import QtTest
import Quickshell
import "Singletons"

ShellRoot {
    FloatingWindow {
        implicitWidth: 1000
        implicitHeight: 660
        MainWindow {
            id: main
            anchors.fill: parent
        }

        TestCase {
            when: main.usingBackend && main.files.length > 0

            function searches() { return Object.keys(Backend._pending).filter(id => Backend._pending[id].kind === "search"); }
            // the one search that waits for its end
            function held() {
                tryVerify(() => searches().length === 1, 3000, "no search is under way");
                return searches()[0];
            }
            function end(id, how) {
                Quickshell.execDetached(["sh", "-c", 'printf %s "$1" > "$2.tmp" && mv "$2.tmp" "$2"', "sh", how, Quickshell.shellDir + "/../backend/go-" + id]);
                tryVerify(() => Backend._pending[id] === undefined);
            }

            function test_search() {
                const home = findChild(main, "home");

                // Home anew, so that no refresh of the startup is still to come.
                held();
                Config.setHomeOverview(false);
                Config.setHomeOverview(true);

                // 1. One that answered, or failed, is over: the next refresh searches.
                const first = held();
                end(first, "ok");
                tryVerify(() => home.lately.length > 0);
                compare(searches(), []);
                home.refresh();
                const second = held();
                end(second, "fail");
                compare(searches(), []);
                home.refresh();
                const third = held();

                // 2. Refreshes that come together share it, and nothing follows.
                home.refresh();
                home.refresh();
                compare(searches(), [third]);
                end(third, "ok");
                compare(searches(), []);

                // 3. Refreshes that come later are answered by exactly one more search.
                for (const how of ["ok", "fail"]) {
                    home.refresh();
                    const running = held();
                    wait(1100);
                    home.refresh();
                    home.refresh();
                    compare(searches(), [running]);
                    end(running, how);
                    const more = held();
                    end(more, "ok");
                    compare(searches(), [], "one more after " + how);
                }

                // 4. Leaving Home also forgets the search that was to follow.
                home.refresh();
                held();
                wait(1100);
                home.refresh();
                Config.setHomeOverview(false);
                compare(searches(), []);
                compare(home._again, false);
                Config.setHomeOverview(true);
                end(held(), "ok");
                compare(searches(), []);

                // 5. A Home that goes away takes its search with it.
                const other = Qt.createComponent("Home.qml").createObject(main, { transfer: home.transfer, root: home.root, live: true, visible: false });
                verify(other);
                other.refresh();
                const last = held();
                other.destroy();
                tryVerify(() => Backend._pending[last] === undefined, 3000, "its search goes on");
                console.log("HomeSearch passed");
                Qt.quit();
            }
        }
    }
}
