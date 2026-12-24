package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/opentendril/opentendril/internal/buildinfo"
	"github.com/opentendril/opentendril/internal/pollinatorconfig"
	"github.com/opentendril/opentendril/internal/release"
)

func TestMCPUpgradeInstallAndRecovery(t *testing.T) {
	directory := t.TempDir()
	if err := os.Chmod(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(directory, "tendril-mcp")
	staged := filepath.Join(directory, "staged")
	if err := os.WriteFile(executable, []byte("prior executable"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(staged, []byte("candidate executable"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := installClientExecutable(executable, staged, 0o755); err != nil {
		t.Fatalf("installClientExecutable: %v", err)
	}
	if got := readTestFile(t, executable); got != "candidate executable" {
		t.Fatalf("installed executable = %q", got)
	}
	if got := readTestFile(t, filepath.Join(directory, clientRecoveryName)); got != "prior executable" {
		t.Fatalf("recovery executable = %q", got)
	}
	if _, err := os.Stat(filepath.Join(directory, clientJournalName)); err != nil {
		t.Fatalf("upgrade journal missing: %v", err)
	}
	if err := recoverInterruptedClientUpgrade(executable); err != nil {
		t.Fatalf("recoverInterruptedClientUpgrade: %v", err)
	}
	if got := readTestFile(t, executable); got != "prior executable" {
		t.Fatalf("recovered executable = %q", got)
	}
	if _, err := os.Stat(filepath.Join(directory, clientJournalName)); !os.IsNotExist(err) {
		t.Fatalf("upgrade journal remains after recovery: %v", err)
	}
}

func TestMCPUpgradeLegacyParentTransactionValidationSubprocesses(t *testing.T) {
	directory := t.TempDir()
	if err := os.Chmod(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	configHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configHome)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	rootCredential := "upgrade-test-root-credential"
	endpoint, forwardedFrames := startUpgradeValidationStem(t, rootCredential)
	configureUpgradeConnection(t, endpoint, rootCredential)
	configBefore, err := os.ReadFile(pollinatorconfig.ConfigFile())
	if err != nil {
		t.Fatal(err)
	}
	credentialPath, err := pollinatorconfig.ResolveCredentialReference("upgrade-test")
	if err != nil {
		t.Fatal(err)
	}
	credentialBefore, err := os.ReadFile(credentialPath)
	if err != nil {
		t.Fatal(err)
	}

	built := buildMCPExecutableForUpgradeTest(t)
	executable := filepath.Join(directory, "tendril-mcp")
	staged := filepath.Join(directory, ".tendril-mcp-stage-legacy-test")
	copyUpgradeExecutable(t, built, executable)
	copyUpgradeExecutable(t, built, staged)
	// This is the v0.5.6 parent transaction shape: hold the POSIX lock, retain
	// the previous executable, write the private journal, and replace the path.
	lock, err := acquireClientUpgradeLock(executable)
	if err != nil {
		t.Fatalf("legacy parent acquireClientUpgradeLock: %v", err)
	}
	defer func() {
		if lock != nil {
			releaseClientUpgradeLock(lock)
		}
	}()
	if err := installClientExecutable(executable, staged, 0o755); err != nil {
		t.Fatalf("legacy parent replacement transaction: %v", err)
	}

	legacy := exec.Command(os.Args[0], "-test.run=^TestMCPUpgradeLegacyRecoveryProbe$")
	legacy.Env = append(os.Environ(), "TENDRIL_MCP_LEGACY_RECOVERY_TEST_PATH="+executable)
	legacyOutput, legacyErr := legacy.CombinedOutput()
	if legacyErr == nil || !strings.Contains(string(legacyOutput), "another tendril-mcp upgrade is already active") {
		t.Fatalf("legacy startup recovery did not reproduce the active-lock failure: err=%v output=%s", legacyErr, legacyOutput)
	}
	t.Logf("legacy v0.5.6 recovery failure reproduced: %s", strings.TrimSpace(string(legacyOutput)))

	diagnoseOut, diagnoseErr, err := runUpgradeExecutable(executable, []string{"diagnose"}, nil)
	if err != nil {
		t.Fatalf("replacement diagnose subprocess: %v\nstdout:\n%s\nstderr:\n%s", err, diagnoseOut, diagnoseErr)
	}
	if !strings.Contains(diagnoseOut, "selected connection: local") || !strings.Contains(diagnoseOut, "authentication: accepted") {
		t.Fatalf("replacement diagnose did not complete existing connection checks:\n%s", diagnoseOut)
	}
	t.Log("corrected replacement diagnose subprocess succeeded while its direct parent held the lock")

	bridgeOut, bridgeErr, err := runUpgradeExecutable(executable, nil, strings.NewReader(initFrame+"\n"+listFrame+"\n"))
	if err != nil {
		t.Fatalf("replacement MCP compatibility subprocess: %v\nstdout:\n%s\nstderr:\n%s", err, bridgeOut, bridgeErr)
	}
	if strings.Count(bridgeOut, `"jsonrpc":"2.0"`) != 2 {
		t.Fatalf("replacement did not forward both compatibility frames:\n%s\nstderr:\n%s", bridgeOut, bridgeErr)
	}
	t.Log("corrected replacement no-argument MCP compatibility subprocess succeeded under the same parent lock")
	if got := len(forwardedFrames); got != 2 {
		t.Fatalf("positive compatibility subprocess forwarded %d frames, want 2", got)
	}
	for _, test := range []struct {
		name  string
		input string
	}{
		{
			name:  "unexpected method",
			input: "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"tools/call\",\"params\":{}}" + "\n" + listFrame + "\n",
		},
		{
			name:  "additional frame",
			input: initFrame + "\n" + listFrame + "\n" + "{\"jsonrpc\":\"2.0\",\"id\":3,\"method\":\"tools/call\",\"params\":{}}" + "\n",
		},
	} {
		before := len(forwardedFrames)
		_, stderr, err := runUpgradeExecutable(executable, nil, strings.NewReader(test.input))
		if err == nil || !strings.Contains(stderr, "upgrade compatibility validation") {
			t.Fatalf("%s compatibility subprocess was not rejected: err=%v stderr=%s", test.name, err, stderr)
		}
		if got := len(forwardedFrames); got != before {
			t.Fatalf("%s compatibility subprocess forwarded frames: before=%d after=%d", test.name, before, got)
		}
	}
	if strings.Contains(diagnoseOut+diagnoseErr+bridgeOut+bridgeErr, rootCredential) {
		t.Fatal("upgrade validation output leaked the connection credential")
	}
	configAfter, err := os.ReadFile(pollinatorconfig.ConfigFile())
	if err != nil || !bytes.Equal(configBefore, configAfter) {
		t.Fatalf("validation changed connection configuration: err=%v", err)
	}
	credentialAfter, err := os.ReadFile(credentialPath)
	if err != nil || !bytes.Equal(credentialBefore, credentialAfter) {
		t.Fatalf("validation changed connection credential: err=%v", err)
	}

	if _, err := exec.Command(executable, "--version").CombinedOutput(); err == nil {
		t.Fatal("unrelated version invocation bypassed the active transaction")
	}

	if _, err := os.Stat(filepath.Join(directory, clientJournalName)); err != nil {
		t.Fatalf("validation subprocess cleared the parent's transaction record: %v", err)
	}
	releaseClientUpgradeLock(lock)
	lock = nil

	// A lock owned by a different process is not the direct parent transaction.
	helper := startUpgradeLockHolder(t, executable)
	for _, args := range [][]string{{"diagnose"}, nil, {"upgrade"}} {
		_, stderr, err := runUpgradeExecutable(executable, args, nil)
		if err == nil || !strings.Contains(stderr, "another tendril-mcp upgrade is already active") {
			t.Fatalf("unrelated invocation %q bypassed another process's active upgrade: err=%v stderr=%s", args, err, stderr)
		}
	}
	helper.release(t)

	// Once the owner exits, the next launch takes the lock and recovers.
	stdout, stderr, err := runUpgradeExecutable(executable, []string{"--version"}, nil)
	if err != nil || !strings.Contains(stdout, "tendril-mcp ") || !strings.Contains(stderr, "Recovered the prior tendril-mcp executable") {
		t.Fatalf("interrupted transaction recovery: err=%v stdout=%s stderr=%s", err, stdout, stderr)
	}
	if _, err := os.Stat(filepath.Join(directory, clientJournalName)); !os.IsNotExist(err) {
		t.Fatalf("recovery journal remains after safe recovery: %v", err)
	}
}

func TestMCPUpgradePostValidationFailureRestoresPreviousExecutable(t *testing.T) {
	directory := t.TempDir()
	if err := os.Chmod(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	built := buildMCPExecutableForUpgradeTest(t)
	executable := filepath.Join(directory, "tendril-mcp")
	staged := filepath.Join(directory, ".tendril-mcp-stage-failing")
	copyUpgradeExecutable(t, built, executable)
	if err := os.WriteFile(staged, []byte("#!/bin/sh\nexit 23\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	lock, err := acquireClientUpgradeLock(executable)
	if err != nil {
		t.Fatal(err)
	}
	if err := installClientExecutable(executable, staged, 0o755); err != nil {
		releaseClientUpgradeLock(lock)
		t.Fatal(err)
	}
	if _, err := exec.Command(executable, "diagnose").CombinedOutput(); err == nil {
		releaseClientUpgradeLock(lock)
		t.Fatal("failing replacement unexpectedly passed post-upgrade diagnostics")
	}
	if err := restoreClientExecutable(executable); err != nil {
		releaseClientUpgradeLock(lock)
		t.Fatalf("restore prior executable after failed diagnostics: %v", err)
	}
	releaseClientUpgradeLock(lock)
	stdout, err := exec.Command(executable, "--version").Output()
	if err != nil || !strings.Contains(string(stdout), "tendril-mcp ") {
		t.Fatalf("prior executable was not restored as a working client: err=%v output=%s", err, stdout)
	}
}

func TestMCPUpgradeStartupFailsClosedForInvalidTransaction(t *testing.T) {
	directory := t.TempDir()
	if err := os.Chmod(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	built := buildMCPExecutableForUpgradeTest(t)
	executable := filepath.Join(directory, "tendril-mcp")
	staged := filepath.Join(directory, ".tendril-mcp-stage-invalid-state")
	copyUpgradeExecutable(t, built, executable)
	copyUpgradeExecutable(t, built, staged)
	lock, err := acquireClientUpgradeLock(executable)
	if err != nil {
		t.Fatal(err)
	}
	if err := installClientExecutable(executable, staged, 0o755); err != nil {
		releaseClientUpgradeLock(lock)
		t.Fatal(err)
	}
	releaseClientUpgradeLock(lock)

	journal := filepath.Join(directory, clientJournalName)
	if err := os.WriteFile(journal, []byte("unknown-transaction\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, stderr, err := runUpgradeExecutable(executable, []string{"--version"}, nil)
	if err == nil || !strings.Contains(stderr, "unknown transaction marker") {
		t.Fatalf("invalid journal state was not refused: err=%v stderr=%s", err, stderr)
	}
	if _, err := os.Stat(filepath.Join(directory, clientRecoveryName)); err != nil {
		t.Fatalf("invalid journal handling removed recovery material: %v", err)
	}

	if err := os.WriteFile(journal, []byte("upgrade-in-progress\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(directory, ".tendril-mcp.upgrade-lock")); err != nil {
		t.Fatal(err)
	}
	_, stderr, err = runUpgradeExecutable(executable, []string{"--version"}, nil)
	if err == nil || !strings.Contains(stderr, "no valid advisory lock") {
		t.Fatalf("missing journal lock was not refused: err=%v stderr=%s", err, stderr)
	}
	if _, err := os.Stat(journal); err != nil {
		t.Fatalf("missing lock handling removed the journal: %v", err)
	}
}

func TestMCPUpgradePrerequisitesAreActionableAndReadOnly(t *testing.T) {
	configHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configHome)
	if err := pollinatorconfig.Save(pollinatorconfig.Config{
		Version: 1,
		Connections: map[string]pollinatorconfig.Connection{
			"local": {Endpoint: "http://127.0.0.1:1", Credential: "upgrade-test"},
		},
	}); err != nil {
		t.Fatal(err)
	}
	configPath := pollinatorconfig.ConfigFile()
	configBefore, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := validateUpgradeConnectionPrerequisites(); err == nil || !strings.Contains(err.Error(), "connection use <name>") {
		t.Fatalf("missing default connection error is not actionable: %v", err)
	}
	configAfter, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(configBefore, configAfter) {
		t.Fatal("checking upgrade prerequisites modified connection configuration")
	}

	rootCredential := "upgrade-prerequisite-root"
	endpoint, _ := startUpgradeValidationStem(t, rootCredential)
	configureUpgradeConnection(t, endpoint, rootCredential)
	credentialPath, err := pollinatorconfig.ResolveCredentialReference("upgrade-test")
	if err != nil {
		t.Fatal(err)
	}
	credentialBefore, err := os.ReadFile(credentialPath)
	if err != nil {
		t.Fatal(err)
	}
	selection, err := validateUpgradeConnectionPrerequisites()
	if err != nil || selection.Name != "local" {
		t.Fatalf("healthy connection prerequisite validation: selection=%+v err=%v", selection, err)
	}
	credentialAfter, err := os.ReadFile(credentialPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(credentialBefore, credentialAfter) {
		t.Fatal("checking upgrade prerequisites modified the connection credential")
	}
}

func TestMCPUpgradeEntryHealthyInstallationWithoutJournal(t *testing.T) {
	previousVersion := buildinfo.Version
	buildinfo.Version = "0.5.9"
	t.Cleanup(func() { buildinfo.Version = previousVersion })
	directory := t.TempDir()
	if err := os.Chmod(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(directory, "tendril-mcp")
	copyUpgradeExecutable(t, os.Args[0], executable)
	info, err := os.Stat(executable)
	if err != nil {
		t.Fatal(err)
	}
	client := &fakeMCPUpgradeRelease{latest: release.Release{Tag: "v0.5.9", Version: "0.5.9"}}
	var out bytes.Buffer
	if err := runMCPUpgradeEntry(t.Context(), nil, &out, &out, executable, info, client, nil); err != nil {
		t.Fatalf("healthy upgrade entry without a journal: %v", err)
	}
	if client.downloads != 0 || !strings.Contains(out.String(), "already current") {
		t.Fatalf("healthy no-journal upgrade entry output=%q downloads=%d", out.String(), client.downloads)
	}
	if _, err := os.Lstat(filepath.Join(directory, clientJournalName)); !os.IsNotExist(err) {
		t.Fatalf("no-journal upgrade entry created or retained a journal: %v", err)
	}
}

func TestMCPUpgradeNoOpAndDeclineDoNotDownload(t *testing.T) {
	previousVersion := buildinfo.Version
	buildinfo.Version = "0.5.9"
	t.Cleanup(func() { buildinfo.Version = previousVersion })
	directory := t.TempDir()
	if err := os.Chmod(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(directory, "tendril-mcp")
	if err := os.WriteFile(executable, []byte("prior executable"), 0o755); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(executable)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	current := &fakeMCPUpgradeRelease{latest: release.Release{Tag: "v0.5.9", Version: "0.5.9"}}
	if err := runMCPUpgradeWithClient(t.Context(), nil, &out, &out, executable, info, current, nil); err != nil {
		t.Fatalf("current-version no-op: %v", err)
	}
	if current.downloads != 0 || !strings.Contains(out.String(), "already current") {
		t.Fatalf("current-version no-op output=%q downloads=%d", out.String(), current.downloads)
	}

	configHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configHome)
	if err := pollinatorconfig.Save(pollinatorconfig.Config{
		Version: 1,
		Connections: map[string]pollinatorconfig.Connection{
			"local": {Endpoint: "http://127.0.0.1:1", Credential: "upgrade-test"},
		},
	}); err != nil {
		t.Fatal(err)
	}
	newer := &fakeMCPUpgradeRelease{latest: release.Release{Tag: "v0.5.10", Version: "0.5.10"}}
	confirmCalls := 0
	err = runMCPUpgradeWithClient(t.Context(), nil, &out, &out, executable, info, newer, func(io.Reader, io.Writer) error {
		confirmCalls++
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "connection prerequisites failed before artifact download") {
		t.Fatalf("missing default prerequisite error = %v", err)
	}
	if newer.downloads != 0 || confirmCalls != 0 {
		t.Fatalf("missing default reached confirmation/download: confirmation=%d downloads=%d", confirmCalls, newer.downloads)
	}

	rootCredential := "upgrade-decline-root"
	configureUpgradeConnection(t, "http://127.0.0.1:1", rootCredential)
	declined := &fakeMCPUpgradeRelease{latest: release.Release{Tag: "v0.5.10", Version: "0.5.10"}}
	declineCalls := 0
	err = runMCPUpgradeWithClient(t.Context(), nil, &out, &out, executable, info, declined, func(io.Reader, io.Writer) error {
		declineCalls++
		return errUpgradeDeclined
	})
	if err != errUpgradeDeclined || declined.downloads != 0 || declineCalls != 1 {
		t.Fatalf("declined upgrade changed state or downloaded assets: err=%v confirmation=%d downloads=%d", err, declineCalls, declined.downloads)
	}
	if got := readTestFile(t, executable); got != "prior executable" {
		t.Fatalf("declined upgrade changed executable: %q", got)
	}
}

type fakeMCPUpgradeRelease struct {
	latest    release.Release
	downloads int
}

func (fake *fakeMCPUpgradeRelease) Latest(context.Context) (release.Release, error) {
	return fake.latest, nil
}

func (fake *fakeMCPUpgradeRelease) DownloadAsset(context.Context, string, string) ([]byte, error) {
	fake.downloads++
	return nil, fmt.Errorf("unexpected artifact download")
}

func TestMCPUpgradeLegacyRecoveryProbe(t *testing.T) {
	executable := os.Getenv("TENDRIL_MCP_LEGACY_RECOVERY_TEST_PATH")
	if executable == "" {
		return
	}
	lock, err := acquireClientUpgradeLock(executable)
	if err == nil {
		releaseClientUpgradeLock(lock)
		t.Fatal("legacy recovery unexpectedly acquired the parent's active advisory lock")
	}
	t.Fatalf("legacy recovery fails while the v0.5.6 parent retains its lock: %v", err)
}

func TestMCPUpgradeDirectoryLockRefusesConcurrentUpgrade(t *testing.T) {
	directory := t.TempDir()
	executable := filepath.Join(directory, "tendril-mcp")
	command := exec.Command(os.Args[0], "-test.run=^TestMCPUpgradeLockProcessHelper$")
	command.Env = append(os.Environ(), "TENDRIL_MCP_LOCK_TEST_PATH="+executable)
	stdout, err := command.StdoutPipe()
	if err != nil {
		t.Fatalf("child stdout: %v", err)
	}
	stdin, err := command.StdinPipe()
	if err != nil {
		t.Fatalf("child stdin: %v", err)
	}
	if err := command.Start(); err != nil {
		t.Fatalf("start child lock holder: %v", err)
	}
	ready := bufio.NewScanner(stdout)
	locked := false
	for ready.Scan() {
		if ready.Text() == "LOCKED" {
			locked = true
			break
		}
	}
	if !locked {
		_ = command.Process.Kill()
		_ = command.Wait()
		t.Fatalf("child did not acquire the installation record: %v", ready.Err())
	}
	if second, err := acquireClientUpgradeLock(executable); err == nil {
		releaseClientUpgradeLock(second)
		fmt.Fprintln(stdin)
		_ = command.Wait()
		t.Fatal("second upgrade acquired the locked installation directory")
	}
	fmt.Fprintln(stdin)
	if err := command.Wait(); err != nil {
		t.Fatalf("child lock holder: %v", err)
	}
}

func TestMCPUpgradeLockProcessHelper(t *testing.T) {
	executable := os.Getenv("TENDRIL_MCP_LOCK_TEST_PATH")
	if executable == "" {
		return
	}
	lock, err := acquireClientUpgradeLock(executable)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprintln(os.Stdout, "LOCKED")
	_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
	releaseClientUpgradeLock(lock)
}

type upgradeLockHolder struct {
	command *exec.Cmd
	stdin   io.WriteCloser
}

func startUpgradeLockHolder(t *testing.T, executable string) *upgradeLockHolder {
	t.Helper()
	command := exec.Command(os.Args[0], "-test.run=^TestMCPUpgradeLockProcessHelper$")
	command.Env = append(os.Environ(), "TENDRIL_MCP_LOCK_TEST_PATH="+executable)
	stdout, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdin, err := command.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	ready := bufio.NewScanner(stdout)
	if !ready.Scan() || ready.Text() != "LOCKED" {
		_ = command.Process.Kill()
		_ = command.Wait()
		t.Fatalf("lock holder did not become active: %v", ready.Err())
	}
	return &upgradeLockHolder{command: command, stdin: stdin}
}

func (holder *upgradeLockHolder) release(t *testing.T) {
	t.Helper()
	_, _ = fmt.Fprintln(holder.stdin)
	_ = holder.stdin.Close()
	if err := holder.command.Wait(); err != nil {
		t.Fatalf("lock holder subprocess: %v", err)
	}
}

func buildMCPExecutableForUpgradeTest(t *testing.T) string {
	t.Helper()
	output := filepath.Join(t.TempDir(), "tendril-mcp")
	command := exec.Command("go", "build", "-buildvcs=false", "-o", output, ".")
	result, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("build tendril-mcp subprocess: %v\n%s", err, result)
	}
	return output
}

func copyUpgradeExecutable(t *testing.T, source, destination string) {
	t.Helper()
	contents, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(destination, contents, 0o755); err != nil {
		t.Fatal(err)
	}
}

func runUpgradeExecutable(executable string, args []string, stdin *strings.Reader) (string, string, error) {
	command := exec.Command(executable, args...)
	if stdin != nil {
		command.Stdin = stdin
	}
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	err := command.Run()
	return stdout.String(), stderr.String(), err
}

func configureUpgradeConnection(t *testing.T, endpoint, rootCredential string) {
	t.Helper()
	credentialPath, err := pollinatorconfig.ResolveCredentialReference("upgrade-test")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(credentialPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(credentialPath, []byte(rootCredential), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := pollinatorconfig.Save(pollinatorconfig.Config{
		Version: 1,
		Default: "local",
		Connections: map[string]pollinatorconfig.Connection{
			"local": {Endpoint: endpoint, Credential: "upgrade-test"},
		},
	}); err != nil {
		t.Fatal(err)
	}
}

func startUpgradeValidationStem(t *testing.T, rootCredential string) (string, chan struct{}) {
	t.Helper()
	owner := os.Getuid() + 1
	forwardedFrames := make(chan struct{}, 32)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"owner": owner})
	})
	mux.HandleFunc("POST /v1/pollinator/token", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+rootCredential {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"token":     "upgrade-test-access-token",
			"expiresAt": time.Now().Add(time.Hour).UTC().Format(time.RFC3339),
		})
	})
	mux.HandleFunc("POST /v1", func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			http.Error(w, "invalid MCP request", http.StatusBadRequest)
			return
		}
		forwardedFrames <- struct{}{}
		result := any(map[string]any{"initialized": true})
		if request.Method == "tools/list" {
			result = map[string]any{"tools": []any{}}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"jsonrpc": "2.0",
			"id":      request.ID,
			"result":  result,
		})
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server.URL, forwardedFrames
}

func readTestFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
