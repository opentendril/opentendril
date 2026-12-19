package release

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestCompareVersionsNumericAndRejectsDevelopment(t *testing.T) {
	cases := []struct {
		left, right string
		want        int
	}{
		{"v0.10.0", "0.9.99", 1},
		{"1.0.0", "1.0.0", 0},
		{"0.5.4", "0.5.5", -1},
	}
	for _, test := range cases {
		got, err := CompareVersions(test.left, test.right)
		if err != nil || got != test.want {
			t.Errorf("CompareVersions(%q, %q) = %d, %v; want %d", test.left, test.right, got, err, test.want)
		}
	}
	for _, value := range []string{"dev", "0.5.5+dev", "v0.5.5-rc.1", "01.2.3", "1.2"} {
		if _, err := NormalizeVersion(value); err == nil {
			t.Errorf("NormalizeVersion(%q) unexpectedly accepted a non-stable version", value)
		}
	}
}

func TestLatestValidatesPublishedStableMetadata(t *testing.T) {
	cases := []struct {
		name string
		body string
		want string
		bad  bool
	}{
		{name: "stable", body: `{"tag_name":"v0.5.6","draft":false,"prerelease":false}`, want: "0.5.6"},
		{name: "prerelease", body: `{"tag_name":"v0.5.6-rc.1","prerelease":true}`, bad: true},
		{name: "draft", body: `{"tag_name":"v0.5.6","draft":true}`, bad: true},
		{name: "malformed tag", body: `{"tag_name":"v0.5.6-rc.1"}`, bad: true},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != "/latest" {
					t.Errorf("request = %s %s", r.Method, r.URL.Path)
				}
				io.WriteString(w, test.body)
			}))
			defer server.Close()
			client := NewClient()
			client.httpClient = server.Client()
			client.latestURL = server.URL + "/latest"
			releaseInfo, err := client.Latest(context.Background())
			if test.bad {
				if err == nil {
					t.Fatalf("Latest() = %+v, want rejection", releaseInfo)
				}
				return
			}
			if err != nil || releaseInfo.Version != test.want || releaseInfo.Tag != "v"+test.want {
				t.Fatalf("Latest() = %+v, %v", releaseInfo, err)
			}
		})
	}
}

func TestLatestRejectsRedirectOutsideCanonicalGitHubHosts(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://example.invalid/latest", http.StatusFound)
	}))
	defer server.Close()

	client := NewClient()
	client.latestURL = server.URL + "/latest"
	if _, err := client.Latest(context.Background()); err == nil || !strings.Contains(err.Error(), "canonical GitHub release hosts") {
		t.Fatalf("Latest accepted a redirect outside canonical GitHub hosts: %v", err)
	}
}

func TestVerifyChecksumRejectsMissingDuplicateAndTamperedData(t *testing.T) {
	artifact := []byte("verified release-shaped bytes")
	digest := sha256.Sum256(artifact)
	line := fmt.Sprintf("%s  opentendril-linux-amd64.tar.gz", hex.EncodeToString(digest[:]))
	if err := VerifyChecksum(line+"\n", "opentendril-linux-amd64.tar.gz", artifact); err != nil {
		t.Fatalf("valid checksum rejected: %v", err)
	}
	for name, checksums := range map[string]string{
		"missing":   line + "\n",
		"duplicate": strings.ReplaceAll(line, "opentendril-linux-amd64.tar.gz", "install.sh") + "\n" + strings.ReplaceAll(line, "opentendril-linux-amd64.tar.gz", "install.sh") + "\n",
		"malformed": "not-a-checksum  install.sh\n",
	} {
		t.Run(name, func(t *testing.T) {
			if err := VerifyChecksum(checksums, "install.sh", artifact); err == nil {
				t.Fatal("VerifyChecksum unexpectedly accepted invalid input")
			}
		})
	}
	if err := VerifyChecksum(line, "opentendril-linux-amd64.tar.gz", []byte("tampered")); err == nil {
		t.Fatal("VerifyChecksum accepted tampered artifact")
	}
}

func TestExtractExecutableRejectsUnsafeMembers(t *testing.T) {
	good := archiveWithMembers(t, map[string]tarEntry{
		"tendril-mcp": {kind: tar.TypeReg, body: []byte("binary")},
		"tendril":     {kind: tar.TypeReg, body: []byte("other")},
	})
	got, err := ExtractExecutable(good, "tendril-mcp")
	if err != nil || string(got) != "binary" {
		t.Fatalf("ExtractExecutable = %q, %v", got, err)
	}
	for name, archive := range map[string][]byte{
		"missing":   archiveWithMembers(t, map[string]tarEntry{"tendril": {kind: tar.TypeReg, body: []byte("x")}}),
		"symlink":   archiveWithMembers(t, map[string]tarEntry{"tendril-mcp": {kind: tar.TypeSymlink, body: []byte("tendril")}}),
		"traversal": archiveWithMembers(t, map[string]tarEntry{"../tendril-mcp": {kind: tar.TypeReg, body: []byte("x")}}),
		"duplicate": archiveWithMembers(t, map[string]tarEntry{"tendril-mcp": {kind: tar.TypeReg, body: []byte("x")}}, "tendril-mcp"),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := ExtractExecutable(archive, "tendril-mcp"); err == nil {
				t.Fatal("ExtractExecutable unexpectedly accepted unsafe archive")
			}
		})
	}
}

type tarEntry struct {
	kind byte
	body []byte
}

func archiveWithMembers(t *testing.T, entries map[string]tarEntry, duplicate ...string) []byte {
	t.Helper()
	var output bytes.Buffer
	zipper := gzip.NewWriter(&output)
	writer := tar.NewWriter(zipper)
	write := func(name string, entry tarEntry) {
		t.Helper()
		header := &tar.Header{Name: name, Mode: 0o755, Size: int64(len(entry.body)), Typeflag: entry.kind}
		if entry.kind == tar.TypeSymlink {
			header.Size = 0
			header.Linkname = string(entry.body)
		}
		if err := writer.WriteHeader(header); err != nil {
			t.Fatal(err)
		}
		if entry.kind == tar.TypeReg && len(entry.body) > 0 {
			if _, err := writer.Write(entry.body); err != nil {
				t.Fatal(err)
			}
		}
	}
	for name, entry := range entries {
		write(name, entry)
	}
	for _, name := range duplicate {
		write(name, tarEntry{kind: tar.TypeReg, body: []byte("duplicate")})
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zipper.Close(); err != nil {
		t.Fatal(err)
	}
	return output.Bytes()
}

func TestObserverRecordsNonBlockingFailureStates(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()
	client := NewClient()
	client.httpClient = server.Client()
	client.latestURL = server.URL
	now := time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC)
	observer := NewObserver("0.5.5", client)
	observer.now = func() time.Time { return now }
	if err := observer.Refresh(context.Background()); err == nil {
		t.Fatal("Refresh unexpectedly succeeded")
	}
	state := observer.Snapshot()
	if state.State != "unavailable" || state.InstalledVersion != "0.5.5" || state.CheckedAt != now {
		t.Fatalf("initial failure state = %+v", state)
	}
	if RefreshDue(state, now.Add(RetryInterval-time.Second)) || !RefreshDue(state, now.Add(RetryInterval)) {
		t.Fatalf("failed-check retry deadline was not bounded: %+v", state)
	}

	client.latestURL = ""
	observer.state.LastSuccessfulCheck = now.Add(-48 * time.Hour)
	observer.state.AvailableVersion = "0.5.6"
	observer.state.State = "available"
	if err := observer.Refresh(context.Background()); err == nil {
		t.Fatal("second Refresh unexpectedly succeeded")
	}
	state = observer.Snapshot()
	if state.State != "stale" || state.AvailableVersion != "0.5.6" || state.LastSuccessfulCheck != now.Add(-48*time.Hour) {
		t.Fatalf("stale observation was not retained: %+v", state)
	}
}

func TestObserverSkipsDiscoveryForFreshCachedMCPState(t *testing.T) {
	var requests atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		io.WriteString(w, `{"tag_name":"v0.5.6","draft":false,"prerelease":false}`)
	}))
	defer server.Close()
	client := NewClient()
	client.httpClient = server.Client()
	client.latestURL = server.URL
	checkedAt := time.Now().UTC().Add(-time.Hour)
	snapshot := Observation{
		InstalledVersion:    "0.5.4",
		AvailableVersion:    "0.5.5",
		State:               "available",
		CheckedAt:           checkedAt,
		LastSuccessfulCheck: checkedAt,
	}
	observer := NewObserverWithSnapshot("0.5.4", client, snapshot)
	ctx, cancel := context.WithCancel(context.Background())
	callback := make(chan struct{}, 1)
	observer.StartWithCallback(ctx, func(Observation) { callback <- struct{}{} })
	select {
	case <-callback:
	case <-time.After(time.Second):
		cancel()
		t.Fatal("cached observation callback did not run")
	}
	cancel()
	if got := requests.Load(); got != 0 {
		t.Fatalf("fresh cached observation triggered %d release requests, want none", got)
	}
}

func TestObserverReportsCurrentOrAvailable(t *testing.T) {
	for _, test := range []struct {
		installed string
		state     string
	}{
		{"0.5.6", "current"},
		{"0.5.4", "available"},
		{"0.5.6+dev", "available"},
	} {
		t.Run(test.installed, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				io.WriteString(w, `{"tag_name":"v0.5.6","draft":false,"prerelease":false}`)
			}))
			defer server.Close()
			client := NewClient()
			client.httpClient = server.Client()
			client.latestURL = server.URL
			observer := NewObserver(test.installed, client)
			if err := observer.Refresh(context.Background()); err != nil {
				t.Fatal(err)
			}
			if got := observer.Snapshot().State; got != test.state {
				t.Fatalf("state = %q, want %q", got, test.state)
			}
		})
	}
}

func TestChecksumRequiresExactNameAndVersionParserRejectsInjection(t *testing.T) {
	if err := VerifyChecksum("aa  ../install.sh", "install.sh", []byte("x")); err == nil {
		t.Fatal("unsafe checksum filename accepted")
	}
	client := NewClient()
	for _, value := range []string{"../1.2.3", "1.2.3/../../x", "v1.2.3\n"} {
		if _, err := client.DownloadAsset(context.Background(), value, "install.sh"); err == nil {
			t.Errorf("DownloadAsset accepted tag %q", value)
		}
	}
}

func TestDiagnosticIsBounded(t *testing.T) {
	if got := trimDiagnostic(strings.Repeat("x", 500)); len(got) != 240 {
		t.Fatalf("diagnostic length = %d, want 240", len(got))
	}
}
