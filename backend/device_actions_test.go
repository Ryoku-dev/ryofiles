// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const unmountedUSB = `{"blockdevices":[
  {"name":"sdb","type":"disk","rm":true,"hotplug":true,"fstype":null,"children":[
    {"name":"sdb1","label":"USB","type":"part","fstype":"vfat","mountpoint":null,"size":"8G"},
    {"name":"sdb2","label":"No FS","type":"part","fstype":null,"mountpoint":null,"size":"1G"}
  ]}
]}`

const mountedUSB = `{"blockdevices":[
  {"name":"sdb","type":"disk","rm":true,"hotplug":true,"fstype":null,"children":[
    {"name":"sdb1","label":"USB","type":"part","fstype":"vfat","mountpoint":"/media/user/USB","size":"8G"},
    {"name":"sdb2","label":"Other","type":"part","fstype":"ext4","mountpoint":"/media/user/Other","size":"4G"}
  ]}
]}`

const mountedInternal = `{"blockdevices":[
  {"name":"sda","type":"disk","rota":true,"rm":false,"hotplug":false,"children":[
    {"name":"sda1","label":"Storage","type":"part","fstype":"btrfs","mountpoint":"/mnt/storage","size":"931G"}
  ]}
]}`

const systemDisk = `{"blockdevices":[
  {"name":"nvme0n1","type":"disk","rota":false,"rm":false,"hotplug":false,"children":[
    {"name":"nvme0n1p1","type":"part","fstype":"vfat","mountpoint":"/boot","parttype":"c12a7328-f81f-11d2-ba4b-00a0c93ec93b"},
    {"name":"nvme0n1p2","type":"part","fstype":"btrfs","mountpoint":"/","mountpoints":["/","/home"]},
    {"name":"nvme0n1p4","type":"part","fstype":"ntfs","mountpoint":null}
  ]}
]}`

const mountedUSBBoot = `{"blockdevices":[
  {"name":"sdb","type":"disk","rm":true,"hotplug":true,"children":[
    {"name":"sdb1","label":"USB","type":"part","fstype":"exfat","mountpoint":"/run/media/user/USB"},
    {"name":"sdb2","label":"EFI","type":"part","fstype":"vfat","mountpoint":"/run/media/user/EFI","parttype":"0xef"}
  ]}
]}`

// useFakeDeviceTools replaces lsblk and udisksctl with scripts in a temp dir
// and returns the path where udisksctl records each argv line.
func useFakeDeviceTools(t *testing.T, lsblkBody, udisksBody string) string {
	t.Helper()
	dir := t.TempDir()
	logPath := filepath.Join(dir, "udisks.log")
	marker := filepath.Join(dir, "changed")
	lsblk := filepath.Join(dir, "lsblk")
	udisks := filepath.Join(dir, "udisksctl")
	lsblkBody = strings.ReplaceAll(lsblkBody, "CHANGED", marker)
	udisksBody = strings.ReplaceAll(udisksBody, "LOG", logPath)
	udisksBody = strings.ReplaceAll(udisksBody, "CHANGED", marker)
	if err := os.WriteFile(lsblk, []byte(lsblkBody), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(udisks, []byte(udisksBody), 0o755); err != nil {
		t.Fatal(err)
	}
	originalLSBLK, originalUdisks := lsblkBin, udisksctlBin
	lsblkBin, udisksctlBin = lsblk, udisks
	t.Cleanup(func() {
		lsblkBin, udisksctlBin = originalLSBLK, originalUdisks
	})
	return logPath
}

func switchOnChange(lsblkBefore, lsblkAfter string) string {
	return "#!/bin/sh\nif [ -f 'CHANGED' ]; then\ncat <<'JSON'\n" + lsblkAfter +
		"\nJSON\nelse\ncat <<'JSON'\n" + lsblkBefore + "\nJSON\nfi\n"
}

const recordingUdisks = "#!/bin/sh\necho \"$@\" >> 'LOG'\ntouch 'CHANGED'\nexit 0\n"

func readLog(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return ""
		}
		t.Fatal(err)
	}
	return string(data)
}

func TestMountDeviceSuccess(t *testing.T) {
	logPath := useFakeDeviceTools(t,
		switchOnChange(unmountedUSB, mountedUSB), recordingUdisks)
	result, apiErr := mountDevice(context.Background(), "/dev/sdb1", "")
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if result.Path != "/media/user/USB" {
		t.Fatalf("path = %q", result.Path)
	}
	if len(result.Devices) != 2 || !result.Devices[0].Mounted || result.Devices[0].Path != "/media/user/USB" {
		t.Fatalf("devices = %+v", result.Devices)
	}
	want := "mount --block-device /dev/sdb1 --no-user-interaction\n"
	if got := readLog(t, logPath); got != want {
		t.Fatalf("udisksctl args = %q, want %q", got, want)
	}
}

func TestMountDeviceAlreadyMountedSkipsHelper(t *testing.T) {
	logPath := useFakeDeviceTools(t, "#!/bin/sh\ncat <<'JSON'\n"+mountedUSB+"\nJSON\n", recordingUdisks)
	result, apiErr := mountDevice(context.Background(), "/dev/sdb1", "")
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if result.Path != "/media/user/USB" {
		t.Fatalf("path = %q", result.Path)
	}
	if got := readLog(t, logPath); got != "" {
		t.Fatalf("udisksctl ran: %q", got)
	}
}

func TestMountDeviceRejectsBadTargets(t *testing.T) {
	useFakeDeviceTools(t, "#!/bin/sh\ncat <<'JSON'\n"+unmountedUSB+"\nJSON\n", recordingUdisks)
	cases := []struct {
		device string
		code   string
		msg    string
	}{
		{"/dev/../etc", errBadPath, msgBadPath},
		{"/dev/sdz1", errDeviceNotFound, msgDeviceNotFound},
		{"/dev/sdb2", errDeviceNotMountable, msgDeviceNotMountable},
	}
	for _, tc := range cases {
		_, apiErr := mountDevice(context.Background(), tc.device, "")
		if apiErr == nil || apiErr.Code != tc.code || apiErr.Message != tc.msg {
			t.Errorf("mountDevice(%q) = %+v, want %s %s", tc.device, apiErr, tc.code, tc.msg)
		}
	}
}

func TestUnmountDeviceSuccess(t *testing.T) {
	logPath := useFakeDeviceTools(t,
		switchOnChange(mountedUSB, unmountedUSB), recordingUdisks)
	result, apiErr := unmountDevice(context.Background(), "/dev/sdb1", "")
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if len(result.Devices) != 1 || result.Devices[0].Device != "/dev/sdb1" || result.Devices[0].Mounted {
		t.Fatalf("devices = %+v", result.Devices)
	}
	want := "unmount --block-device /dev/sdb1 --no-user-interaction\n"
	if got := readLog(t, logPath); got != want {
		t.Fatalf("udisksctl args = %q, want %q", got, want)
	}
}

func TestUnmountDeviceRefusesSystemAndHiddenTargets(t *testing.T) {
	logPath := useFakeDeviceTools(t, "#!/bin/sh\ncat <<'JSON'\n"+systemDisk+"\nJSON\n", recordingUdisks)
	if _, apiErr := unmountDevice(context.Background(), "/dev/nvme0n1p2", ""); apiErr == nil ||
		apiErr.Code != errDeviceSystemMount || apiErr.Message != msgDeviceSystemMount {
		t.Fatalf("system unmount error = %+v", apiErr)
	}
	for _, device := range []string{"/dev/nvme0n1p1", "/dev/nvme0n1p4"} {
		if _, apiErr := unmountDevice(context.Background(), device, ""); apiErr == nil ||
			apiErr.Code != errDeviceSystem || apiErr.Message != msgDeviceSystem {
			t.Errorf("unmountDevice(%q) = %+v, want %s", device, apiErr, errDeviceSystem)
		}
	}
	if got := readLog(t, logPath); got != "" {
		t.Fatalf("udisksctl ran for refused unmount: %q", got)
	}
}

func TestUnmountDeviceRejectsBadTargets(t *testing.T) {
	useFakeDeviceTools(t, "#!/bin/sh\ncat <<'JSON'\n"+unmountedUSB+"\nJSON\n", recordingUdisks)
	cases := []struct {
		device string
		code   string
		msg    string
	}{
		{"/dev/../etc", errBadPath, msgBadPath},
		{"/dev/sdz1", errDeviceNotFound, msgDeviceNotFound},
		{"/dev/sdb1", errDeviceNotMounted, msgDeviceNotMounted},
	}
	for _, tc := range cases {
		_, apiErr := unmountDevice(context.Background(), tc.device, "")
		if apiErr == nil || apiErr.Code != tc.code || apiErr.Message != tc.msg {
			t.Errorf("unmountDevice(%q) = %+v, want %s %s", tc.device, apiErr, tc.code, tc.msg)
		}
	}
}

func TestUnmountDeviceHelperFailure(t *testing.T) {
	useFakeDeviceTools(t, "#!/bin/sh\ncat <<'JSON'\n"+mountedUSB+"\nJSON\n", "#!/bin/sh\nexit 1\n")
	_, apiErr := unmountDevice(context.Background(), "/dev/sdb1", "")
	if apiErr == nil || apiErr.Code != errDeviceUnmount || apiErr.Message != msgDeviceUnmountFailed {
		t.Fatalf("error = %+v", apiErr)
	}
}

func TestMountDeviceHelperFailure(t *testing.T) {
	useFakeDeviceTools(t, "#!/bin/sh\ncat <<'JSON'\n"+unmountedUSB+"\nJSON\n", "#!/bin/sh\nexit 1\n")
	_, apiErr := mountDevice(context.Background(), "/dev/sdb1", "")
	if apiErr == nil || apiErr.Code != errDeviceMount || apiErr.Message != msgDeviceMountFailed {
		t.Fatalf("error = %+v", apiErr)
	}
}

func TestEjectDeviceUnmountsAllThenPowersOffDrive(t *testing.T) {
	logPath := useFakeDeviceTools(t,
		switchOnChange(mountedUSB, `{"blockdevices":[]}`), recordingUdisks)
	result, apiErr := ejectDevice(context.Background(), "/dev/sdb1", "")
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if len(result.Devices) != 0 {
		t.Fatalf("devices after eject = %+v", result.Devices)
	}
	want := "unmount --block-device /dev/sdb1 --no-user-interaction\n" +
		"unmount --block-device /dev/sdb2 --no-user-interaction\n" +
		"power-off --block-device /dev/sdb --no-user-interaction\n"
	if got := readLog(t, logPath); got != want {
		t.Fatalf("udisksctl args = %q, want %q", got, want)
	}
}

func TestEjectDeviceRefusesNonRemovableDrive(t *testing.T) {
	logPath := useFakeDeviceTools(t, "#!/bin/sh\ncat <<'JSON'\n"+mountedInternal+"\nJSON\n", recordingUdisks)
	_, apiErr := ejectDevice(context.Background(), "/dev/sda1", "")
	if apiErr == nil || apiErr.Code != errDeviceNotRemovable || apiErr.Message != msgDeviceNotRemovable {
		t.Fatalf("error = %+v", apiErr)
	}
	if got := readLog(t, logPath); got != "" {
		t.Fatalf("udisksctl ran on internal drive: %q", got)
	}
}

func TestEjectDeviceStopsWhenUnmountFails(t *testing.T) {
	logPath := useFakeDeviceTools(t,
		"#!/bin/sh\ncat <<'JSON'\n"+mountedUSB+"\nJSON\n",
		"#!/bin/sh\necho \"$@\" >> 'LOG'\nexit 1\n")
	_, apiErr := ejectDevice(context.Background(), "/dev/sdb1", "")
	if apiErr == nil || apiErr.Code != errDeviceEject || apiErr.Message != msgDeviceEjectFailed {
		t.Fatalf("error = %+v", apiErr)
	}
	want := "unmount --block-device /dev/sdb1 --no-user-interaction\n"
	if got := readLog(t, logPath); got != want {
		t.Fatalf("udisksctl args = %q, want %q", got, want)
	}
}

func TestMountAndEjectRejectHiddenSystemDevices(t *testing.T) {
	logPath := useFakeDeviceTools(t, "#!/bin/sh\ncat <<'JSON'\n"+systemDisk+"\nJSON\n", recordingUdisks)
	for _, device := range []string{"/dev/nvme0n1p1", "/dev/nvme0n1p4"} {
		if _, apiErr := mountDevice(context.Background(), device, ""); apiErr == nil ||
			apiErr.Code != errDeviceSystem || apiErr.Message != msgDeviceSystem {
			t.Errorf("mountDevice(%q) = %+v, want %s", device, apiErr, errDeviceSystem)
		}
		if _, apiErr := ejectDevice(context.Background(), device, ""); apiErr == nil ||
			apiErr.Code != errDeviceSystem || apiErr.Message != msgDeviceSystem {
			t.Errorf("ejectDevice(%q) = %+v, want %s", device, apiErr, errDeviceSystem)
		}
	}
	if got := readLog(t, logPath); got != "" {
		t.Fatalf("udisksctl ran for hidden system devices: %q", got)
	}
}

func TestMountedSystemPartitionOpensAtRoot(t *testing.T) {
	useFakeDeviceTools(t, "#!/bin/sh\ncat <<'JSON'\n"+systemDisk+"\nJSON\n", recordingUdisks)
	result, apiErr := mountDevice(context.Background(), "/dev/nvme0n1p2", "")
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if result.Path != "/" {
		t.Fatalf("path = %q", result.Path)
	}
	if len(result.Devices) != 1 || result.Devices[0].Path != "/" || result.Devices[0].Name != "Files" {
		t.Fatalf("devices = %+v", result.Devices)
	}
	_, apiErr = ejectDevice(context.Background(), "/dev/nvme0n1p2", "")
	if apiErr == nil || apiErr.Code != errDeviceNotRemovable {
		t.Fatalf("eject error = %+v", apiErr)
	}
}

func TestMountDeviceUsesAllMountpoints(t *testing.T) {
	data := `{"blockdevices":[{"name":"sdb","type":"disk","rm":true,"children":[
		{"name":"sdb1","label":"USB","type":"part","fstype":"exfat","mountpoint":null,"mountpoints":["/run/media/user/USB"]}
	]}]}`
	logPath := useFakeDeviceTools(t, "#!/bin/sh\ncat <<'JSON'\n"+data+"\nJSON\n", recordingUdisks)
	result, apiErr := mountDevice(context.Background(), "/dev/sdb1", "")
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if result.Path != "/run/media/user/USB" {
		t.Fatalf("path = %q", result.Path)
	}
	if got := readLog(t, logPath); got != "" {
		t.Fatalf("udisksctl ran for mounted device: %q", got)
	}
}

func TestEjectDeviceUnmountsHiddenBootPartitionToo(t *testing.T) {
	logPath := useFakeDeviceTools(t,
		switchOnChange(mountedUSBBoot, `{"blockdevices":[]}`), recordingUdisks)
	if _, apiErr := ejectDevice(context.Background(), "/dev/sdb1", ""); apiErr != nil {
		t.Fatal(apiErr)
	}
	want := "unmount --block-device /dev/sdb1 --no-user-interaction\n" +
		"unmount --block-device /dev/sdb2 --no-user-interaction\n" +
		"power-off --block-device /dev/sdb --no-user-interaction\n"
	if got := readLog(t, logPath); got != want {
		t.Fatalf("udisksctl args = %q, want %q", got, want)
	}
}

func TestEjectDeviceRejectsBadTargets(t *testing.T) {
	useFakeDeviceTools(t, "#!/bin/sh\ncat <<'JSON'\n"+mountedUSB+"\nJSON\n", recordingUdisks)
	for _, device := range []string{"", "sdb1", "/dev/../sda1", "/dev/sdz1"} {
		if _, apiErr := ejectDevice(context.Background(), device, ""); apiErr == nil {
			t.Errorf("ejectDevice(%q) succeeded", device)
		}
	}
}

// stick is one USB drive at sdb with two mounted filesystems.
func stick(uuid, serial string) string {
	return `{"blockdevices":[{"name":"sdb","type":"disk","rm":true,"hotplug":true,"uuid":null,"serial":"` + serial + `","children":[
    {"name":"sdb1","label":"USB","type":"part","fstype":"vfat","mountpoint":"/media/user/USB","uuid":"` + uuid + `","serial":null},
    {"name":"sdb2","type":"part","fstype":"ext4","mountpoint":"/media/user/Other","uuid":"second","serial":null}
  ]}]}`
}

func TestDeviceIDHoldsFilesystemAndDrive(t *testing.T) {
	for _, tc := range []struct{ uuid, serial, want string }{
		{"AAAA", "one", "AAAA/one"}, {"AAAA", "", "AAAA/"}, {"", "one", "/one"}, {"", "", ""},
	} {
		devices, err := devicesFromJSON([]byte(stick(tc.uuid, tc.serial)))
		if err != nil || len(devices) != 2 {
			t.Fatalf("devices = %+v, %v", devices, err)
		}
		if devices[0].ID != tc.want {
			t.Errorf("id = %q, want %q", devices[0].ID, tc.want)
		}
	}
}

// The next stick gets the same /dev name. What was asked about the first is not done to it.
func TestDeviceActionsRefuseAnotherDrive(t *testing.T) {
	actions := map[string]func(context.Context, string, string) (DeviceActionResult, *APIError){
		"mount": mountDevice, "unmount": unmountDevice, "eject": ejectDevice,
	}
	for name, act := range actions {
		for _, now := range []string{stick("BBBB", "one"), stick("AAAA", "two"), stick("", ""), `{"blockdevices":[]}`} {
			logPath := useFakeDeviceTools(t, "#!/bin/sh\ncat <<'JSON'\n"+now+"\nJSON\n", recordingUdisks)
			if _, apiErr := act(context.Background(), "/dev/sdb1", "AAAA/one"); apiErr == nil || apiErr.Code != errDeviceNotFound {
				t.Errorf("%s of another drive = %+v", name, apiErr)
			}
			if got := readLog(t, logPath); got != "" {
				t.Errorf("%s ran udisksctl on another drive: %q", name, got)
			}
		}
		useFakeDeviceTools(t, "#!/bin/sh\ncat <<'JSON'\n"+stick("AAAA", "one")+"\nJSON\n", recordingUdisks)
		if _, apiErr := act(context.Background(), "/dev/sdb1", "AAAA/one"); apiErr != nil {
			t.Errorf("%s of the same drive = %+v", name, apiErr)
		}
	}
}

func TestEjectDeviceStopsWhenTheDriveIsSwapped(t *testing.T) {
	logPath := useFakeDeviceTools(t, switchOnChange(stick("AAAA", "one"), stick("AAAA", "two")), recordingUdisks)
	if _, apiErr := ejectDevice(context.Background(), "/dev/sdb1", "AAAA/one"); apiErr == nil || apiErr.Code != errDeviceEject || apiErr.Message != msgDeviceEjectHalf {
		t.Fatalf("error = %+v", apiErr)
	}
	if got, want := readLog(t, logPath), "unmount --block-device /dev/sdb1 --no-user-interaction\n"; got != want {
		t.Fatalf("udisksctl args = %q, want %q", got, want)
	}
}
