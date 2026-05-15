package treehash

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHashChangesWhenFileContentsChange(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "SKILL.md"), "before\n")

	first, err := Hash(root)
	if err != nil {
		t.Fatalf("Hash returned error: %v", err)
	}

	writeFile(t, filepath.Join(root, "SKILL.md"), "after\n")

	second, err := Hash(root)
	if err != nil {
		t.Fatalf("Hash returned error: %v", err)
	}

	if first == second {
		t.Fatal("expected hash to change after file contents changed")
	}
}

func TestHashIgnoresDotDSStore(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "SKILL.md"), "same\n")

	first, err := Hash(root)
	if err != nil {
		t.Fatalf("Hash returned error: %v", err)
	}

	writeFile(t, filepath.Join(root, ".DS_Store"), "ignored\n")

	second, err := Hash(root)
	if err != nil {
		t.Fatalf("Hash returned error: %v", err)
	}

	if first != second {
		t.Fatal("expected hash to ignore .DS_Store")
	}
}

func writeFile(t *testing.T, path string, contents string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("MkdirAll returned error: %v", err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatalf("WriteFile returned error: %v", err)
	}
}
