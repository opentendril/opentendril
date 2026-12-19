package release

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestObservationCacheStoresPrivateUserOwnedMetadata(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "cache")
	if err := os.Mkdir(directory, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(directory, "release-observation.json")
	want := Observation{
		InstalledVersion:    "0.5.4",
		AvailableVersion:    "0.5.5",
		State:               "available",
		LastSuccessfulCheck: time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC),
	}
	if err := StoreObservation(path, want); err != nil {
		t.Fatalf("StoreObservation: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("cache mode = %o, want 0600", info.Mode().Perm())
	}
	directoryInfo, err := os.Stat(directory)
	if err != nil {
		t.Fatal(err)
	}
	if directoryInfo.Mode().Perm() != 0o700 {
		t.Fatalf("cache directory mode = %o, want 0700", directoryInfo.Mode().Perm())
	}
	got, err := LoadObservation(path)
	if err != nil {
		t.Fatalf("LoadObservation: %v", err)
	}
	if got.InstalledVersion != want.InstalledVersion || got.AvailableVersion != want.AvailableVersion || got.State != want.State || !got.LastSuccessfulCheck.Equal(want.LastSuccessfulCheck) {
		t.Fatalf("cached observation = %+v, want %+v", got, want)
	}
}

func TestObservationCacheRejectsSharedDirectoryOnRead(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "release-observation.json")
	if err := os.WriteFile(path, []byte(`{"state":"current"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(directory, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadObservation(path); err == nil {
		t.Fatal("LoadObservation accepted a group/world-readable cache directory")
	}
}

func TestObservationCacheRejectsLinkedOrSharedFiles(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "release-observation.json")
	if err := os.WriteFile(path, []byte(`{"state":"current"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadObservation(path); err == nil {
		t.Fatal("LoadObservation accepted a group/world-readable cache")
	}
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	linked := filepath.Join(directory, "linked.json")
	if err := os.Symlink(path, linked); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadObservation(linked); err == nil {
		t.Fatal("LoadObservation accepted a symlink")
	}
}
