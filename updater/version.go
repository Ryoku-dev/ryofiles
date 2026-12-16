// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"strconv"
	"strings"
)

// semver is the plain MAJOR.MINOR.PATCH version VERSION holds and a release
// tag must name. Anything else is refused rather than guessed at, so a stray
// tag can never be read as an old or new version by accident.
type semver struct {
	major, minor, patch int
}

func parseVersion(text string) (semver, bool) {
	parts := strings.Split(text, ".")
	if len(parts) != 3 {
		return semver{}, false
	}
	values := make([]int, 3)
	for index, part := range parts {
		if part == "" || len(part) > 9 {
			return semver{}, false
		}
		for _, r := range part {
			if r < '0' || r > '9' {
				return semver{}, false
			}
		}
		value, err := strconv.Atoi(part)
		if err != nil {
			return semver{}, false
		}
		values[index] = value
	}
	return semver{major: values[0], minor: values[1], patch: values[2]}, true
}

func (v semver) newerThan(other semver) bool {
	if v.major != other.major {
		return v.major > other.major
	}
	if v.minor != other.minor {
		return v.minor > other.minor
	}
	return v.patch > other.patch
}

func (v semver) String() string {
	return strconv.Itoa(v.major) + "." + strconv.Itoa(v.minor) + "." + strconv.Itoa(v.patch)
}

// versionFromTag accepts only vMAJOR.MINOR.PATCH tags.
func versionFromTag(tag string) (string, bool) {
	if !strings.HasPrefix(tag, "v") {
		return "", false
	}
	text := strings.TrimPrefix(tag, "v")
	if _, ok := parseVersion(text); !ok {
		return "", false
	}
	return text, true
}
