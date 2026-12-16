// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"runtime"
	"strings"
	"time"
)

const (
	apiTimeout      = 20 * time.Second
	downloadTimeout = 5 * time.Minute

	apiMaxBytes      = 1 << 20
	checksumMaxBytes = 8 << 10
	archiveMaxBytes  = 256 << 20
)

// releaseURLAllowed is the transport gate for the API and every asset. An
// update executes what it downloads, so only TLS to GitHub's own release
// hosts is accepted and any redirect elsewhere is refused outright.
func releaseURLAllowed(u *url.URL) bool {
	if u.Scheme != "https" {
		return false
	}
	if u.Port() != "" && u.Port() != "443" {
		return false
	}
	switch u.Hostname() {
	case "api.github.com", "github.com", "objects.githubusercontent.com", "release-assets.githubusercontent.com":
		return true
	}
	return false
}

func allowedRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 5 {
		return fmt.Errorf("too many redirects")
	}
	if !assetURLAllowed(req.URL) {
		return fmt.Errorf("redirect to %s refused", req.URL.Host)
	}
	return nil
}

// The two clients differ only in deadline. Vars so the tests can point them
// at a local fixture; production code never reassigns them.
var (
	apiClient       = &http.Client{Timeout: apiTimeout, CheckRedirect: allowedRedirect}
	assetClient     = &http.Client{Timeout: downloadTimeout, CheckRedirect: allowedRedirect}
	assetURLAllowed = releaseURLAllowed
)

// releaseAsset is one file attached to a release.
type releaseAsset struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
	URL  string `json:"browser_download_url"`
}

// releaseInfo is the part of GitHub's answer the updater reads.
type releaseInfo struct {
	Tag        string         `json:"tag_name"`
	Draft      bool           `json:"draft"`
	Prerelease bool           `json:"prerelease"`
	Assets     []releaseAsset `json:"assets"`
}

// updateInfo is one inspected release against the installed tree.
type updateInfo struct {
	root    string
	current string
	remote  string
	asset   releaseAsset
	sum     releaseAsset
}

func (info *updateInfo) pending() bool {
	return info.remote != info.current
}

func platformName() string {
	switch runtime.GOARCH {
	case "amd64":
		return "x86_64"
	case "arm64":
		return "aarch64"
	}
	return runtime.GOARCH
}

func tarballName(version string) string {
	return "ryofiles-" + version + "-" + platformName() + ".tar.gz"
}

// fetchLatest asks for the newest published release. GitHub's /releases/latest
// hides pre-releases, and every 0.x release is a pre-release, so the list is
// read and the highest plain version wins. Drafts never count; a tag that is
// not vMAJOR.MINOR.PATCH is skipped rather than guessed at. A 404 or an empty
// list means the project has no release yet, which is "nothing to do", not a
// failure.
func fetchLatest(ctx context.Context) (*releaseInfo, bool, error) {
	address := strings.TrimRight(releaseAPI, "/") + "/releases?per_page=100"
	body, status, err := getBounded(ctx, apiClient, address, apiMaxBytes, "application/vnd.github+json")
	if err != nil {
		return nil, false, err
	}
	if status == http.StatusNotFound {
		return nil, true, nil
	}
	if status != http.StatusOK {
		return nil, false, fmt.Errorf("release API answered %d", status)
	}
	var releases []releaseInfo
	if err := json.Unmarshal(body, &releases); err != nil {
		return nil, false, fmt.Errorf("release answer is not JSON: %w", err)
	}
	var newest *releaseInfo
	var newestVersion semver
	for index := range releases {
		release := &releases[index]
		if release.Draft {
			continue
		}
		text, ok := versionFromTag(release.Tag)
		if !ok {
			continue
		}
		version, ok := parseVersion(text)
		if !ok {
			continue
		}
		if newest == nil || version.newerThan(newestVersion) {
			newest = release
			newestVersion = version
		}
	}
	if newest == nil {
		return nil, true, nil
	}
	return newest, false, nil
}

func findAsset(release *releaseInfo, name string) (releaseAsset, bool) {
	for _, asset := range release.Assets {
		if asset.Name == name {
			return asset, true
		}
	}
	return releaseAsset{}, false
}
