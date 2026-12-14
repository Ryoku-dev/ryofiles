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

// Device is one disk or partition for the sidebar. Path is where the user can
// navigate: the mount point when there is one, otherwise the device node.
type Device struct {
	Name   string `json:"name"`
	Label  string `json:"label"`
	Path   string `json:"path"`
	Kind   string `json:"kind"`
	Size   string `json:"size"`
	Model  string `json:"model"`
	Mount  string `json:"mount,omitempty"`
	Device string `json:"device"`
}

// DevicesResult is the reply to a devices request.
type DevicesResult struct {
	Devices []Device `json:"devices"`
}

type lsblkDevice struct {
	Name       string        `json:"name"`
	Label      string        `json:"label"`
	Type       string        `json:"type"`
	Mountpoint string        `json:"mountpoint"`
	Model      string        `json:"model"`
	Size       string        `json:"size"`
	Tran       string        `json:"tran"`
	Rota       bool          `json:"rota"`
	Children   []lsblkDevice `json:"children"`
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
	if item.Type == "part" && item.Mountpoint != "" {
		return "partition"
	}
	if item.Tran == "nvme" || !item.Rota {
		return "ssd"
	}
	return "hdd"
}

// devicesFromJSON turns lsblk's tree into a flat list. It is separate so the
// shape can be tested without depending on the machine's disks.
func devicesFromJSON(data []byte) ([]Device, error) {
	var parsed lsblkOutput
	if err := json.Unmarshal(data, &parsed); err != nil {
		return nil, err
	}
	var out []Device
	var walk func(lsblkDevice)
	walk = func(item lsblkDevice) {
		if item.Type != "disk" && item.Type != "part" {
			return
		}
		if item.Tran == "loop" || strings.HasPrefix(item.Name, "loop") || strings.HasPrefix(item.Name, "zram") {
			return
		}
		if !validDeviceName(item.Name) {
			return
		}
		// Only a mounted path can be browsed. A raw device node is not a
		// directory, so an unmounted device has no row to offer: the frontend
		// rejects a reply containing a device it cannot navigate to.
		path := ""
		if item.Mountpoint != "" && item.Mountpoint != "[SWAP]" {
			path = item.Mountpoint
		}
		if path != "" {
			name := displayName(item)
			out = append(out, Device{
				Name: name, Label: item.Label, Path: path, Kind: deviceKind(item),
				Size: item.Size, Model: item.Model, Mount: item.Mountpoint,
				Device: "/dev/" + item.Name,
			})
		}
		for _, sub := range item.Children {
			walk(sub)
		}
	}
	for _, item := range parsed.BlockDevices {
		walk(item)
	}
	return out, nil
}

// listDevices reads block devices with argv only. No shell, no network. A
// hung device must not hold a worker, so the command follows the request's
// cancellation and has its own deadline.
func listDevices(ctx context.Context) (DevicesResult, *APIError) {
	info, err := os.Stat(lsblkBin)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o022 != 0 {
		return DevicesResult{}, apiError(errDevices, msgDevices)
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, lsblkBin, "--json", "-o", "NAME,LABEL,TYPE,MOUNTPOINT,MODEL,SIZE,TRAN,ROTA")
	output, err := command.Output()
	if err != nil {
		return DevicesResult{}, apiError(errDevices, msgDevices)
	}
	devices, err := devicesFromJSON(output)
	if err != nil {
		return DevicesResult{}, apiError(errDevices, msgDevices)
	}
	return DevicesResult{Devices: devices}, nil
}
