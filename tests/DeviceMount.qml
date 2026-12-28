// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

// Loaded only in the disposable checkout made by device-mount.sh.
import QtQuick
import QtTest
import Quickshell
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
            when: main.usingBackend && main.devices.length > 0

            function usbRow() {
                const all = [];
                (function walk(item) {
                    if (item.objectName === "deviceRow" && item.device && item.device.device === "/dev/sdb1") all.push(item);
                    for (const child of item.children) walk(child);
                })(main);
                compare(all.length, 1);
                return all[0];
            }
            function choose(action) {
                const menu = findChild(main, "deviceMenu");
                const items = findChild(main, "deviceMenuItems");
                const row = usbRow();
                mouseClick(row, row.width / 2, row.height / 2, Qt.RightButton);
                tryCompare(menu, "visible", true);
                items.triggered(items.items.findIndex(entry => entry.action === action));
                tryCompare(menu, "visible", false);
            }

            function test_device_mount_and_eject() {
                const mountPath = Quickshell.env("DEVICE_MOUNT_PATH");
                const sidebar = findChild(main, "ryofilesSidebar");
                tryVerify(() => sidebar && main.devices.length > 0);
                const usb = main.devices.find(device => device.device === "/dev/sdb1");
                verify(usb, "USB device missing from sidebar");
                compare(usb.mounted, false);
                compare(usb.removable, true);
                compare(usb.path, "");
                compare(sidebar.deviceMenuItems(usb).map(entry => entry.action).join(","), "mount,eject");
                const confirm = findChild(main, "ejectConfirm");
                verify(confirm, "eject confirmation missing");

                const mountConfirm = findChild(main, "mountConfirm");
                verify(mountConfirm, "mount confirmation missing");
                const deviceRow = usbRow();
                compare(deviceRow.note, "not mounted");
                verify(deviceRow, "device row missing");
                // for one frame a new row lies on the first of its group, which then takes the press
                tryVerify(() => deviceRow.y > 0);
                mouseClick(deviceRow);
                tryVerify(() => mountConfirm.opened);
                compare(main.devices.find(device => device.device === "/dev/sdb1").mounted, false);
                mountConfirm.close();
                tryVerify(() => !mountConfirm.opened);
                wait(300);

                choose("mount");
                tryCompare(main, "currentPath", mountPath);
                tryVerify(() => {
                    const mounted = main.devices.find(device => device.device === "/dev/sdb1");
                    return mounted && mounted.mounted && mounted.path === mountPath;
                });

                const mounted = main.devices.find(device => device.device === "/dev/sdb1");
                compare(sidebar.deviceMenuItems(mounted).map(entry => entry.action).join(","), "openInNewTab,unmount,eject");
                const deviceMenu = findChild(sidebar, "deviceMenu");
                const deviceMenuItems = findChild(sidebar, "deviceMenuItems");
                const mountedRow = usbRow();
                verify(deviceMenu !== null && deviceMenuItems !== null && mountedRow !== null);
                mouseClick(mountedRow, mountedRow.width / 2, mountedRow.height / 2, Qt.RightButton);
                tryCompare(deviceMenu, "visible", true);
                compare(deviceMenuItems.items.map(entry => entry.action).join(","), "openInNewTab,unmount,eject");
                deviceMenuItems.triggered(deviceMenuItems.items.findIndex(entry => entry.action === "openInNewTab"));
                tryCompare(deviceMenu, "visible", false);
                tryVerify(() => main.tabs.length === 2);
                compare(main.currentPath, mountPath);
                // the open disk can be let go from its own sheet
                const letGo = findChild(main, "letGoDisk");
                tryVerify(() => letGo.visible);
                choose("unmount");
                tryVerify(() => {
                    const unmounted = main.devices.find(device => device.device === "/dev/sdb1");
                    return unmounted && !unmounted.mounted && unmounted.path === "";
                });
                tryVerify(() => main.currentPath !== mountPath);
                choose("eject");
                tryVerify(() => confirm.opened);
                confirm.close();
                compare(main.currentPath !== mountPath, true);
                const unmounted = main.devices.find(device => device.device === "/dev/sdb1");
                main.requestEjectDevice(unmounted);
                tryVerify(() => confirm.opened);
                confirm.close();
                // one shown before it was known: another one that looks different is refused
                const become = (serial, size) => {
                    Quickshell.execDetached(["sh", "-c", "echo $2 > \"$1\"; echo $3 > \"${1%serial}size\"", "sh", Quickshell.env("DEVICE_SERIAL"), serial, size]);
                    tryVerify(() => { main.refreshDevices(); return main.devices.some(device => device.size === size && device.id === (serial ? "/" + serial : "")); });
                    tryVerify(() => !main.devicesBusy);
                };
                become("", "8G");
                main.requestEjectDevice(main.devices.find(device => device.device === "/dev/sdb1"));
                become("three", "16G");
                confirm.confirmed();
                confirm.close();
                tryVerify(() => main.noticeIsError, 5000, "a stick that looks different is not the one asked about");
                compare(main.devices.length, 1);
                main.setNotice("", false);
                become("one", "8G");
                main.requestEjectDevice(main.devices.find(device => device.id === "/one"));
                tryVerify(() => confirm.opened);
                // another stick comes under the same name while the question is open
                Quickshell.execDetached(["sh", "-c", "echo two > \"$1\"", "sh", Quickshell.env("DEVICE_SERIAL")]);
                tryVerify(() => { main.refreshDevices(); return main.devices.some(device => device.id === "/two"); });
                tryVerify(() => !main.devicesBusy);
                confirm.confirmed();
                confirm.close();
                tryVerify(() => main.noticeIsError, 5000, "the stick that was asked about is gone");
                verify(main.devices.some(device => device.id === "/two"));
                tryVerify(() => !main.devicesBusy);
                // shown before it was known, and the same one: it is looked up and switched off
                become("", "8G");
                main.requestEjectDevice(main.devices.find(device => device.device === "/dev/sdb1"));
                become("two", "8G");
                confirm.confirmed();
                confirm.close();
                tryVerify(() => !main.devices.some(device => device.device === "/dev/sdb1"));
                tryVerify(() => main.currentPath !== mountPath);
                console.log("DeviceMount passed");
                Qt.quit();
            }
        }
    }
}
