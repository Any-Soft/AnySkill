package state

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInstalledStateRoundTripPreservesPinsAndRuntimeHashes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "installed.toml")
	original := InstalledState{
		Skills: map[string]SkillState{
			"ios-debugging": {
				ID:      "ios-debugging",
				Version: "1.4.0",
				Pinned:  true,
				Runtimes: map[string]RuntimeState{
					"cursor": {Path: "/tmp/cursor/ios-debugging", Hash: "abc123"},
				},
			},
		},
	}

	if err := SaveInstalled(path, original); err != nil {
		t.Fatalf("SaveInstalled returned error: %v", err)
	}

	loaded, err := LoadInstalled(path)
	if err != nil {
		t.Fatalf("LoadInstalled returned error: %v", err)
	}

	skill := loaded.Skills["ios-debugging"]
	if !skill.Pinned {
		t.Fatal("expected pinned flag to round trip")
	}
	if skill.Runtimes["cursor"].Hash != "abc123" {
		t.Fatalf("hash = %q, want abc123", skill.Runtimes["cursor"].Hash)
	}
}

func TestLoadInstalledReturnsEmptyStateWhenFileIsMissing(t *testing.T) {
	loaded, err := LoadInstalled(filepath.Join(t.TempDir(), "missing.toml"))
	if err != nil {
		t.Fatalf("LoadInstalled returned error: %v", err)
	}
	if len(loaded.Skills) != 0 {
		t.Fatalf("expected empty state, got %#v", loaded.Skills)
	}
}

func TestSaveInstalledCreatesParentDirectory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "installed.toml")
	if err := SaveInstalled(path, InstalledState{Skills: map[string]SkillState{}}); err != nil {
		t.Fatalf("SaveInstalled returned error: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("expected state file to exist: %v", err)
	}
}
