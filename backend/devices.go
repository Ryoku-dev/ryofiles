// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"time"
)

// Device is one disk or partition for the sidebar. Path is the mount point
// when mounted and empty when the device is available to mount.
type Device struct {
	Name   string `json:"name"`
	Label  string `json:"label"`
	Path   string `json:"path"`
	Kind   string `json:"kind"`
	Size   string `json:"size"`
	Free   string `json:"free,omitempty"`
	Model  string `json:"model"`
	Mount  string `json:"mount,omitempty"`
	Device string `json:"device"`
	// ID is the filesystem and the drive behind the /dev name, which the next stick can get.
	ID          string `json:"id,omitempty"`
	Mounted     bool   `json:"mounted"`
	Removable   bool   `json:"removable,omitempty"`
	Unmountable bool   `json:"unmountable,omitempty"`
}

// DevicesResult is the reply to a devices request.
type DevicesResult struct {
	Devices []Device `json:"devices"`
}

// DeviceActionResult is the reply to a mount or eject request. Devices is the
// refreshed list after the action, and Path is the mount point after a mount.
type DeviceActionResult struct {
	Path    string   `json:"path,omitempty"`
	Devices []Device `json:"devices"`
}

type lsblkDevice struct {
	Name        string        `json:"name"`
	Label       string        `json:"label"`
	Type        string        `json:"type"`
	Mountpoint  string        `json:"mountpoint"`
	Mountpoints []string      `json:"mountpoints"`
	Model       string        `json:"model"`
	Size        string        `json:"size"`
	FSAvail     string        `json:"fsavail"`
	Tran        string        `json:"tran"`
	Rota        bool          `json:"rota"`
	RM          bool          `json:"rm"`
	Hotplug     bool          `json:"hotplug"`
	FSType      string        `json:"fstype"`
	PartType    string        `json:"parttype"`
	UUID        string        `json:"uuid"`
	Serial      string        `json:"serial"`
	Children    []lsblkDevice `json:"children"`
}

type lsblkOutput struct {
	BlockDevices []lsblkDevice `json:"blockdevices"`
}

// displayName derives a human name from what the system reports. A filesystem
// label wins, then the meaning of the mount point, then the hardware model,
// then the kernel name. No device name is special cased.
func displayName(item lsblkDevice) string {
	if item.Label != "" {
		return item.Label
	}
	mount := item.Mountpoint
	if mount != "/" {
		mount = strings.TrimSuffix(mount, "/")
	}
	switch {
	case mount == "/":
		return "Files"
	case mount == "/home" || strings.HasPrefix(mount, "/home/"):
		return "Home"
	case strings.HasPrefix(mount, "/mnt/") || strings.HasPrefix(mount, "/media/"):
		parts := strings.Split(strings.Trim(mount, "/"), "/")
		base := parts[len(parts)-1]
		if base != "" {
			return strings.ToUpper(base[:1]) + base[1:]
		}
	}
	if item.Model != "" {
		return item.Model
	}
	return item.Name
}

// validDeviceName keeps the constructed node a direct child of /dev. Kernel
// names use letters, digits and a few separators; nothing else belongs there.
func validDeviceName(name string) bool {
	if name == "" || name == "." || name == ".." {
		return false
	}
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9',
			r == '-', r == '_', r == '.', r == ':', r == '!':
		default:
			return false
		}
	}
	return true
}

// deviceKind uses the reported transport and rotation flag, not a name table.
func deviceKind(item lsblkDevice) string {
	if item.Type == "part" {
		return "partition"
	}
	if item.Tran == "nvme" || !item.Rota {
		return "ssd"
	}
	return "hdd"
}

// deviceMountpoints returns every real mount point for an lsblk row. Newer
// lsblk reports all locations in MOUNTPOINTS, which matters when a partition
// carries several subvolumes; older versions only report the singular field.
func deviceMountpoints(item lsblkDevice) []string {
	var points []string
	for _, mount := range item.Mountpoints {
		if mount == "" || mount == "[SWAP]" {
			continue
		}
		points = append(points, mount)
	}
	if len(points) == 0 && item.Mountpoint != "" && item.Mountpoint != "[SWAP]" {
		points = append(points, item.Mountpoint)
	}
	return points
}

// systemMount reports whether a mount point belongs to the operating system
// rather than user storage. Extra disks and removable media usually live
// under /mnt, /media or /run/media, while the root, home, boot and package
// subvolumes are part of the installed system.
func systemMount(mount string) bool {
	if mount == "/" || mount == "/.snapshots" {
		return true
	}
	if mount == "/run" || (strings.HasPrefix(mount, "/run/") && !strings.HasPrefix(mount, "/run/media/")) {
		return true
	}
	for _, root := range []string{"/boot", "/efi", "/home", "/usr", "/var", "/etc", "/opt", "/nix", "/proc", "/sys", "/dev", "/swap"} {
		if mount == root || strings.HasPrefix(mount, root+"/") {
			return true
		}
	}
	return false
}

// bootPartition reports partition-table types that exist to boot or swap the
// machine, including EFI System Partitions on removable drives.
func bootPartition(item lsblkDevice) bool {
	if item.Type != "part" {
		return false
	}
	switch strings.ToLower(item.PartType) {
	case "c12a7328-f81f-11d2-ba4b-00a0c93ec93b", // EFI System
		"21686148-6449-6e6f-744e-656564454649", // BIOS boot
		"0xef",                                 // MBR EFI
		"0x82",                                 // MBR Linux swap
		"0657fd6d-a4ab-43c4-84e5-0933c84b4f4f": // GPT Linux swap
		return true
	}
	return false
}

// preferredMountpoint picks the path the sidebar opens for a mounted device.
// The root filesystem wins so a system partition carrying several btrfs
// subvolumes opens at "/" rather than at a package cache or log directory.
func preferredMountpoint(points []string) string {
	for _, mount := range points {
		if mount == "/" {
			return mount
		}
	}
	for _, mount := range points {
		if !systemMount(mount) {
			return mount
		}
	}
	if len(points) == 0 {
		return ""
	}
	return points[0]
}

func hasSystemMount(item lsblkDevice) bool {
	for _, mount := range deviceMountpoints(item) {
		if systemMount(mount) {
			return true
		}
	}
	return false
}

// hasSystemContent marks the disk that hosts the installed system. Unmounted
// partitions on that disk are usually boot or leftover OS partitions, not
// storage the user wants in the sidebar.
func hasSystemContent(item lsblkDevice) bool {
	if hasSystemMount(item) || bootPartition(item) {
		return true
	}
	for _, sub := range item.Children {
		if hasSystemContent(sub) {
			return true
		}
	}
	return false
}

// mountableFS reports whether an unmounted device carries a filesystem that
// udisks can mount without an unlock step. Swap, encrypted containers and
// kernel volume members are not offered as one-click mounts.
func mountableFS(item lsblkDevice) bool {
	switch item.FSType {
	case "", "swap", "crypto_LUKS", "linux_raid_member", "LVM2_member":
		return false
	}
	return true
}

func deviceID(uuid, serial string) string {
	if uuid == "" && serial == "" {
		return ""
	}
	return uuid + "/" + serial
}

// devicesFromTree turns lsblk's tree into a flat list. It is separate so the
// shape can be tested without depending on the machine's disks.
func devicesFromTree(parsed lsblkOutput) []Device {
	out := make([]Device, 0)
	var walk func(lsblkDevice, string, bool, bool)
	walk = func(item lsblkDevice, serial string, inheritedRemovable, systemDisk bool) {
		if item.Type != "disk" && item.Type != "part" {
			return
		}
		if item.Tran == "loop" || strings.HasPrefix(item.Name, "loop") || strings.HasPrefix(item.Name, "zram") {
			return
		}
		if !validDeviceName(item.Name) || bootPartition(item) {
			return
		}
		removable := inheritedRemovable || item.RM || item.Hotplug
		if item.Serial != "" {
			serial = item.Serial
		}
		points := deviceMountpoints(item)
		mounted := len(points) > 0
		visible := mounted || (mountableFS(item) && (removable || !systemDisk))
		if visible {
			mount := ""
			if mounted {
				mount = preferredMountpoint(points)
			}
			shown := item
			shown.Mountpoint = mount
			out = append(out, Device{
				Name: displayName(shown), Label: item.Label, Path: mount,
				Kind: deviceKind(shown), Size: item.Size, Free: item.FSAvail, Model: item.Model,
				Mount: mount, Device: "/dev/" + item.Name, ID: deviceID(item.UUID, serial),
				Mounted: mounted, Removable: removable,
				Unmountable: mounted && !hasSystemMount(item),
			})
		}
		for _, sub := range item.Children {
			walk(sub, serial, removable, systemDisk)
		}
	}
	for _, item := range parsed.BlockDevices {
		walk(item, "", false, hasSystemContent(item))
	}
	return out
}

// devicesFromJSON parses lsblk output and returns the flat device list.
func devicesFromJSON(data []byte) ([]Device, error) {
	var parsed lsblkOutput
	if err := json.Unmarshal(data, &parsed); err != nil {
		return nil, err
	}
	return devicesFromTree(parsed), nil
}

// loadLSBLK reads block devices with argv only. No shell, no network. A hung
// device must not hold a worker, so the command follows the request's
// cancellation and has its own deadline.
func loadLSBLK(ctx context.Context) (lsblkOutput, *APIError) {
	var parsed lsblkOutput
	info, err := os.Stat(lsblkBin)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o022 != 0 {
		return parsed, apiError(errDevices, msgDevices)
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, lsblkBin, "--json", "-o",
		"NAME,LABEL,TYPE,MOUNTPOINT,MOUNTPOINTS,MODEL,SIZE,FSAVAIL,TRAN,ROTA,RM,HOTPLUG,FSTYPE,PARTTYPE,UUID,SERIAL")
	output, err := command.Output()
	if err != nil {
		return parsed, apiError(errDevices, msgDevices)
	}
	if err := json.Unmarshal(output, &parsed); err != nil {
		return parsed, apiError(errDevices, msgDevices)
	}
	return parsed, nil
}

// listDevices returns mounted devices plus unmounted filesystems that can be
// mounted from the sidebar.
func listDevices(ctx context.Context) (DevicesResult, *APIError) {
	parsed, apiErr := loadLSBLK(ctx)
	if apiErr != nil {
		return DevicesResult{}, apiErr
	}
	return DevicesResult{Devices: devicesFromTree(parsed)}, nil
}
