package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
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

func readTestFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
