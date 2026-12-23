// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sampleLSBLK = `{"blockdevices":[
  {"name":"sda","label":null,"type":"disk","mountpoint":null,"model":"ST1000LM048-2E7172","size":"931.5G","tran":"sata","rota":true,"children":[
    {"name":"sda1","label":"Storage","type":"part","mountpoint":"/mnt/storage","mountpoints":["/mnt/storage"],"model":null,"size":"931.5G","tran":null,"rota":true,"fstype":"btrfs"}
  ]},
  {"name":"sdb","label":null,"type":"disk","tran":"usb","rm":true,"hotplug":true,"children":[
    {"name":"sdb1","label":"USB","type":"part","mountpoint":null,"mountpoints":[],"fstype":"vfat","size":"8G"}
  ]},
  {"name":"nvme0n1","label":null,"type":"disk","mountpoint":null,"model":"SAMSUNG MZVLB256HBHQ-000L2","size":"238.5G","tran":"nvme","rota":false,"children":[
    {"name":"nvme0n1p1","label":"BOOT","type":"part","mountpoint":"/boot","mountpoints":["/boot"],"fstype":"vfat","parttype":"c12a7328-f81f-11d2-ba4b-00a0c93ec93b","size":"1G","tran":"nvme","rota":false},
    {"name":"nvme0n1p2","label":"ryoku","type":"part","mountpoint":"/var/cache/pacman/pkg","mountpoints":["/var/cache/pacman/pkg","/var/log","/","/home"],"fstype":"btrfs","size":"173.7G","fsavail":"22.7G","tran":"nvme","rota":false},
    {"name":"nvme0n1p4","type":"part","fstype":"ntfs","mountpoint":null,"mountpoints":[],"size":"62.3G","tran":"nvme","rota":false}
  ]},
  {"name":"loop0","label":null,"type":"loop","mountpoint":null,"model":null,"size":"10M","tran":null},
  {"name":"zram0","label":"zram0","type":"disk","mountpoint":"[SWAP]","mountpoints":["[SWAP]"],"model":null,"size":"11.6G","tran":null,"fstype":"swap"}
]}`

func TestDevicesFromJSON(t *testing.T) {
	devices, err := devicesFromJSON([]byte(sampleLSBLK))
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 3 {
		t.Fatalf("got %d devices, want 3: %+v", len(devices), devices)
	}
	if devices[0].Name != "Storage" || devices[0].Path != "/mnt/storage" || devices[0].Kind != "partition" || !devices[0].Mounted || !devices[0].Unmountable {
		t.Fatalf("first partition = %+v", devices[0])
	}
	if devices[1].Name != "USB" || devices[1].Path != "" || devices[1].Device != "/dev/sdb1" || devices[1].Mounted || !devices[1].Removable {
		t.Fatalf("unmounted USB = %+v", devices[1])
	}
	if devices[2].Name != "ryoku" || devices[2].Path != "/" || devices[2].Device != "/dev/nvme0n1p2" || !devices[2].Mounted || devices[2].Unmountable {
		t.Fatalf("system partition = %+v", devices[2])
	}
	if devices[2].Size != "173.7G" || devices[2].Free != "22.7G" || devices[1].Free != "" {
		t.Fatalf("free space: system %q, unmounted %q", devices[2].Free, devices[1].Free)
	}
	for _, device := range devices {
		if device.Device == "/dev/nvme0n1p1" || device.Device == "/dev/nvme0n1p4" ||
			strings.HasPrefix(device.Device, "/dev/zram") || strings.HasPrefix(device.Device, "/dev/loop") {
			t.Fatalf("hidden device leaked into listing: %+v", device)
		}
	}
}

func TestDevicesFromJSONHasOnlyBrowsablePaths(t *testing.T) {
	devices, err := devicesFromJSON([]byte(sampleLSBLK))
	if err != nil {
		t.Fatal(err)
	}
	for _, device := range devices {
		if device.Mounted && (device.Path == "" || !filepath.IsAbs(device.Path)) {
			t.Fatalf("unbrowsable device = %+v", device)
		}
		if !device.Mounted && device.Path != "" {
			t.Fatalf("unmounted device has path %q: %+v", device.Path, device)
		}
	}
}

func TestDevicesHideBootPartitionsOnRemovableDrives(t *testing.T) {
	data := []byte(`{"blockdevices":[{"name":"sdb","type":"disk","rm":true,"hotplug":true,"children":[
		{"name":"sdb1","label":"Ventoy","type":"part","fstype":"exfat","mountpoint":"/run/media/user/Ventoy","parttype":"0x7"},
		{"name":"sdb2","label":"VTOYEFI","type":"part","fstype":"vfat","mountpoint":"/run/media/user/VTOYEFI","parttype":"0xef"}
	]}]}`)
	devices, err := devicesFromJSON(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 1 || devices[0].Device != "/dev/sdb1" || devices[0].Path != "/run/media/user/Ventoy" {
		t.Fatalf("devices = %+v", devices)
	}
}

func TestDevicesShowSystemPartitionAndKeepSecondaryStorage(t *testing.T) {
	data := []byte(`{"blockdevices":[
		{"name":"nvme0n1","type":"disk","children":[
			{"name":"nvme0n1p1","type":"part","fstype":"vfat","mountpoint":"/boot","parttype":"c12a7328-f81f-11d2-ba4b-00a0c93ec93b"},
			{"name":"nvme0n1p2","label":"ryoku","type":"part","fstype":"btrfs","mountpoints":["/","/home","/var/log"]},
			{"name":"nvme0n1p4","type":"part","fstype":"ntfs","mountpoint":null}
		]},
		{"name":"sdc","type":"disk","tran":"sata","children":[
			{"name":"sdc1","type":"part","fstype":"ext4","mountpoint":null,"label":"Backup"}
		]}
	]}`)
	devices, err := devicesFromJSON(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 2 {
		t.Fatalf("devices = %+v", devices)
	}
	if devices[0].Device != "/dev/nvme0n1p2" || devices[0].Path != "/" || devices[0].Name != "ryoku" {
		t.Fatalf("system partition = %+v", devices[0])
	}
	if devices[1].Device != "/dev/sdc1" || devices[1].Name != "Backup" || devices[1].Mounted {
		t.Fatalf("secondary storage = %+v", devices[1])
	}
}

func TestDevicesHideKernelVolumeFilesystems(t *testing.T) {
	data := []byte(`{"blockdevices":[{"name":"sdd","type":"disk","children":[
		{"name":"sdd1","type":"part","fstype":"linux_raid_member","mountpoint":null},
		{"name":"sdd2","type":"part","fstype":"LVM2_member","mountpoint":null},
		{"name":"sdd3","type":"part","fstype":"crypto_LUKS","mountpoint":null}
	]}]}`)
	devices, err := devicesFromJSON(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 0 {
		t.Fatalf("devices = %+v", devices)
	}
}

func useFakeLSBLK(t *testing.T, body string) {
	t.Helper()
	dir := t.TempDir()
	script := filepath.Join(dir, "lsblk")
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	original := lsblkBin
	lsblkBin = script
	t.Cleanup(func() { lsblkBin = original })
}

func useFakeLSBLKJSON(t *testing.T, data string) {
	t.Helper()
	useFakeLSBLK(t, "#!/bin/sh\ncat <<'LSBLK'\n"+data+"\nLSBLK\n")
}

func TestListDevicesHermetic(t *testing.T) {
	useFakeLSBLKJSON(t, sampleLSBLK)
	result, apiErr := listDevices(context.Background())
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if len(result.Devices) != 3 {
		t.Fatalf("got %d devices, want 3: %+v", len(result.Devices), result.Devices)
	}
	if result.Devices[0].Name != "Storage" || result.Devices[0].Path != "/mnt/storage" || result.Devices[0].Kind != "partition" {
		t.Fatalf("partition = %+v", result.Devices[0])
	}
}

func TestHandleLineDevicesFailure(t *testing.T) {
	useFakeLSBLK(t, "#!/bin/sh\nexit 1\n")
	line, err := HandleLine(`{"id":7,"cmd":"devices"}`)
	if err != nil {
		t.Fatal(err)
	}
	var resp Response
	if err := json.Unmarshal(line, &resp); err != nil {
		t.Fatal(err)
	}
	if resp.ID != 7 || resp.OK || resp.Code != errDevices || resp.Error != msgDevices {
		t.Fatalf("response = %+v", resp)
	}
}

func TestHandleLineDevicesHermetic(t *testing.T) {
	useFakeLSBLKJSON(t, sampleLSBLK)
	line, err := HandleLine(`{"id":5,"cmd":"devices"}`)
	if err != nil {
		t.Fatal(err)
	}
	var resp Response
	if err := json.Unmarshal(line, &resp); err != nil {
		t.Fatal(err)
	}
	if resp.ID != 5 || !resp.OK {
		t.Fatalf("response = %+v", resp)
	}
	var result DevicesResult
	if err := json.Unmarshal(resp.Result, &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Devices) != 3 || result.Devices[0].Device != "/dev/sda1" {
		t.Fatalf("devices = %+v", result.Devices)
	}
}

func TestListDevices(t *testing.T) {
	if _, err := os.Stat(lsblkBin); err != nil {
		t.Skip("lsblk not installed")
	}
	result, apiErr := listDevices(context.Background())
	if apiErr != nil {
		t.Fatal(apiErr)
	}
	if len(result.Devices) == 0 {
		t.Fatal("no devices returned")
	}
	assertDeviceFields(t, result.Devices)
}

func assertDeviceFields(t *testing.T, devices []Device) {
	t.Helper()
	for _, device := range devices {
		if device.Name == "" || !strings.HasPrefix(device.Device, "/dev/") {
			t.Errorf("device = %+v", device)
		}
		switch device.Kind {
		case "partition", "ssd", "hdd", "drive":
		default:
			t.Errorf("unexpected kind %q on %+v", device.Kind, device)
		}
		if device.Mounted && !filepath.IsAbs(device.Path) {
			t.Errorf("unbrowsable path %q on %+v", device.Path, device)
		}
		if !device.Mounted && device.Path != "" {
			t.Errorf("unmounted device has path %q on %+v", device.Path, device)
		}
	}
}

func TestValidDeviceName(t *testing.T) {
	for _, name := range []string{"sda", "nvme0n1p1", "mmcblk0p1", "dm-0", "cciss!c0d0p1"} {
		if !validDeviceName(name) {
			t.Errorf("rejected %q", name)
		}
	}
	for _, name := range []string{"", "..", "../sda", "sda/1", `sda\1`, "sda 1", "sda\x00"} {
		if validDeviceName(name) {
			t.Errorf("accepted %q", name)
		}
	}
}

func TestDisplayNameFromMount(t *testing.T) {
	cases := []struct {
		name  string
		label string
		mount string
		want  string
	}{
		{"sdb1", "", "/mnt/backup", "Backup"},
		{"sdc1", "", "/media/USB", "USB"},
		{"sdd1", "", "/home", "Home"},
		{"sde1", "", "/home/alice/", "Home"},
		{"sdf1", "", "/", "Files"},
		{"sdg1", "MyLabel", "/mnt/backup", "MyLabel"},
	}
	for _, tc := range cases {
		got := displayName(lsblkDevice{Name: tc.name, Label: tc.label, Mountpoint: tc.mount})
		if got != tc.want {
			t.Errorf("displayName(%q, %q, %q) = %q, want %q", tc.name, tc.label, tc.mount, got, tc.want)
		}
	}
}

func TestDevicesFromJSONSkipsUnmountedDevices(t *testing.T) {
	data := []byte(`{"blockdevices":[{"name":"sda","type":"disk","rota":true,"children":[{"name":"sda2","type":"part","mountpoint":null,"rota":true}]}]}`)
	devices, err := devicesFromJSON(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 0 {
		t.Fatalf("got %d devices, want 0: %+v", len(devices), devices)
	}
}

func TestDevicesSkipLoopTransportAndSwap(t *testing.T) {
	data := []byte(`{"blockdevices":[
		{"name":"sda2","type":"part","mountpoint":"[SWAP]","rota":true},
		{"name":"sdz","type":"disk","tran":"loop","rota":true}
	]}`)
	devices, err := devicesFromJSON(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 0 {
		t.Fatalf("got %d devices, want 0: %+v", len(devices), devices)
	}
}

func TestDevicesFromJSONRejectsMalformed(t *testing.T) {
	for _, data := range []string{`not json`, `{"blockdevices":`, `{"blockdevices":"nope"}`} {
		if _, err := devicesFromJSON([]byte(data)); err == nil {
			t.Errorf("accepted %q", data)
		}
	}
}

func TestListDevicesFailsWhenCommandFails(t *testing.T) {
	useFakeLSBLK(t, "#!/bin/sh\nexit 1\n")
	_, apiErr := listDevices(context.Background())
	if apiErr == nil || apiErr.Code != errDevices || apiErr.Message != msgDevices {
		t.Fatalf("error = %+v", apiErr)
	}
}

func TestListDevicesFailsOnGarbage(t *testing.T) {
	useFakeLSBLK(t, "#!/bin/sh\necho 'not json'\n")
	_, apiErr := listDevices(context.Background())
	if apiErr == nil || apiErr.Code != errDevices || apiErr.Message != msgDevices {
		t.Fatalf("error = %+v", apiErr)
	}
}

func TestHandleLineDevicesRoundTrip(t *testing.T) {
	if _, err := os.Stat(lsblkBin); err != nil {
		t.Skip("lsblk not installed")
	}
	line, err := HandleLine(`{"id":5,"cmd":"devices"}`)
	if err != nil {
		t.Fatal(err)
	}
	var resp Response
	if err := json.Unmarshal(line, &resp); err != nil {
		t.Fatal(err)
	}
	if resp.ID != 5 || !resp.OK {
		t.Fatalf("response = %+v", resp)
	}
	var result DevicesResult
	if err := json.Unmarshal(resp.Result, &result); err != nil {
		t.Fatal(err)
	}
	if result.Devices == nil {
		t.Fatal("devices is null")
	}
	assertDeviceFields(t, result.Devices)
}

func TestDevicesIncludeUnmountedFilesystems(t *testing.T) {
	data := []byte(`{"blockdevices":[
		{"name":"sdb","type":"disk","rm":true,"hotplug":true,"fstype":null,"children":[
			{"name":"sdb1","label":"USB","type":"part","fstype":"vfat","mountpoint":null,"size":"8G","rm":false,"hotplug":false},
			{"name":"sdb2","label":"Empty","type":"part","fstype":null,"mountpoint":null,"size":"1G"},
			{"name":"sdb3","label":"Secret","type":"part","fstype":"crypto_LUKS","mountpoint":null,"size":"2G"},
			{"name":"sdb4","label":"Swap","type":"part","fstype":"swap","mountpoint":null,"size":"2G"}
		]}
	]}`)
	devices, err := devicesFromJSON(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 1 {
		t.Fatalf("got %d devices, want 1: %+v", len(devices), devices)
	}
	usb := devices[0]
	if usb.Name != "USB" || usb.Device != "/dev/sdb1" || usb.Path != "" || usb.Mounted || !usb.Removable {
		t.Fatalf("unmounted USB = %+v", usb)
	}
	if usb.Kind != "partition" {
		t.Fatalf("unmounted partition kind = %q", usb.Kind)
	}
}

func TestDevicesMountedRemovableFlag(t *testing.T) {
	data := []byte(`{"blockdevices":[
		{"name":"sdb","type":"disk","rm":true,"hotplug":true,"children":[
			{"name":"sdb1","label":"USB","type":"part","mountpoint":"/media/usb","fstype":"vfat"}
		]},
		{"name":"sda","type":"disk","rota":true,"children":[
			{"name":"sda1","label":"Storage","type":"part","mountpoint":"/mnt/storage","fstype":"btrfs"}
		]}
	]}`)
	devices, err := devicesFromJSON(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 2 {
		t.Fatalf("got %d devices, want 2: %+v", len(devices), devices)
	}
	if !devices[0].Mounted || !devices[0].Removable || devices[0].Path != "/media/usb" {
		t.Fatalf("removable partition = %+v", devices[0])
	}
	if devices[1].Removable {
		t.Fatalf("internal partition marked removable: %+v", devices[1])
	}
}
