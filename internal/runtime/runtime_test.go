package runtime

import (
	"path/filepath"
	"testing"
)

func TestTargetsUseUserLevelSkillDirectories(t *testing.T) {
	home := t.TempDir()

	tests := map[string]string{
		"codex":  filepath.Join(home, ".agents", "skills", "ios-debugging"),
		"claude": filepath.Join(home, ".claude", "skills", "ios-debugging"),
		"cursor": filepath.Join(home, ".cursor", "skills", "ios-debugging"),
	}

	for name, want := range tests {
		target, err := TargetPath(home, name, "ios-debugging")
		if err != nil {
			t.Fatalf("TargetPath(%q) returned error: %v", name, err)
		}
		if target != want {
			t.Fatalf("TargetPath(%q) = %q, want %q", name, target, want)
		}
	}
}

func TestParseRuntimeListRejectsUnknownRuntime(t *testing.T) {
	if _, err := ParseList("codex,unknown"); err == nil {
		t.Fatal("expected unknown runtime to return an error")
	}
}
