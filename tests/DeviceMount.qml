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

        TestCase {
            when: main.usingBackend && main.devices.length > 0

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

                const trailing = findChild(main, "deviceTrailing");
                verify(trailing, "device size missing from removable device row");
                compare(trailing.text, "8G");

                const mountConfirm = findChild(main, "mountConfirm");
                verify(mountConfirm, "mount confirmation missing");
                const deviceRow = findChild(main, "deviceRow");
                verify(deviceRow, "device row missing");
                mouseClick(deviceRow);
                tryVerify(() => mountConfirm.opened);
                compare(main.devices.find(device => device.device === "/dev/sdb1").mounted, false);
                mountConfirm.close();
                tryVerify(() => !mountConfirm.opened);
                wait(300);

                const mountIcon = findChild(main, "deviceMount");
                verify(mountIcon, "mount icon missing from unmounted device row");
                tryVerify(() => mountIcon.visible);
                mouseClick(mountIcon);
                tryCompare(main, "currentPath", mountPath);
                tryVerify(() => {
                    const mounted = main.devices.find(device => device.device === "/dev/sdb1");
                    return mounted && mounted.mounted && mounted.path === mountPath;
                });

                const mounted = main.devices.find(device => device.device === "/dev/sdb1");
                compare(sidebar.deviceMenuItems(mounted).map(entry => entry.action).join(","), "openInNewTab,unmount,eject");
                const deviceMenu = findChild(sidebar, "deviceMenu");
                const deviceMenuItems = findChild(sidebar, "deviceMenuItems");
                const mountedRow = findChild(main, "deviceRow");
                verify(deviceMenu !== null && deviceMenuItems !== null && mountedRow !== null);
                mouseClick(mountedRow, mountedRow.width / 2, mountedRow.height / 2, Qt.RightButton);
                tryCompare(deviceMenu, "visible", true);
                compare(deviceMenuItems.items.map(entry => entry.action).join(","), "openInNewTab,unmount,eject");
                deviceMenuItems.triggered(deviceMenuItems.items.findIndex(entry => entry.action === "openInNewTab"));
                tryCompare(deviceMenu, "visible", false);
                tryVerify(() => main.tabs.length === 2);
                compare(main.currentPath, mountPath);
                const eject = findChild(main, "deviceEject");
                verify(eject, "eject icon missing from removable device row");
                tryVerify(() => eject.visible);
                const unmountIcon = findChild(main, "deviceUnmount");
                verify(unmountIcon, "unmount icon missing from mounted device row");
                tryVerify(() => unmountIcon.visible);
                mouseClick(unmountIcon);
                tryVerify(() => {
                    const unmounted = main.devices.find(device => device.device === "/dev/sdb1");
                    return unmounted && !unmounted.mounted && unmounted.path === "";
                });
                tryVerify(() => main.currentPath !== mountPath);
                const ejectAfter = findChild(main, "deviceEject");
                verify(ejectAfter, "eject icon missing after unmount");
                tryVerify(() => ejectAfter.visible);
                mouseClick(ejectAfter);
                tryVerify(() => confirm.opened);
                confirm.close();
                compare(main.currentPath !== mountPath, true);
                const unmounted = main.devices.find(device => device.device === "/dev/sdb1");
                main.requestEjectDevice(unmounted);
                tryVerify(() => confirm.opened);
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
