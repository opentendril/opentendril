package release

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
)

const maxObservationBytes = 16 << 10

// LoadObservation reads the unprivileged MCP release cache only when its
// directory and file belong to the current user and the file is private.
func LoadObservation(path string) (Observation, error) {
	var observation Observation
	if path == "" {
		return observation, errors.New("release observation path is empty")
	}
	if err := validateCacheDirectory(filepath.Dir(path)); err != nil {
		return observation, err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return observation, err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0o077 != 0 || !ownedByCurrentUser(info) {
		return observation, errors.New("release observation cache is not a private regular file owned by this user")
	}
	if info.Size() > maxObservationBytes {
		return observation, errors.New("release observation cache is too large")
	}
	file, err := os.Open(path)
	if err != nil {
		return observation, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxObservationBytes+1))
	if err != nil {
		return observation, err
	}
	if len(data) > maxObservationBytes {
		return observation, errors.New("release observation cache is too large")
	}
	if err := json.Unmarshal(data, &observation); err != nil {
		return Observation{}, fmt.Errorf("decode release observation cache: %w", err)
	}
	if observation.State != "unknown" && observation.State != "available" && observation.State != "current" && observation.State != "stale" && observation.State != "unavailable" {
		return Observation{}, errors.New("release observation cache has an unsupported state")
	}
	return observation, nil
}

// StoreObservation atomically stores only non-secret release metadata in a
// per-user 0700 directory and 0600 file.
func StoreObservation(path string, observation Observation) error {
	if path == "" {
		return errors.New("release observation path is empty")
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := tightenCacheDirectory(dir); err != nil {
		return err
	}
	if info, err := os.Lstat(path); err == nil {
		if !info.Mode().IsRegular() || !ownedByCurrentUser(info) {
			return errors.New("refusing to replace an unsafe release observation cache")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	data, err := json.Marshal(observation)
	if err != nil {
		return fmt.Errorf("encode release observation cache: %w", err)
	}
	if len(data) > maxObservationBytes {
		return errors.New("release observation cache is too large")
	}
	temporary, err := os.CreateTemp(dir, ".release-observation-*")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if err := temporary.Chmod(0o600); err != nil {
		temporary.Close()
		return err
	}
	if _, err := temporary.Write(data); err != nil {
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
	if err := os.Rename(temporaryPath, path); err != nil {
		return err
	}
	return nil
}

func validateCacheDirectory(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 || info.Mode().Perm()&0o077 != 0 || !ownedByCurrentUser(info) {
		return errors.New("release observation directory is not a user-owned, non-writable directory")
	}
	return nil
}

func tightenCacheDirectory(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 || !ownedByCurrentUser(info) {
		return errors.New("release observation directory is not a user-owned regular directory")
	}
	if info.Mode().Perm() != 0o700 {
		if err := os.Chmod(path, 0o700); err != nil {
			return fmt.Errorf("protect release observation directory: %w", err)
		}
	}
	return validateCacheDirectory(path)
}

func ownedByCurrentUser(info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(stat.Uid) == os.Geteuid()
}
