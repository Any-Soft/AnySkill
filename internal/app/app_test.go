package app

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallCopiesOnlySelectedSkillToRequestedRuntime(t *testing.T) {
	env := newTestEnv(t)
	writeSkill(t, env.Repo, "ios-debugging", `id = "ios-debugging"
version = "1.4.0"
description = "Debug iOS"
tags = ["ios"]
runtimes = ["cursor", "codex"]
`, "# iOS Debugging\n")
	writeSkill(t, env.Repo, "react-testing", `id = "react-testing"
version = "1.0.0"
description = "React"
tags = ["frontend"]
runtimes = ["cursor"]
`, "# React Testing\n")

	runOK(t, env, "config", "set", "repo", env.Repo)
	runOK(t, env, "install", "ios-debugging", "--runtime", "cursor")

	assertFileContains(t, filepath.Join(env.Home, ".cursor", "skills", "ios-debugging", "SKILL.md"), "iOS Debugging")
	assertMissing(t, filepath.Join(env.Home, ".cursor", "skills", "react-testing"))
	assertMissing(t, filepath.Join(env.Home, ".agents", "skills", "ios-debugging"))
}

func TestSyncSkipsLocallyModifiedInstalledSkill(t *testing.T) {
	env := newTestEnv(t)
	writeSkill(t, env.Repo, "ios-debugging", `id = "ios-debugging"
version = "1.4.0"
description = "Debug iOS"
tags = ["ios"]
runtimes = ["cursor"]
`, "# v1\n")

	runOK(t, env, "config", "set", "repo", env.Repo)
	runOK(t, env, "install", "ios-debugging", "--runtime", "cursor")

	installedPath := filepath.Join(env.Home, ".cursor", "skills", "ios-debugging", "SKILL.md")
	if err := os.WriteFile(installedPath, []byte("# local edit\n"), 0o644); err != nil {
		t.Fatalf("WriteFile local edit returned error: %v", err)
	}

	writeSkill(t, env.Repo, "ios-debugging", `id = "ios-debugging"
version = "1.5.0"
description = "Debug iOS"
tags = ["ios"]
runtimes = ["cursor"]
`, "# v2\n")

	code, stdout, stderr := run(env, "sync")
	if code != 0 {
		t.Fatalf("sync code = %d stdout=%q stderr=%q", code, stdout, stderr)
	}
	assertFileContains(t, installedPath, "local edit")
	if !strings.Contains(stdout, "skipped local changes") {
		t.Fatalf("sync stdout = %q, want skipped local changes", stdout)
	}
}

func TestPinnedSkillDoesNotUpgradeOnSync(t *testing.T) {
	env := newTestEnv(t)
	writeSkill(t, env.Repo, "ios-debugging", `id = "ios-debugging"
version = "1.4.0"
description = "Debug iOS"
tags = ["ios"]
runtimes = ["cursor"]
`, "# v1\n")

	runOK(t, env, "config", "set", "repo", env.Repo)
	runOK(t, env, "install", "ios-debugging", "--runtime", "cursor")
	runOK(t, env, "pin", "ios-debugging@1.4.0")

	writeSkill(t, env.Repo, "ios-debugging", `id = "ios-debugging"
version = "1.5.0"
description = "Debug iOS"
tags = ["ios"]
runtimes = ["cursor"]
`, "# v2\n")

	runOK(t, env, "sync")
	assertFileContains(t, filepath.Join(env.Home, ".cursor", "skills", "ios-debugging", "SKILL.md"), "# v1")
}

func TestSyncFromProductRepoLeavesGitStatusClean(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}

	env := newTestEnv(t)
	writeSkill(t, env.Repo, "ios-debugging", `id = "ios-debugging"
version = "1.0.0"
description = "Debug iOS"
tags = ["ios"]
runtimes = ["cursor"]
`, "# iOS\n")

	productRepo := filepath.Join(t.TempDir(), "ios-app")
	if err := os.MkdirAll(productRepo, 0o755); err != nil {
		t.Fatalf("MkdirAll product repo returned error: %v", err)
	}
	git(t, productRepo, "init")
	git(t, productRepo, "config", "user.email", "test@example.com")
	git(t, productRepo, "config", "user.name", "Test User")
	if err := os.WriteFile(filepath.Join(productRepo, "README.md"), []byte("ios app\n"), 0o644); err != nil {
		t.Fatalf("WriteFile README returned error: %v", err)
	}
	git(t, productRepo, "add", "README.md")
	git(t, productRepo, "commit", "-m", "init")

	env.WorkDir = productRepo
	runOK(t, env, "config", "set", "repo", env.Repo)
	runOK(t, env, "install", "ios-debugging", "--runtime", "cursor")
	runOK(t, env, "sync")

	out := git(t, productRepo, "status", "--short")
	if strings.TrimSpace(out) != "" {
		t.Fatalf("product repo dirty after sync: %q", out)
	}
}

func TestPublishRefusesDirtyConfiguredRepo(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}

	env := newTestEnv(t)
	writeSkill(t, env.Repo, "ios-debugging", `id = "ios-debugging"
version = "1.0.0"
description = "Debug iOS"
tags = ["ios"]
runtimes = ["cursor"]
`, "# iOS\n")
	git(t, env.Repo, "init")
	git(t, env.Repo, "config", "user.email", "test@example.com")
	git(t, env.Repo, "config", "user.name", "Test User")
	git(t, env.Repo, "add", ".")
	git(t, env.Repo, "commit", "-m", "init")
	if err := os.WriteFile(filepath.Join(env.Repo, "DIRTY.md"), []byte("dirty\n"), 0o644); err != nil {
		t.Fatalf("WriteFile dirty marker returned error: %v", err)
	}

	runOK(t, env, "config", "set", "repo", env.Repo)
	runOK(t, env, "install", "ios-debugging", "--runtime", "cursor")

	code, _, stderr := run(env, "publish", "ios-debugging", "--from", "cursor")
	if code == 0 {
		t.Fatalf("expected publish to fail for dirty repo")
	}
	if !strings.Contains(stderr, "uncommitted changes") {
		t.Fatalf("stderr = %q, want uncommitted changes", stderr)
	}
}

type testEnv struct {
	Home    string
	Repo    string
	WorkDir string
}

func newTestEnv(t *testing.T) testEnv {
	t.Helper()
	root := t.TempDir()
	repo := filepath.Join(root, "company-skills")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatalf("MkdirAll repo returned error: %v", err)
	}
	return testEnv{Home: filepath.Join(root, "home"), Repo: repo, WorkDir: root}
}

func runOK(t *testing.T, env testEnv, args ...string) string {
	t.Helper()
	code, stdout, stderr := run(env, args...)
	if code != 0 {
		t.Fatalf("Run(%v) code = %d stdout=%q stderr=%q", args, code, stdout, stderr)
	}
	return stdout
}

func run(env testEnv, args ...string) (int, string, string) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	code := Run(RunConfig{
		Args:    args,
		Stdout:  &stdout,
		Stderr:  &stderr,
		HomeDir: env.Home,
		WorkDir: env.WorkDir,
	})
	return code, stdout.String(), stderr.String()
}

func writeSkill(t *testing.T, repo string, id string, manifest string, skill string) {
	t.Helper()
	dir := filepath.Join(repo, "skills", id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("MkdirAll skill returned error: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "anyskill.toml"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("WriteFile manifest returned error: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(skill), 0o644); err != nil {
		t.Fatalf("WriteFile skill returned error: %v", err)
	}
}

func assertFileContains(t *testing.T, path string, want string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(%q) returned error: %v", path, err)
	}
	if !strings.Contains(string(data), want) {
		t.Fatalf("%q contents = %q, want substring %q", path, string(data), want)
	}
}

func assertMissing(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); err == nil {
		t.Fatalf("expected %q to be missing", path)
	} else if !os.IsNotExist(err) {
		t.Fatalf("Stat(%q) returned unexpected error: %v", path, err)
	}
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, out)
	}
	return string(out)
}
