package registry

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadRepositoryReadsSkillMetadata(t *testing.T) {
	repo := t.TempDir()
	writeSkill(t, repo, "ios-debugging", `id = "ios-debugging"
name = "iOS Debugging"
version = "1.4.0"
description = "Debug iOS simulator and Xcode issues"
tags = ["ios", "xcode"]
owners = ["mobile-platform"]
runtimes = ["codex", "claude", "cursor"]
`)

	reg, err := LoadRepository(repo)
	if err != nil {
		t.Fatalf("LoadRepository returned error: %v", err)
	}

	skill, ok := reg.Find("ios-debugging")
	if !ok {
		t.Fatal("expected ios-debugging to be found")
	}
	if skill.Version.String() != "1.4.0" {
		t.Fatalf("version = %s, want 1.4.0", skill.Version)
	}
	if skill.SourcePath != filepath.Join(repo, "skills", "ios-debugging") {
		t.Fatalf("SourcePath = %q", skill.SourcePath)
	}
	if len(skill.Runtimes) != 3 || skill.Runtimes[2] != "cursor" {
		t.Fatalf("Runtimes = %#v, want codex/claude/cursor", skill.Runtimes)
	}
}

func TestLoadRepositoryFiltersByTag(t *testing.T) {
	repo := t.TempDir()
	writeSkill(t, repo, "ios-debugging", `id = "ios-debugging"
version = "1.0.0"
description = "iOS"
tags = ["ios"]
runtimes = ["cursor"]
`)
	writeSkill(t, repo, "react-testing", `id = "react-testing"
version = "1.0.0"
description = "React"
tags = ["frontend"]
runtimes = ["cursor"]
`)

	reg, err := LoadRepository(repo)
	if err != nil {
		t.Fatalf("LoadRepository returned error: %v", err)
	}

	got := reg.FilterByTag("ios")
	if len(got) != 1 || got[0].ID != "ios-debugging" {
		t.Fatalf("FilterByTag returned %#v, want only ios-debugging", got)
	}
}

func writeSkill(t *testing.T, repo string, id string, manifest string) {
	t.Helper()
	dir := filepath.Join(repo, "skills", id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("MkdirAll returned error: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "anyskill.toml"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("WriteFile manifest returned error: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("# "+id+"\n"), 0o644); err != nil {
		t.Fatalf("WriteFile SKILL.md returned error: %v", err)
	}
}
