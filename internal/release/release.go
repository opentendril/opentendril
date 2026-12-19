// Package release observes stable OpenTendril releases and verifies the
// release-shaped artifacts used by the native upgrade paths.
package release

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	LatestReleaseURL = "https://api.github.com/repos/opentendril/opentendril/releases/latest"
	ReleaseRoot      = "https://github.com/opentendril/opentendril/releases/download"
	RefreshInterval  = 24 * time.Hour
	RetryInterval    = time.Hour
	maxMetadataBytes = 1 << 20
	maxAssetBytes    = 256 << 20
	maxExecutable    = 128 << 20
)

var stableVersion = regexp.MustCompile(`^v?(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

// Release identifies one immutable stable release selected from GitHub.
type Release struct {
	Tag     string `json:"tag"`
	Version string `json:"version"`
}

// Observation is read-only release availability suitable for private
// Botanist observation and MCP diagnostics.
type Observation struct {
	InstalledVersion    string    `json:"installedVersion"`
	AvailableVersion    string    `json:"availableVersion,omitempty"`
	State               string    `json:"state"`
	CheckedAt           time.Time `json:"checkedAt,omitempty"`
	LastSuccessfulCheck time.Time `json:"lastSuccessfulCheck,omitempty"`
	Diagnostic          string    `json:"diagnostic,omitempty"`
}

// Client performs bounded HTTPS release metadata and artifact requests. Its
// endpoints are fixed to the canonical OpenTendril release source.
type Client struct {
	httpClient *http.Client
	latestURL  string
	releaseURL string
}

func NewClient() *Client {
	return &Client{
		httpClient: &http.Client{
			Timeout: 20 * time.Second,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 5 || req.URL.Scheme != "https" {
					return errors.New("release redirect was not a bounded HTTPS redirect")
				}
				switch strings.ToLower(req.URL.Hostname()) {
				case "api.github.com", "github.com", "release-assets.githubusercontent.com", "objects.githubusercontent.com":
				default:
					return errors.New("release redirect left the canonical GitHub release hosts")
				}
				return nil
			},
		},
		latestURL:  LatestReleaseURL,
		releaseURL: ReleaseRoot,
	}
}

// Latest discovers and validates the latest stable release. The GitHub API
// latest endpoint excludes prereleases; the response is validated again here.
func (c *Client) Latest(ctx context.Context) (Release, error) {
	if c == nil || c.httpClient == nil || c.latestURL == "" {
		return Release{}, errors.New("release client is not configured")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.latestURL, nil)
	if err != nil {
		return Release{}, fmt.Errorf("create release request: %w", err)
	}
	request.Header.Set("Accept", "application/vnd.github+json")
	response, err := c.httpClient.Do(request)
	if err != nil {
		return Release{}, fmt.Errorf("discover stable release: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return Release{}, fmt.Errorf("discover stable release: GitHub returned HTTP %d", response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxMetadataBytes+1))
	if err != nil {
		return Release{}, fmt.Errorf("read release metadata: %w", err)
	}
	if len(body) > maxMetadataBytes {
		return Release{}, errors.New("release metadata exceeded the size limit")
	}
	var metadata struct {
		TagName    string `json:"tag_name"`
		Draft      bool   `json:"draft"`
		Prerelease bool   `json:"prerelease"`
	}
	if err := json.Unmarshal(body, &metadata); err != nil {
		return Release{}, fmt.Errorf("decode release metadata: %w", err)
	}
	if metadata.Draft || metadata.Prerelease {
		return Release{}, errors.New("latest release metadata is not a stable published release")
	}
	version, err := NormalizeVersion(metadata.TagName)
	if err != nil {
		return Release{}, fmt.Errorf("invalid stable release tag: %w", err)
	}
	return Release{Tag: "v" + version, Version: version}, nil
}

// DownloadAsset obtains one asset for the selected immutable tag. Tag and
// asset names are constrained before they are interpolated into the URL.
func (c *Client) DownloadAsset(ctx context.Context, tag, name string) ([]byte, error) {
	if c == nil || c.httpClient == nil || c.releaseURL == "" {
		return nil, errors.New("release client is not configured")
	}
	version, err := NormalizeVersion(tag)
	if err != nil {
		return nil, fmt.Errorf("invalid selected release tag: %w", err)
	}
	if name == "" || path.Base(name) != name || strings.ContainsAny(name, "/\\") {
		return nil, errors.New("invalid release asset name")
	}
	base, err := url.Parse(c.releaseURL)
	if err != nil || base.Scheme != "https" || base.Host != "github.com" {
		return nil, errors.New("release asset source is not the canonical HTTPS release host")
	}
	assetURL := strings.TrimRight(c.releaseURL, "/") + "/v" + version + "/" + url.PathEscape(name)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, assetURL, nil)
	if err != nil {
		return nil, fmt.Errorf("create release asset request: %w", err)
	}
	response, err := c.httpClient.Do(request)
	if err != nil {
		return nil, fmt.Errorf("download %s: %w", name, err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download %s: GitHub returned HTTP %d", name, response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxAssetBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", name, err)
	}
	if len(body) > maxAssetBytes {
		return nil, fmt.Errorf("release asset %s exceeded the size limit", name)
	}
	return body, nil
}

// NormalizeVersion accepts only numeric stable release versions.
func NormalizeVersion(value string) (string, error) {
	value = strings.TrimSpace(value)
	value = strings.TrimPrefix(value, "v")
	parts := stableVersion.FindStringSubmatch(value)
	if parts == nil {
		return "", fmt.Errorf("%q is not a numeric stable version", value)
	}
	for _, part := range parts[1:] {
		if _, err := strconv.ParseUint(part, 10, 64); err != nil {
			return "", fmt.Errorf("version component %q is out of range", part)
		}
	}
	return value, nil
}

// CompareVersions compares two numeric stable versions.
func CompareVersions(left, right string) (int, error) {
	left, err := NormalizeVersion(left)
	if err != nil {
		return 0, err
	}
	right, err = NormalizeVersion(right)
	if err != nil {
		return 0, err
	}
	leftParts := strings.Split(left, ".")
	rightParts := strings.Split(right, ".")
	for i := range leftParts {
		l, _ := strconv.ParseUint(leftParts[i], 10, 64)
		r, _ := strconv.ParseUint(rightParts[i], 10, 64)
		if l < r {
			return -1, nil
		}
		if l > r {
			return 1, nil
		}
	}
	return 0, nil
}

// VerifyChecksum checks exactly one expected checksum entry and compares the
// SHA-256 digest in constant time.
func VerifyChecksum(checksumFile, name string, artifact []byte) error {
	if path.Base(name) != name || name == "" {
		return errors.New("invalid checksum asset name")
	}
	found := ""
	for _, line := range strings.Split(string(checksumFile), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 || fields[1] != name {
			continue
		}
		if len(fields[0]) != sha256.Size*2 {
			return fmt.Errorf("checksum entry for %s is malformed", name)
		}
		if _, err := hex.DecodeString(fields[0]); err != nil {
			return fmt.Errorf("checksum entry for %s is malformed", name)
		}
		if found != "" {
			return fmt.Errorf("checksum file contains duplicate entries for %s", name)
		}
		found = strings.ToLower(fields[0])
	}
	if found == "" {
		return fmt.Errorf("checksum file has no entry for %s", name)
	}
	digest := sha256.Sum256(artifact)
	if subtle.ConstantTimeCompare([]byte(found), []byte(hex.EncodeToString(digest[:]))) != 1 {
		return fmt.Errorf("SHA-256 verification failed for %s", name)
	}
	return nil
}

// ExtractExecutable extracts one regular executable from a release tar.gz
// payload. It rejects duplicate names, links and path aliases.
func ExtractExecutable(archiveBytes []byte, name string) ([]byte, error) {
	if name == "" || path.Base(name) != name || strings.ContainsAny(name, "/\\") {
		return nil, errors.New("invalid executable member name")
	}
	reader, err := gzip.NewReader(bytes.NewReader(archiveBytes))
	if err != nil {
		return nil, fmt.Errorf("open release archive: %w", err)
	}
	defer reader.Close()
	tarReader := tar.NewReader(reader)
	var found []byte
	seen := make(map[string]struct{})
	var total int64
	for {
		header, err := tarReader.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("read release archive: %w", err)
		}
		clean := path.Clean(header.Name)
		if clean != header.Name || strings.HasPrefix(clean, "../") || strings.HasPrefix(clean, "/") {
			return nil, fmt.Errorf("release archive contains unsafe path %q", header.Name)
		}
		if _, duplicate := seen[clean]; duplicate {
			return nil, fmt.Errorf("release archive contains duplicate member %q", clean)
		}
		seen[clean] = struct{}{}
		if clean != path.Base(clean) || (header.Typeflag != tar.TypeReg && header.Typeflag != tar.TypeRegA) {
			return nil, fmt.Errorf("release archive contains unsupported member %q", clean)
		}
		if header.Size < 0 || header.Size > maxExecutable {
			return nil, fmt.Errorf("release archive member %s has an invalid size", clean)
		}
		total += header.Size
		if total > 2*maxExecutable {
			return nil, errors.New("release archive exceeds the uncompressed size limit")
		}
		if header.Name != name {
			continue
		}
		if header.Size <= 0 || header.Size > maxExecutable {
			return nil, fmt.Errorf("release archive member %s has an invalid size", name)
		}
		found, err = io.ReadAll(io.LimitReader(tarReader, maxExecutable+1))
		if err != nil {
			return nil, fmt.Errorf("read release archive member %s: %w", name, err)
		}
		if int64(len(found)) != header.Size || len(found) > maxExecutable {
			return nil, fmt.Errorf("release archive member %s has an invalid size", name)
		}
	}
	if found == nil {
		return nil, fmt.Errorf("release archive has no %s member", name)
	}
	return found, nil
}
