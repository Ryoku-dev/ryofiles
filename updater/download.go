// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
)

// newRequest builds one GET and applies the release host gate to the initial
// address. Redirects are checked by the client's CheckRedirect.
func newRequest(ctx context.Context, address, accept string) (*http.Request, error) {
	parsed, err := url.Parse(address)
	if err != nil {
		return nil, err
	}
	if !assetURLAllowed(parsed) {
		return nil, fmt.Errorf("address %s is not an allowed release host", parsed.Host)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", "ryofiles-updater")
	if accept != "" {
		request.Header.Set("Accept", accept)
	}
	return request, nil
}

// getBounded reads a small answer with a hard cap. The status is returned so
// the caller can treat GitHub's 404 as "no release yet" and not as a fault.
func getBounded(ctx context.Context, client *http.Client, address string, limit int64, accept string) ([]byte, int, error) {
	request, err := newRequest(ctx, address, accept)
	if err != nil {
		return nil, 0, err
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, 0, err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err != nil {
		return nil, response.StatusCode, err
	}
	if int64(len(body)) > limit {
		return nil, response.StatusCode, errors.New("answer is too large")
	}
	return body, response.StatusCode, nil
}

// downloadToFile streams one asset to disk under a byte cap. The file is
// private until it is verified, so a partial download is never executable.
func downloadToFile(ctx context.Context, address, target string, limit int64) (int64, error) {
	request, err := newRequest(ctx, address, "application/octet-stream")
	if err != nil {
		return 0, err
	}
	response, err := assetClient.Do(request)
	if err != nil {
		return 0, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("download answered %d", response.StatusCode)
	}
	if response.ContentLength > limit {
		return 0, errors.New("download is too large")
	}
	file, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return 0, err
	}
	written, copyErr := io.Copy(file, io.LimitReader(response.Body, limit+1))
	closeErr := file.Close()
	if copyErr != nil {
		os.Remove(target)
		return 0, copyErr
	}
	if closeErr != nil {
		os.Remove(target)
		return 0, closeErr
	}
	if written > limit {
		os.Remove(target)
		return 0, errors.New("download is too large")
	}
	return written, nil
}

func fileSHA256(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

// parseChecksum reads the one-line `sha256sum` format: the digest, then an
// optional file name. The name is checked when present so a checksum cannot
// be paired with the wrong asset.
func parseChecksum(body []byte) (digest, name string, err error) {
	fields := strings.Fields(string(body))
	if len(fields) == 0 {
		return "", "", errors.New("checksum file is empty")
	}
	digest = strings.ToLower(fields[0])
	if len(digest) != 64 {
		return "", "", errors.New("checksum is not a SHA-256")
	}
	if _, err := hex.DecodeString(digest); err != nil {
		return "", "", errors.New("checksum is not hex")
	}
	if len(fields) > 1 {
		name = strings.TrimPrefix(fields[1], "*")
	}
	return digest, name, nil
}
