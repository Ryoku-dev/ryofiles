// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"time"
)

// blockDeviceNode is one parsed row with the information mount and eject need
// beyond the sidebar shape: the parent drive and whether the drive is
// removable.
type blockDeviceNode struct {
	name       string
	device     string
	driveName  string
	typeName   string
	fsType     string
	mountpoint string
	removable  bool
	system     bool
}

// deviceNodeName validates a /dev node path and returns the kernel name.
func deviceNodeName(device string) (string, bool) {
	if !strings.HasPrefix(device, "/dev/") {
		return "", false
	}
	name := strings.TrimPrefix(device, "/dev/")
	if !validDeviceName(name) {
		return "", false
	}
	return name, true
}

// blockDeviceNodes flattens the lsblk tree with the same skip rules as the
// sidebar listing, keeping the parent drive name and removable flag.
func blockDeviceNodes(parsed lsblkOutput) []blockDeviceNode {
	var out []blockDeviceNode
	var walk func(lsblkDevice, string, bool)
	walk = func(item lsblkDevice, driveName string, inheritedRemovable bool) {
		if item.Type != "disk" && item.Type != "part" {
			return
		}
		if item.Tran == "loop" || strings.HasPrefix(item.Name, "loop") || strings.HasPrefix(item.Name, "zram") {
			return
		}
		if !validDeviceName(item.Name) {
			return
		}
		removable := inheritedRemovable || item.RM || item.Hotplug
		if item.Type == "disk" || driveName == "" {
			driveName = item.Name
		}
		mount := itemMountpoint(item)
		out = append(out, blockDeviceNode{
			name: item.Name, device: "/dev/" + item.Name, driveName: driveName,
			typeName: item.Type, fsType: item.FSType, mountpoint: mount,
			removable: removable, system: hasSystemMount(item),
		})
		for _, sub := range item.Children {
			walk(sub, driveName, removable)
		}
	}
	for _, item := range parsed.BlockDevices {
		walk(item, "", false)
	}
	return out
}

func itemMountpoint(item lsblkDevice) string {
	return preferredMountpoint(deviceMountpoints(item))
}

// listedDevice reports whether the node is in the sidebar device list. Mount
// and eject act only on devices the user can see, never hidden system or
// boot partitions.
func listedDevice(parsed lsblkOutput, name string) (Device, bool) {
	for _, device := range devicesFromTree(parsed) {
		if device.Device == "/dev/"+name {
			return device, true
		}
	}
	return Device{}, false
}

// sameDevice reports whether the /dev name still belongs to the device the
// window showed. Without an id, as from an older window, the name has to do.
func sameDevice(parsed lsblkOutput, name, id string) bool {
	device, _ := listedDevice(parsed, name)
	return id == "" || device.ID == id
}

// stillThere looks again, for what took so long that a stick could be swapped.
func stillThere(ctx context.Context, name, id string) bool {
	if id == "" {
		return true
	}
	parsed, apiErr := loadLSBLK(ctx)
	return apiErr == nil && sameDevice(parsed, name, id)
}

func findBlockNode(nodes []blockDeviceNode, name string) (blockDeviceNode, bool) {
	for _, node := range nodes {
		if node.name == name {
			return node, true
		}
	}
	return blockDeviceNode{}, false
}

func (node blockDeviceNode) mountable() bool {
	if node.mountpoint != "" {
		return false
	}
	if node.typeName != "disk" && node.typeName != "part" {
		return false
	}
	switch node.fsType {
	case "", "swap", "crypto_LUKS", "linux_raid_member", "LVM2_member":
		return false
	}
	return true
}

// runUdisksctl invokes the pinned helper with a fixed argv array. It never
// runs through a shell, and the helper is checked like lsblk before use.
func runUdisksctl(ctx context.Context, args ...string) error {
	info, err := os.Stat(udisksctlBin)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o022 != 0 {
		return errors.New("udisksctl unavailable")
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, udisksctlBin, args...)
	command.Stdin = nil
	return command.Run()
}

// mountDevice mounts one unmounted block device through udisks and returns
// the refreshed device list plus the new mount point when lsblk reports it.
func mountDevice(ctx context.Context, device, id string) (DeviceActionResult, *APIError) {
	name, ok := deviceNodeName(device)
	if !ok {
		return DeviceActionResult{}, apiError(errBadPath, msgBadPath)
	}
	parsed, apiErr := loadLSBLK(ctx)
	if apiErr != nil {
		return DeviceActionResult{}, apiErr
	}
	if !sameDevice(parsed, name, id) {
		return DeviceActionResult{}, apiError(errDeviceNotFound, msgDeviceNotFound)
	}
	nodes := blockDeviceNodes(parsed)
	node, found := findBlockNode(nodes, name)
	if !found {
		return DeviceActionResult{}, apiError(errDeviceNotFound, msgDeviceNotFound)
	}
	if node.mountpoint != "" {
		if _, ok := listedDevice(parsed, name); !ok {
			return DeviceActionResult{}, apiError(errDeviceSystem, msgDeviceSystem)
		}
		return DeviceActionResult{Path: node.mountpoint, Devices: devicesFromTree(parsed)}, nil
	}
	if !node.mountable() {
		return DeviceActionResult{}, apiError(errDeviceNotMountable, msgDeviceNotMountable)
	}
	if _, ok := listedDevice(parsed, name); !ok {
		return DeviceActionResult{}, apiError(errDeviceSystem, msgDeviceSystem)
	}
	if err := runUdisksctl(ctx, "mount", "--block-device", node.device, "--no-user-interaction"); err != nil {
		return DeviceActionResult{}, apiError(errDeviceMount, msgDeviceMountFailed)
	}
	after, apiErr := loadLSBLK(ctx)
	if apiErr != nil {
		// The mount already happened; keep the last honest device list and
		// report success rather than falsely saying the mount failed.
		return DeviceActionResult{Devices: devicesFromTree(parsed)}, nil
	}
	path := ""
	for _, candidate := range blockDeviceNodes(after) {
		if candidate.name == name && candidate.mountpoint != "" {
			path = candidate.mountpoint
			break
		}
	}
	return DeviceActionResult{Path: path, Devices: devicesFromTree(after)}, nil
}

// unmountDevice unmounts one listed, user-mounted filesystem through udisks.
// System partitions are refused so the installed system cannot be detached.
func unmountDevice(ctx context.Context, device, id string) (DeviceActionResult, *APIError) {
	name, ok := deviceNodeName(device)
	if !ok {
		return DeviceActionResult{}, apiError(errBadPath, msgBadPath)
	}
	parsed, apiErr := loadLSBLK(ctx)
	if apiErr != nil {
		return DeviceActionResult{}, apiErr
	}
	if !sameDevice(parsed, name, id) {
		return DeviceActionResult{}, apiError(errDeviceNotFound, msgDeviceNotFound)
	}
	nodes := blockDeviceNodes(parsed)
	node, found := findBlockNode(nodes, name)
	if !found {
		return DeviceActionResult{}, apiError(errDeviceNotFound, msgDeviceNotFound)
	}
	if _, ok := listedDevice(parsed, name); !ok {
		return DeviceActionResult{}, apiError(errDeviceSystem, msgDeviceSystem)
	}
	if node.mountpoint == "" {
		return DeviceActionResult{}, apiError(errDeviceNotMounted, msgDeviceNotMounted)
	}
	if node.system {
		return DeviceActionResult{}, apiError(errDeviceSystemMount, msgDeviceSystemMount)
	}
	if err := runUdisksctl(ctx, "unmount", "--block-device", node.device, "--no-user-interaction"); err != nil {
		return DeviceActionResult{}, apiError(errDeviceUnmount, msgDeviceUnmountFailed)
	}
	after, apiErr := loadLSBLK(ctx)
	if apiErr != nil {
		return DeviceActionResult{Devices: devicesFromTree(parsed)}, nil
	}
	return DeviceActionResult{Devices: devicesFromTree(after)}, nil
}

// ejectDevice unmounts every mounted filesystem on a removable drive and
// powers it off through udisks. Non-removable drives are refused so an
// internal disk can never be powered off by this command.
func ejectDevice(ctx context.Context, device, id string) (DeviceActionResult, *APIError) {
	name, ok := deviceNodeName(device)
	if !ok {
		return DeviceActionResult{}, apiError(errBadPath, msgBadPath)
	}
	parsed, apiErr := loadLSBLK(ctx)
	if apiErr != nil {
		return DeviceActionResult{}, apiErr
	}
	if !sameDevice(parsed, name, id) {
		return DeviceActionResult{}, apiError(errDeviceNotFound, msgDeviceNotFound)
	}
	nodes := blockDeviceNodes(parsed)
	node, found := findBlockNode(nodes, name)
	if !found {
		return DeviceActionResult{}, apiError(errDeviceNotFound, msgDeviceNotFound)
	}
	if _, ok := listedDevice(parsed, name); !ok {
		return DeviceActionResult{}, apiError(errDeviceSystem, msgDeviceSystem)
	}
	driveName := node.driveName
	if driveName == "" {
		driveName = node.name
	}
	drive, ok := findBlockNode(nodes, driveName)
	if !ok || !drive.removable {
		return DeviceActionResult{}, apiError(errDeviceNotRemovable, msgDeviceNotRemovable)
	}
	for _, mounted := range nodes {
		// checked before anything is unmounted: a hotplug disk can hold the system
		if (mounted.driveName == driveName || mounted.name == driveName) && mounted.mountpoint == "/" {
			return DeviceActionResult{}, apiError(errDeviceSystemMount, msgDeviceSystemMount)
		}
	}
	for _, mounted := range nodes {
		if mounted.driveName != driveName && mounted.name != driveName {
			continue
		}
		if mounted.mountpoint == "" {
			continue
		}
		if err := runUdisksctl(ctx, "unmount", "--block-device", mounted.device, "--no-user-interaction"); err != nil {
			return DeviceActionResult{}, apiError(errDeviceEject, msgDeviceEjectFailed)
		}
		if !stillThere(ctx, name, id) {
			return DeviceActionResult{}, apiError(errDeviceNotFound, msgDeviceNotFound)
		}
	}
	driveDevice := "/dev/" + driveName
	if _, ok := deviceNodeName(driveDevice); !ok {
		return DeviceActionResult{}, apiError(errDeviceEject, msgDeviceEjectFailed)
	}
	if err := runUdisksctl(ctx, "power-off", "--block-device", driveDevice, "--no-user-interaction"); err != nil {
		return DeviceActionResult{}, apiError(errDeviceEject, msgDeviceEjectFailed)
	}
	after, apiErr := loadLSBLK(ctx)
	if apiErr != nil {
		return DeviceActionResult{Devices: devicesFromTree(parsed)}, nil
	}
	return DeviceActionResult{Devices: devicesFromTree(after)}, nil
}
