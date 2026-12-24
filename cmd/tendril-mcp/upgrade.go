package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/opentendril/opentendril/internal/buildinfo"
	"github.com/opentendril/opentendril/internal/mcpclient"
	"github.com/opentendril/opentendril/internal/pollinatorconfig"
	"github.com/opentendril/opentendril/internal/release"
)

const (
	clientRecoveryName = ".tendril-mcp.previous"
	clientJournalName  = ".tendril-mcp.upgrade-incomplete"
)

func releaseCachePath() (string, error) {
	cacheDir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(cacheDir, "opentendril", "release-observation.json"), nil
}

func startReleaseObservation(ctx context.Context) {
	cachePath, err := releaseCachePath()
	if err != nil {
		return
	}
	snapshot, _ := release.LoadObservation(cachePath)
	observer := release.NewObserverWithSnapshot(buildinfo.Version, nil, snapshot)
	observer.StartWithCallback(ctx, func(observation release.Observation) {
		_ = release.StoreObservation(cachePath, observation)
	})
}

func printCachedReleaseObservation(out io.Writer) {
	cachePath, err := releaseCachePath()
	if err != nil {
		return
	}
	observation, err := release.LoadObservation(cachePath)
	if err != nil {
		return
	}
	printReleaseObservation(out, observation)
}

func printReleaseObservation(out io.Writer, observation release.Observation) {
	if observation.AvailableVersion != "" {
		fmt.Fprintf(out, "latest stable release: %s (%s)\n", observation.AvailableVersion, observation.State)
	} else {
		fmt.Fprintf(out, "latest stable release: unavailable (%s)\n", observation.State)
	}
	if !observation.LastSuccessfulCheck.IsZero() {
		fmt.Fprintf(out, "last release check: %s\n", observation.LastSuccessfulCheck.UTC().Format(time.RFC3339))
	}
}

func validateClientExecutable() (string, os.FileInfo, error) {
	executable, err := os.Executable()
	if err != nil {
		return "", nil, fmt.Errorf("resolve installed tendril-mcp executable: %w", err)
	}
	info, err := os.Lstat(executable)
	if err != nil {
		return "", nil, fmt.Errorf("inspect installed tendril-mcp executable: %w", err)
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 || info.Mode()&os.ModeSetuid != 0 || info.Mode()&os.ModeSetgid != 0 {
		return "", nil, errors.New("installed tendril-mcp must be a regular, non-setuid executable")
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || int(stat.Uid) != os.Geteuid() {
		return "", nil, errors.New("installed tendril-mcp is not owned by the current user")
	}
	if info.Mode().Perm()&0o111 == 0 || info.Mode().Perm()&0o022 != 0 {
		return "", nil, errors.New("installed tendril-mcp is not executable or is writable by another principal")
	}
	resolved, err := filepath.EvalSymlinks(executable)
	if err != nil || resolved != executable {
		return "", nil, errors.New("installed tendril-mcp executable resolution contains a symlink")
	}
	directoryInfo, err := os.Lstat(filepath.Dir(executable))
	if err != nil || !directoryInfo.IsDir() || directoryInfo.Mode()&os.ModeSymlink != 0 || directoryInfo.Mode().Perm()&0o022 != 0 {
		return "", nil, errors.New("installed tendril-mcp directory is missing, linked, or writable by another principal")
	}
	directoryStat, ok := directoryInfo.Sys().(*syscall.Stat_t)
	if !ok || int(directoryStat.Uid) != os.Geteuid() {
		return "", nil, errors.New("installed tendril-mcp directory is not owned by the current user")
	}
	if filepath.Base(executable) != "tendril-mcp" {
		return "", nil, errors.New("native upgrade requires the canonical tendril-mcp executable name")
	}
	return executable, info, nil
}

func acquireClientUpgradeLock(executable string) (*os.File, error) {
	lockFile, err := openClientUpgradeLock(executable, true)
	if err != nil {
		return nil, err
	}
	request := &syscall.Flock_t{Type: syscall.F_WRLCK}
	if err := syscall.FcntlFlock(lockFile.Fd(), syscall.F_SETLK, request); err != nil {
		lockFile.Close()
		return nil, errors.New("another tendril-mcp upgrade is already active")
	}
	return lockFile, nil
}

func openClientUpgradeLock(executable string, create bool) (*os.File, error) {
	lockPath := filepath.Join(filepath.Dir(executable), ".tendril-mcp.upgrade-lock")
	flags := syscall.O_RDWR | syscall.O_NOFOLLOW
	if create {
		flags |= syscall.O_CREAT
	}
	fd, err := syscall.Open(lockPath, flags, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open private tendril-mcp upgrade lock: %w", err)
	}
	lockFile := os.NewFile(uintptr(fd), lockPath)
	info, err := lockFile.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode()&(os.ModeSetuid|os.ModeSetgid) != 0 || info.Mode().Perm()&0o077 != 0 || !ownedByCurrentUser(info) {
		lockFile.Close()
		if err != nil {
			return nil, fmt.Errorf("inspect private tendril-mcp upgrade lock: %w", err)
		}
		return nil, errors.New("tendril-mcp upgrade lock is not a private regular file owned by this user")
	}
	return lockFile, nil
}

func releaseClientUpgradeLock(lockFile *os.File) {
	if lockFile == nil {
		return
	}
	request := &syscall.Flock_t{Type: syscall.F_UNLCK}
	_ = syscall.FcntlFlock(lockFile.Fd(), syscall.F_SETLK, request)
	_ = lockFile.Close()
}

func recoverInterruptedClientUpgrade(executable string) error {
	directory := filepath.Dir(executable)
	journal := filepath.Join(directory, clientJournalName)
	if err := validateClientUpgradeTransaction(executable); err != nil {
		return err
	}
	backup := filepath.Join(directory, clientRecoveryName)
	if err := os.Rename(backup, executable); err != nil {
		return fmt.Errorf("restore interrupted tendril-mcp upgrade: %w", err)
	}
	if err := os.Remove(journal); err != nil {
		return fmt.Errorf("remove recovered tendril-mcp upgrade record: %w", err)
	}
	if err := syncDirectory(directory); err != nil {
		return fmt.Errorf("sync recovered tendril-mcp executable: %w", err)
	}
	fmt.Fprintln(os.Stderr, "Recovered the prior tendril-mcp executable after an interrupted upgrade.")
	return nil
}

func validateClientUpgradeTransaction(executable string) error {
	directory := filepath.Dir(executable)
	directoryInfo, err := os.Lstat(directory)
	if err != nil || !directoryInfo.IsDir() || directoryInfo.Mode()&os.ModeSymlink != 0 || directoryInfo.Mode().Perm()&0o022 != 0 || !ownedByCurrentUser(directoryInfo) {
		return errors.New("tendril-mcp upgrade directory is missing, linked, or not privately owned by this user")
	}
	journal := filepath.Join(directory, clientJournalName)
	journalInfo, err := os.Lstat(journal)
	if err != nil {
		return fmt.Errorf("inspect interrupted tendril-mcp upgrade record: %w", err)
	}
	if !journalInfo.Mode().IsRegular() || journalInfo.Mode()&(os.ModeSetuid|os.ModeSetgid) != 0 || journalInfo.Mode().Perm()&0o077 != 0 || !ownedByCurrentUser(journalInfo) {
		return errors.New("interrupted tendril-mcp upgrade record is not private and user-owned")
	}
	if journalInfo.Size() != int64(len("upgrade-in-progress\n")) {
		return errors.New("interrupted tendril-mcp upgrade record has an invalid size")
	}
	journalBytes, err := os.ReadFile(journal)
	if err != nil {
		return fmt.Errorf("read interrupted tendril-mcp upgrade record: %w", err)
	}
	if string(journalBytes) != "upgrade-in-progress\n" {
		return errors.New("interrupted tendril-mcp upgrade record has an unknown transaction marker")
	}
	backup := filepath.Join(directory, clientRecoveryName)
	backupInfo, err := os.Lstat(backup)
	if err != nil || !backupInfo.Mode().IsRegular() || backupInfo.Mode()&os.ModeSymlink != 0 || backupInfo.Mode()&(os.ModeSetuid|os.ModeSetgid) != 0 || backupInfo.Mode().Perm()&0o022 != 0 || backupInfo.Mode().Perm()&0o111 == 0 || !ownedByCurrentUser(backupInfo) {
		return fmt.Errorf("interrupted tendril-mcp upgrade has no safe recovery executable at %s", backup)
	}
	return nil
}

func recoverClientUpgradeOnLaunch(args []string) error {
	_, err := recoverClientUpgradeOnLaunchWithValidation(args)
	return err
}

func recoverClientUpgradeOnLaunchWithValidation(args []string) (bool, error) {
	executable, err := os.Executable()
	if err != nil {
		return false, err
	}
	journal := filepath.Join(filepath.Dir(executable), clientJournalName)
	if _, err := os.Lstat(journal); errors.Is(err, os.ErrNotExist) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	if err := validateClientUpgradeTransaction(executable); err != nil {
		return false, err
	}
	lock, err := openClientUpgradeLock(executable, false)
	if err != nil {
		return false, fmt.Errorf("interrupted tendril-mcp upgrade has no valid advisory lock: %w", err)
	}
	defer lock.Close()
	owner, active, err := clientUpgradeLockOwner(lock)
	if err != nil {
		return false, err
	}
	if active {
		if owner == os.Getppid() && expectedClientUpgradeValidation(args, executable) {
			return len(args) == 0, nil
		}
		return false, errors.New("another tendril-mcp upgrade is already active")
	}
	request := &syscall.Flock_t{Type: syscall.F_WRLCK}
	if err := syscall.FcntlFlock(lock.Fd(), syscall.F_SETLK, request); err != nil {
		return false, errors.New("another tendril-mcp upgrade is already active")
	}
	defer func() {
		unlock := &syscall.Flock_t{Type: syscall.F_UNLCK}
		_ = syscall.FcntlFlock(lock.Fd(), syscall.F_SETLK, unlock)
	}()
	return false, recoverInterruptedClientUpgrade(executable)
}

func clientUpgradeLockOwner(lock *os.File) (int, bool, error) {
	request := &syscall.Flock_t{Type: syscall.F_WRLCK, Whence: int16(io.SeekStart)}
	if err := syscall.FcntlFlock(lock.Fd(), syscall.F_GETLK, request); err != nil {
		return 0, false, fmt.Errorf("inspect tendril-mcp advisory lock ownership: %w", err)
	}
	if request.Type == syscall.F_UNLCK {
		return 0, false, nil
	}
	if request.Type != syscall.F_WRLCK || request.Pid <= 0 {
		return 0, false, errors.New("tendril-mcp advisory lock has an unknown owner or lock type")
	}
	return int(request.Pid), true, nil
}

func expectedClientUpgradeValidation(args []string, executable string) bool {
	if len(args) > 1 || (len(args) == 1 && args[0] != "diagnose") {
		return false
	}
	name := filepath.Base(executable)
	return name == "tendril-mcp" || strings.HasPrefix(name, ".tendril-mcp-stage-")
}

func runMCPUpgradeCompatibilityValidation(ctx context.Context, in io.Reader, out, errOut io.Writer) error {
	validatedInput, err := validateMCPUpgradeCompatibilityInput(in)
	if err != nil {
		return err
	}
	return runBridge(ctx, bridgeOptions{}, bytes.NewReader(validatedInput), out, errOut)
}

func validateMCPUpgradeCompatibilityInput(in io.Reader) ([]byte, error) {
	scanner := bufio.NewScanner(in)
	const maxCapacity = 1024 * 1024 * 5 // 5MB matches the Stem MCP stdio scanner
	scanner.Buffer(make([]byte, 64*1024), maxCapacity)
	frames := make([][]byte, 0, 2)
	wantMethods := [...]string{"initialize", "tools/list"}
	for scanner.Scan() {
		frame := bytes.TrimSpace(scanner.Bytes())
		if len(frame) == 0 {
			continue
		}
		if len(frames) == len(wantMethods) {
			return nil, errors.New("upgrade compatibility validation accepts exactly initialize and tools/list; additional MCP frames are refused")
		}
		var request struct {
			JSONRPC string
			ID      int
			Method  string
		}
		if err := json.Unmarshal(frame, &request); err != nil {
			return nil, fmt.Errorf("upgrade compatibility validation received invalid JSON: %w", err)
		}
		index := len(frames)
		if request.JSONRPC != "2.0" || request.ID != index+1 || request.Method != wantMethods[index] {
			return nil, errors.New("upgrade compatibility validation accepts exactly initialize and tools/list in order; unexpected MCP request refused")
		}
		frames = append(frames, append([]byte(nil), frame...))
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read upgrade compatibility validation input: %w", err)
	}
	if len(frames) != len(wantMethods) {
		return nil, errors.New("upgrade compatibility validation requires exactly initialize and tools/list")
	}
	return append(bytes.Join(frames, []byte("\n")), '\n'), nil
}

func ownedByCurrentUser(info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(stat.Uid) == os.Geteuid()
}

func runMCPUpgrade(ctx context.Context, in io.Reader, out, errOut io.Writer) error {
	executable, installedInfo, err := validateClientExecutable()
	if err != nil {
		return err
	}
	return runMCPUpgradeEntry(ctx, in, out, errOut, executable, installedInfo, release.NewClient(), confirmUpgrade)
}

func runMCPUpgradeEntry(ctx context.Context, in io.Reader, out, errOut io.Writer, executable string, installedInfo os.FileInfo, client mcpUpgradeReleaseSource, confirm func(io.Reader, io.Writer) error) error {
	lock, err := acquireClientUpgradeLock(executable)
	if err != nil {
		return err
	}
	defer func() {
		releaseClientUpgradeLock(lock)
	}()
	journal := filepath.Join(filepath.Dir(executable), clientJournalName)
	if _, err := os.Lstat(journal); err == nil {
		if err := recoverInterruptedClientUpgrade(executable); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("inspect tendril-mcp upgrade journal: %w", err)
	}
	return runMCPUpgradeWithClient(ctx, in, out, errOut, executable, installedInfo, client, confirm)
}

type mcpUpgradeReleaseSource interface {
	Latest(context.Context) (release.Release, error)
	DownloadAsset(context.Context, string, string) ([]byte, error)
}

func runMCPUpgradeWithClient(ctx context.Context, in io.Reader, out, errOut io.Writer, executable string, installedInfo os.FileInfo, client mcpUpgradeReleaseSource, confirm func(io.Reader, io.Writer) error) error {
	installedVersion, err := release.NormalizeVersion(strings.TrimPrefix(buildinfo.Version, "v"))
	if err != nil {
		return fmt.Errorf("installed tendril-mcp version %q is not a stable release; upgrade is refused", buildinfo.Version)
	}
	latest, err := client.Latest(ctx)
	if err != nil {
		fmt.Fprintf(out, "Installed tendril-mcp: %s\nLatest stable: unavailable\n", installedVersion)
		return fmt.Errorf("stable release discovery failed; the installed executable was not changed: %w", err)
	}
	fmt.Fprintf(out, "Installed tendril-mcp: %s\nLatest stable: %s\n", installedVersion, latest.Version)
	comparison, err := release.CompareVersions(installedVersion, latest.Version)
	if err != nil {
		return err
	}
	if comparison >= 0 {
		fmt.Fprintln(out, "tendril-mcp is already current; no installation files were changed.")
		return nil
	}
	selection, err := validateUpgradeConnectionPrerequisites()
	if err != nil {
		return fmt.Errorf("connection prerequisites failed before artifact download; the installed executable is unchanged: %w", err)
	}
	fmt.Fprintf(out, "Selected connection: %s (%s)\n", selection.Name, selection.Source)
	if err := confirm(in, out); err != nil {
		return err
	}
	archiveName := fmt.Sprintf("opentendril-%s-%s.tar.gz", runtime.GOOS, runtime.GOARCH)
	checksumBytes, err := client.DownloadAsset(ctx, latest.Tag, "checksums.txt")
	if err != nil {
		return fmt.Errorf("download pinned release checksums: %w", err)
	}
	archiveBytes, err := client.DownloadAsset(ctx, latest.Tag, archiveName)
	if err != nil {
		return fmt.Errorf("download platform archive %s: %w", archiveName, err)
	}
	if err := release.VerifyChecksum(string(checksumBytes), archiveName, archiveBytes); err != nil {
		return err
	}
	binaryBytes, err := release.ExtractExecutable(archiveBytes, "tendril-mcp")
	if err != nil {
		return err
	}
	directory := filepath.Dir(executable)
	staged, err := os.CreateTemp(directory, ".tendril-mcp-stage-*")
	if err != nil {
		return fmt.Errorf("stage tendril-mcp upgrade: %w", err)
	}
	stagedPath := staged.Name()
	defer os.Remove(stagedPath)
	if err := staged.Chmod(installedInfo.Mode().Perm()); err != nil {
		staged.Close()
		return fmt.Errorf("set staged tendril-mcp permissions: %w", err)
	}
	if _, err := staged.Write(binaryBytes); err != nil {
		staged.Close()
		return fmt.Errorf("write staged tendril-mcp: %w", err)
	}
	if err := staged.Sync(); err != nil {
		staged.Close()
		return fmt.Errorf("sync staged tendril-mcp: %w", err)
	}
	if err := staged.Close(); err != nil {
		return fmt.Errorf("close staged tendril-mcp: %w", err)
	}
	versionOutput, err := exec.CommandContext(ctx, stagedPath, "--version").Output()
	if err != nil || strings.TrimSpace(string(versionOutput)) != "tendril-mcp "+latest.Version {
		return fmt.Errorf("staged tendril-mcp does not report pinned release identity %s", latest.Version)
	}
	if err := validateStagedMCP(ctx, stagedPath, out, errOut); err != nil {
		return fmt.Errorf("staged release diagnostics failed before replacement: %w", err)
	}
	if err := installClientExecutable(executable, stagedPath, installedInfo.Mode().Perm()); err != nil {
		return err
	}
	if err := validateStagedMCP(ctx, executable, out, errOut); err != nil {
		if rollbackErr := restoreClientExecutable(executable); rollbackErr != nil {
			return fmt.Errorf("post-upgrade diagnostics failed for %s: %v; recovery also failed: %w; final installed version: unknown; operational status: not verified; previous executable retained at %s; resolve recovery before retrying", latest.Version, err, rollbackErr, filepath.Join(directory, clientRecoveryName))
		}
		return fmt.Errorf("post-upgrade diagnostics failed for %s and the prior executable was restored: %w; final installed version: %s; operational status: rollback completed, but rerun 'tendril-mcp diagnose' before use", latest.Version, err, installedVersion)
	}
	if err := os.Remove(filepath.Join(directory, clientJournalName)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("upgrade verified but could not clear the recovery record; prior executable remains at %s: %w", filepath.Join(directory, clientRecoveryName), err)
	}
	if err := syncDirectory(directory); err != nil {
		return fmt.Errorf("upgrade verified but could not sync the installation directory: %w", err)
	}
	fmt.Fprintf(out, "tendril-mcp upgrade completed: %s.\nFinal installed version: %s\nOperational status: verified against connection %s and MCP initialize/tools/list.\nExisting sessions were not terminated; restart them to use the new executable.\n", latest.Version, latest.Version, selection.Name)
	fmt.Fprintf(out, "Previous executable retained at %s.\n", filepath.Join(directory, clientRecoveryName))
	return nil
}

func validateUpgradeConnectionPrerequisites() (pollinatorconfig.Selection, error) {
	selection, err := loadSelectedConnection(bridgeOptions{})
	if err != nil {
		return pollinatorconfig.Selection{}, err
	}
	if _, stage, err := configureConnectionTransport(selection); err != nil {
		return pollinatorconfig.Selection{}, fmt.Errorf("connection %q %s: %w", selection.Name, stage, err)
	}
	credentialPath, err := resolveSelectedCredential(selection)
	if err != nil {
		return pollinatorconfig.Selection{}, fmt.Errorf("connection %q credential reference: %w", selection.Name, err)
	}
	if _, err := mcpclient.LoadCredentialFile(credentialPath); err != nil {
		return pollinatorconfig.Selection{}, fmt.Errorf("connection %q credential: %w", selection.Name, err)
	}
	return selection, nil
}

func confirmUpgrade(in io.Reader, out io.Writer) error {
	terminal, ok := in.(*os.File)
	if !ok {
		return errors.New("upgrade requires an interactive terminal for explicit confirmation")
	}
	info, err := terminal.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice == 0 {
		return errors.New("upgrade requires an interactive terminal for explicit confirmation")
	}
	fmt.Fprint(out, "Upgrade tendril-mcp? Type upgrade to continue: ")
	line, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("read upgrade confirmation: %w", err)
	}
	if strings.TrimSpace(line) != "upgrade" {
		fmt.Fprintln(out, "Upgrade declined; no installation files were changed.")
		return errUpgradeDeclined
	}
	return nil
}

var errUpgradeDeclined = errors.New("upgrade declined")

func validateStagedMCP(ctx context.Context, executable string, out, errOut io.Writer) error {
	diagnose := exec.CommandContext(ctx, executable, "diagnose")
	diagnose.Stdout = out
	diagnose.Stderr = errOut
	if err := diagnose.Run(); err != nil {
		return fmt.Errorf("connection, TLS identity, readiness, or authentication verification failed: %w", err)
	}
	probeInput := strings.NewReader("{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"initialize\",\"params\":{}}\n{\"jsonrpc\":\"2.0\",\"id\":2,\"method\":\"tools/list\",\"params\":{}}\n")
	probe := exec.CommandContext(ctx, executable)
	probe.Stdin = probeInput
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	probe.Stdout = &stdout
	probe.Stderr = &stderr
	if err := probe.Run(); err != nil {
		return fmt.Errorf("read-only MCP initialize/tools-list probe failed: %w", err)
	}
	responses := map[int]json.RawMessage{}
	scanner := bufio.NewScanner(&stdout)
	for scanner.Scan() {
		var response struct {
			JSONRPC string          `json:"jsonrpc"`
			ID      int             `json:"id"`
			Result  json.RawMessage `json:"result"`
			Error   json.RawMessage `json:"error"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &response); err != nil {
			return fmt.Errorf("MCP compatibility response is invalid JSON: %w", err)
		}
		if response.JSONRPC != "2.0" || response.Error != nil || len(response.Result) == 0 {
			return errors.New("MCP compatibility probe returned an error or incomplete response")
		}
		responses[response.ID] = response.Result
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	if len(responses[1]) == 0 || len(responses[2]) == 0 {
		return fmt.Errorf("MCP compatibility probe did not return initialize and tools/list responses (stderr: %s)", strings.TrimSpace(stderr.String()))
	}
	var tools struct {
		Tools []json.RawMessage `json:"tools"`
	}
	if err := json.Unmarshal(responses[2], &tools); err != nil || tools.Tools == nil {
		return errors.New("MCP compatibility probe did not return a tools list")
	}
	fmt.Fprintln(out, "MCP protocol compatibility: initialize and read-only tools/list verified.")
	return nil
}

func installClientExecutable(executable, stagedPath string, mode os.FileMode) error {
	directory := filepath.Dir(executable)
	backup := filepath.Join(directory, clientRecoveryName)
	journal := filepath.Join(directory, clientJournalName)
	if err := copyPrivateExecutable(executable, backup, mode); err != nil {
		return fmt.Errorf("retain prior tendril-mcp executable: %w", err)
	}
	if err := writePrivateMarker(journal); err != nil {
		return fmt.Errorf("record tendril-mcp upgrade transaction: %w", err)
	}
	if err := os.Rename(stagedPath, executable); err != nil {
		return fmt.Errorf("atomically replace tendril-mcp: %w", err)
	}
	return syncDirectory(directory)
}

func copyPrivateExecutable(source, destination string, mode os.FileMode) error {
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()
	temporary, err := os.CreateTemp(filepath.Dir(destination), ".tendril-mcp-backup-*")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if err := temporary.Chmod(mode); err != nil {
		temporary.Close()
		return err
	}
	if _, err := io.Copy(temporary, input); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Sync(); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	return os.Rename(temporaryPath, destination)
}

func writePrivateMarker(path string) error {
	temporary, err := os.CreateTemp(filepath.Dir(path), ".tendril-mcp-journal-*")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if err := temporary.Chmod(0o600); err != nil {
		temporary.Close()
		return err
	}
	if _, err := temporary.WriteString("upgrade-in-progress\n"); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Sync(); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	return os.Rename(temporaryPath, path)
}

func restoreClientExecutable(executable string) error {
	directory := filepath.Dir(executable)
	if err := recoverInterruptedClientUpgrade(executable); err != nil {
		return err
	}
	return syncDirectory(directory)
}

func syncDirectory(directory string) error {
	handle, err := os.Open(directory)
	if err != nil {
		return err
	}
	defer handle.Close()
	return handle.Sync()
}
