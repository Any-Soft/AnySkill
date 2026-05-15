package app

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/anysoft/anyskill/internal/config"
	"github.com/anysoft/anyskill/internal/fsutil"
	"github.com/anysoft/anyskill/internal/registry"
	"github.com/anysoft/anyskill/internal/runtime"
	"github.com/anysoft/anyskill/internal/semver"
	"github.com/anysoft/anyskill/internal/state"
	"github.com/anysoft/anyskill/internal/treehash"
)

const Version = "0.1.0"

type RunConfig struct {
	Args    []string
	Stdout  io.Writer
	Stderr  io.Writer
	HomeDir string
	WorkDir string
}

type app struct {
	args    []string
	stdout  io.Writer
	stderr  io.Writer
	homeDir string
	workDir string
}

func Run(cfg RunConfig) int {
	a, err := newApp(cfg)
	if err != nil {
		fmt.Fprintln(cfg.Stderr, err)
		return 1
	}

	if err := a.run(); err != nil {
		fmt.Fprintln(a.stderr, err)
		return 1
	}
	return 0
}

func newApp(cfg RunConfig) (*app, error) {
	stdout := cfg.Stdout
	if stdout == nil {
		stdout = os.Stdout
	}
	stderr := cfg.Stderr
	if stderr == nil {
		stderr = os.Stderr
	}

	homeDir := cfg.HomeDir
	if homeDir == "" {
		var err error
		homeDir, err = os.UserHomeDir()
		if err != nil {
			return nil, err
		}
	}

	workDir := cfg.WorkDir
	if workDir == "" {
		var err error
		workDir, err = os.Getwd()
		if err != nil {
			return nil, err
		}
	}

	return &app{
		args:    cfg.Args,
		stdout:  stdout,
		stderr:  stderr,
		homeDir: homeDir,
		workDir: workDir,
	}, nil
}

func (a *app) run() error {
	if len(a.args) == 0 {
		return a.help()
	}

	switch a.args[0] {
	case "--help", "-h", "help":
		return a.help()
	case "--version", "version":
		fmt.Fprintln(a.stdout, Version)
		return nil
	case "config":
		return a.configCommand(a.args[1:])
	case "list":
		return a.listCommand(a.args[1:])
	case "install":
		return a.installCommand(a.args[1:])
	case "uninstall":
		return a.uninstallCommand(a.args[1:])
	case "sync":
		return a.syncCommand(a.args[1:])
	case "status":
		return a.statusCommand(a.args[1:])
	case "pin":
		return a.pinCommand(a.args[1:])
	case "diff":
		return a.diffCommand(a.args[1:])
	case "publish":
		return a.publishCommand(a.args[1:])
	case "doctor":
		return a.doctorCommand(a.args[1:])
	default:
		return fmt.Errorf("unknown command %q", a.args[0])
	}
}

func (a *app) help() error {
	fmt.Fprintln(a.stdout, `AnySkill manages shared agent skills for Codex, Claude, and Cursor.

Usage:
  anyskill config set repo <path>
  anyskill config get repo
  anyskill list [--tag ios]
  anyskill install <skill>[@version] [--runtime codex,claude,cursor]
  anyskill uninstall <skill> [--runtime codex,claude,cursor]
  anyskill sync
  anyskill status
  anyskill pin <skill>@<version>
  anyskill diff <skill> [--runtime cursor]
  anyskill publish <skill> --from <runtime> [--bump patch|minor|major] [--force]
  anyskill doctor`)
	return nil
}

func (a *app) configCommand(args []string) error {
	if len(args) < 2 {
		return errors.New("usage: anyskill config set repo <path> OR anyskill config get repo")
	}

	switch args[0] {
	case "set":
		if len(args) != 3 || args[1] != "repo" {
			return errors.New("usage: anyskill config set repo <path>")
		}
		repo, err := a.absolutePath(args[2])
		if err != nil {
			return err
		}
		if info, err := os.Stat(repo); err != nil {
			return fmt.Errorf("repo path %q is not accessible: %w", repo, err)
		} else if !info.IsDir() {
			return fmt.Errorf("repo path %q is not a directory", repo)
		}
		if err := config.Save(a.homeDir, config.Config{Repo: repo}); err != nil {
			return err
		}
		fmt.Fprintf(a.stdout, "skills repo set to %s\n", repo)
		return nil
	case "get":
		if len(args) != 2 || args[1] != "repo" {
			return errors.New("usage: anyskill config get repo")
		}
		cfg, err := config.Load(a.homeDir)
		if err != nil {
			return err
		}
		if cfg.Repo == "" {
			return errors.New("skills repo path is not configured")
		}
		fmt.Fprintln(a.stdout, cfg.Repo)
		return nil
	default:
		return fmt.Errorf("unknown config command %q", args[0])
	}
}

func (a *app) listCommand(args []string) error {
	fs := flag.NewFlagSet("list", flag.ContinueOnError)
	fs.SetOutput(a.stderr)
	tag := fs.String("tag", "", "filter by tag")
	if err := fs.Parse(args); err != nil {
		return err
	}

	reg, installed, err := a.registryAndState()
	if err != nil {
		return err
	}

	skills := reg.FilterByTag(*tag)
	if len(skills) == 0 {
		fmt.Fprintln(a.stdout, "no skills found")
		return nil
	}

	for _, skill := range skills {
		status := "available"
		if current, ok := installed.Skills[skill.ID]; ok {
			status = "installed " + current.Version
			if current.Pinned {
				status += " pinned"
			}
		}
		fmt.Fprintf(a.stdout, "%-24s %-8s %-18s %s\n", skill.ID, skill.Version, strings.Join(skill.Tags, ","), status)
	}
	return nil
}

func (a *app) installCommand(args []string) error {
	runtimeList, remaining, err := takeStringFlag(args, "runtime")
	if err != nil {
		return err
	}
	if err := rejectUnknownFlags(remaining); err != nil {
		return err
	}
	if len(remaining) != 1 {
		return errors.New("usage: anyskill install <skill>[@version] [--runtime codex,claude,cursor]")
	}

	skillID, requestedVersion, err := parseSkillSpec(remaining[0])
	if err != nil {
		return err
	}

	reg, installed, err := a.registryAndState()
	if err != nil {
		return err
	}
	skill, ok := reg.Find(skillID)
	if !ok {
		return fmt.Errorf("skill %q not found", skillID)
	}
	if requestedVersion != "" && requestedVersion != skill.Version.String() {
		return fmt.Errorf("skill %q is available at %s, not requested version %s", skillID, skill.Version, requestedVersion)
	}

	runtimes, err := requestedOrSupportedRuntimes(runtimeList, skill.Runtimes)
	if err != nil {
		return err
	}

	for _, runtimeName := range runtimes {
		target, err := runtime.TargetPath(a.homeDir, runtimeName, skill.ID)
		if err != nil {
			return err
		}
		if err := a.ensureInstallIsSafe(installed, skill.ID, runtimeName, target); err != nil {
			return err
		}
		if err := fsutil.CopyDir(skill.SourcePath, target); err != nil {
			return fmt.Errorf("install %s to %s: %w", skill.ID, runtimeName, err)
		}
		hash, err := treehash.Hash(target)
		if err != nil {
			return err
		}
		recordInstall(&installed, skill.ID, skill.Version.String(), runtimeName, target, hash)
		fmt.Fprintf(a.stdout, "installed %s@%s to %s\n", skill.ID, skill.Version, runtimeName)
	}

	return state.SaveInstalled(config.InstalledPath(a.homeDir), installed)
}

func (a *app) uninstallCommand(args []string) error {
	runtimeList, remaining, err := takeStringFlag(args, "runtime")
	if err != nil {
		return err
	}
	if err := rejectUnknownFlags(remaining); err != nil {
		return err
	}
	if len(remaining) != 1 {
		return errors.New("usage: anyskill uninstall <skill> [--runtime codex,claude,cursor]")
	}

	installed, err := state.LoadInstalled(config.InstalledPath(a.homeDir))
	if err != nil {
		return err
	}
	skill, ok := installed.Skills[remaining[0]]
	if !ok {
		return fmt.Errorf("skill %q is not installed", remaining[0])
	}

	runtimes, err := runtime.ParseList(runtimeList)
	if err != nil {
		return err
	}
	if len(runtimes) == 0 {
		for name := range skill.Runtimes {
			runtimes = append(runtimes, name)
		}
		sort.Strings(runtimes)
	}

	for _, runtimeName := range runtimes {
		rt, ok := skill.Runtimes[runtimeName]
		if !ok {
			continue
		}
		if err := os.RemoveAll(rt.Path); err != nil {
			return err
		}
		delete(skill.Runtimes, runtimeName)
		fmt.Fprintf(a.stdout, "uninstalled %s from %s\n", skill.ID, runtimeName)
	}
	if len(skill.Runtimes) == 0 {
		delete(installed.Skills, skill.ID)
	} else {
		installed.Skills[skill.ID] = skill
	}
	return state.SaveInstalled(config.InstalledPath(a.homeDir), installed)
}

func (a *app) syncCommand(args []string) error {
	if len(args) != 0 {
		return errors.New("usage: anyskill sync")
	}

	reg, installed, err := a.registryAndState()
	if err != nil {
		return err
	}
	if len(installed.Skills) == 0 {
		fmt.Fprintln(a.stdout, "no installed skills")
		return nil
	}

	changed := false
	for _, skillID := range sortedInstalledIDs(installed) {
		current := installed.Skills[skillID]
		available, ok := reg.Find(skillID)
		if !ok {
			fmt.Fprintf(a.stdout, "%s: not found in repo\n", skillID)
			continue
		}

		if current.Pinned {
			fmt.Fprintf(a.stdout, "%s: pinned at %s\n", skillID, current.Version)
			continue
		}

		currentVersion, err := semver.Parse(current.Version)
		if err != nil {
			return fmt.Errorf("%s installed version is invalid: %w", skillID, err)
		}
		if available.Version.Compare(currentVersion) <= 0 {
			if modified, err := hasLocalChanges(current); err != nil {
				return err
			} else if modified {
				fmt.Fprintf(a.stdout, "%s: locally modified\n", skillID)
			} else {
				fmt.Fprintf(a.stdout, "%s: current at %s\n", skillID, current.Version)
			}
			continue
		}

		modified, err := hasLocalChanges(current)
		if err != nil {
			return err
		}
		if modified {
			fmt.Fprintf(a.stdout, "%s: skipped local changes; repo has %s\n", skillID, available.Version)
			continue
		}

		for runtimeName, rt := range current.Runtimes {
			if err := fsutil.CopyDir(available.SourcePath, rt.Path); err != nil {
				return err
			}
			hash, err := treehash.Hash(rt.Path)
			if err != nil {
				return err
			}
			recordInstall(&installed, skillID, available.Version.String(), runtimeName, rt.Path, hash)
		}
		changed = true
		fmt.Fprintf(a.stdout, "%s: updated %s -> %s\n", skillID, current.Version, available.Version)
	}

	if changed {
		return state.SaveInstalled(config.InstalledPath(a.homeDir), installed)
	}
	return nil
}

func (a *app) statusCommand(args []string) error {
	if len(args) != 0 {
		return errors.New("usage: anyskill status")
	}

	reg, installed, err := a.registryAndState()
	if err != nil {
		return err
	}
	if len(installed.Skills) == 0 {
		fmt.Fprintln(a.stdout, "no installed skills")
		return nil
	}

	for _, id := range sortedInstalledIDs(installed) {
		current := installed.Skills[id]
		label := current.Version
		if current.Pinned {
			label += " pinned"
		}
		if available, ok := reg.Find(id); ok {
			if availableVersion, err := semver.Parse(current.Version); err == nil && available.Version.Compare(availableVersion) > 0 && !current.Pinned {
				label += " update available: " + available.Version.String()
			}
		} else {
			label += " missing from repo"
		}
		if modified, err := hasLocalChanges(current); err != nil {
			return err
		} else if modified {
			label += " locally modified"
		}
		fmt.Fprintf(a.stdout, "%-24s %s\n", id, label)
	}
	return nil
}

func (a *app) pinCommand(args []string) error {
	if len(args) != 1 {
		return errors.New("usage: anyskill pin <skill>@<version>")
	}
	skillID, version, err := parseSkillSpec(args[0])
	if err != nil {
		return err
	}
	if version == "" {
		return errors.New("usage: anyskill pin <skill>@<version>")
	}
	if _, err := semver.Parse(version); err != nil {
		return err
	}

	installed, err := state.LoadInstalled(config.InstalledPath(a.homeDir))
	if err != nil {
		return err
	}
	skill, ok := installed.Skills[skillID]
	if !ok {
		return fmt.Errorf("skill %q is not installed", skillID)
	}
	skill.Version = version
	skill.Pinned = true
	installed.Skills[skillID] = skill

	if err := state.SaveInstalled(config.InstalledPath(a.homeDir), installed); err != nil {
		return err
	}
	fmt.Fprintf(a.stdout, "%s pinned at %s\n", skillID, version)
	return nil
}

func (a *app) diffCommand(args []string) error {
	runtimeName, remaining, err := takeStringFlag(args, "runtime")
	if err != nil {
		return err
	}
	if err := rejectUnknownFlags(remaining); err != nil {
		return err
	}
	if len(remaining) != 1 {
		return errors.New("usage: anyskill diff <skill> [--runtime cursor]")
	}

	reg, installed, err := a.registryAndState()
	if err != nil {
		return err
	}
	skillID := remaining[0]
	shared, ok := reg.Find(skillID)
	if !ok {
		return fmt.Errorf("skill %q not found in repo", skillID)
	}
	current, ok := installed.Skills[skillID]
	if !ok {
		return fmt.Errorf("skill %q is not installed", skillID)
	}

	runtimeToDiff, err := chooseRuntime(current, runtimeName)
	if err != nil {
		return err
	}
	target := current.Runtimes[runtimeToDiff].Path
	out, code, err := runCommand(a.workDir, "diff", "-ruN", shared.SourcePath, target)
	if err != nil && code > 1 {
		return err
	}
	if strings.TrimSpace(out) == "" {
		fmt.Fprintf(a.stdout, "%s has no local changes in %s\n", skillID, runtimeToDiff)
		return nil
	}
	fmt.Fprint(a.stdout, out)
	return nil
}

func (a *app) publishCommand(args []string) error {
	fromRuntime, remaining, err := takeStringFlag(args, "from")
	if err != nil {
		return err
	}
	bump, remaining, err := takeStringFlag(remaining, "bump")
	if err != nil {
		return err
	}
	if bump == "" {
		bump = "patch"
	}
	force, remaining, err := takeBoolFlag(remaining, "force")
	if err != nil {
		return err
	}
	if err := rejectUnknownFlags(remaining); err != nil {
		return err
	}
	if len(remaining) != 1 || fromRuntime == "" {
		return errors.New("usage: anyskill publish <skill> --from <runtime> [--bump patch|minor|major] [--force]")
	}
	if !runtime.IsValid(fromRuntime) {
		return fmt.Errorf("unknown runtime %q", fromRuntime)
	}

	repoPath, err := config.RequireRepo(a.homeDir)
	if err != nil {
		return err
	}
	if !force {
		dirty, err := gitDirty(repoPath)
		if err != nil {
			return err
		}
		if dirty {
			return errors.New("configured skills repo has uncommitted changes; commit/stash them or pass --force")
		}
	}

	reg, installed, err := a.registryAndState()
	if err != nil {
		return err
	}
	skillID := remaining[0]
	shared, ok := reg.Find(skillID)
	if !ok {
		return fmt.Errorf("skill %q not found in repo", skillID)
	}
	current, ok := installed.Skills[skillID]
	if !ok {
		return fmt.Errorf("skill %q is not installed", skillID)
	}
	rt, ok := current.Runtimes[fromRuntime]
	if !ok {
		return fmt.Errorf("skill %q is not installed for %s", skillID, fromRuntime)
	}

	nextVersion, err := shared.Version.Bump(bump)
	if err != nil {
		return err
	}

	branch := fmt.Sprintf("anyskill/%s-%s", skillID, nextVersion)
	if err := gitCheckoutNewBranch(repoPath, branch); err != nil {
		return err
	}
	if err := fsutil.CopyDir(rt.Path, shared.SourcePath); err != nil {
		return err
	}
	if err := registry.UpdateManifestVersion(shared.SourcePath, nextVersion); err != nil {
		return err
	}
	if err := gitCommit(repoPath, shared.SourcePath, fmt.Sprintf("Update %s to %s", skillID, nextVersion)); err != nil {
		return err
	}

	if _, err := exec.LookPath("gh"); err == nil {
		out, code, err := runCommand(repoPath, "gh", "pr", "create", "--fill")
		if err != nil {
			fmt.Fprintf(a.stdout, "published branch %s, but gh pr create failed: %s\n", branch, strings.TrimSpace(out))
			return fmt.Errorf("gh pr create failed with exit code %d: %w", code, err)
		}
		fmt.Fprint(a.stdout, out)
		return nil
	}

	fmt.Fprintf(a.stdout, "published %s@%s on branch %s; install GitHub CLI to open PRs automatically\n", skillID, nextVersion, branch)
	return nil
}

func (a *app) doctorCommand(args []string) error {
	if len(args) != 0 {
		return errors.New("usage: anyskill doctor")
	}

	ok := true
	exe, _ := os.Executable()
	exeDir := filepath.Dir(exe)
	if dirInPath(exeDir) {
		fmt.Fprintf(a.stdout, "ok   binary directory on PATH: %s\n", exeDir)
	} else {
		ok = false
		fmt.Fprintf(a.stdout, "warn binary directory is not on PATH: %s\n", exeDir)
		fmt.Fprintln(a.stdout, "     add this to your shell profile: export PATH=\"$HOME/.anyskill/bin:$PATH\"")
	}

	cfg, err := config.Load(a.homeDir)
	if err != nil {
		return err
	}
	if cfg.Repo == "" {
		ok = false
		fmt.Fprintln(a.stdout, "fail skills repo not configured; run `anyskill config set repo <path>`")
	} else if info, err := os.Stat(cfg.Repo); err != nil || !info.IsDir() {
		ok = false
		fmt.Fprintf(a.stdout, "fail skills repo path is not accessible: %s\n", cfg.Repo)
	} else {
		fmt.Fprintf(a.stdout, "ok   skills repo: %s\n", cfg.Repo)
		if _, err := registry.LoadRepository(cfg.Repo); err != nil {
			ok = false
			fmt.Fprintf(a.stdout, "fail skills registry: %v\n", err)
		} else {
			fmt.Fprintln(a.stdout, "ok   skills registry parses")
		}
	}

	for _, name := range runtime.All() {
		base, err := runtime.TargetPath(a.homeDir, name, ".doctor")
		if err != nil {
			return err
		}
		fmt.Fprintf(a.stdout, "ok   %s target root: %s\n", name, filepath.Dir(base))
	}

	if !ok {
		return errors.New("doctor found problems")
	}
	return nil
}

func (a *app) registryAndState() (registry.Registry, state.InstalledState, error) {
	repo, err := config.RequireRepo(a.homeDir)
	if err != nil {
		return registry.Registry{}, state.InstalledState{}, err
	}
	reg, err := registry.LoadRepository(repo)
	if err != nil {
		return registry.Registry{}, state.InstalledState{}, err
	}
	installed, err := state.LoadInstalled(config.InstalledPath(a.homeDir))
	if err != nil {
		return registry.Registry{}, state.InstalledState{}, err
	}
	return reg, installed, nil
}

func (a *app) ensureInstallIsSafe(installed state.InstalledState, skillID string, runtimeName string, target string) error {
	if _, err := os.Stat(target); os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}

	skill, ok := installed.Skills[skillID]
	if !ok {
		return fmt.Errorf("target %q already exists but is not managed by AnySkill", target)
	}
	rt, ok := skill.Runtimes[runtimeName]
	if !ok {
		return fmt.Errorf("target %q already exists but %s is not managed for %s", target, runtimeName, skillID)
	}
	currentHash, err := treehash.Hash(target)
	if err != nil {
		return err
	}
	if currentHash != rt.Hash {
		return fmt.Errorf("%s for %s has local changes; run `anyskill diff %s --runtime %s` before reinstalling", skillID, runtimeName, skillID, runtimeName)
	}
	return nil
}

func (a *app) absolutePath(raw string) (string, error) {
	if filepath.IsAbs(raw) {
		return filepath.Clean(raw), nil
	}
	return filepath.Abs(filepath.Join(a.workDir, raw))
}

func parseSkillSpec(raw string) (string, string, error) {
	skillID, version, hasVersion := strings.Cut(raw, "@")
	if skillID == "" {
		return "", "", errors.New("skill id is required")
	}
	if hasVersion {
		if _, err := semver.Parse(version); err != nil {
			return "", "", err
		}
	}
	return skillID, version, nil
}

func takeStringFlag(args []string, name string) (string, []string, error) {
	long := "--" + name
	withValue := long + "="
	remaining := make([]string, 0, len(args))
	value := ""

	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == long:
			if i+1 >= len(args) {
				return "", nil, fmt.Errorf("%s requires a value", long)
			}
			value = args[i+1]
			i++
		case strings.HasPrefix(arg, withValue):
			value = strings.TrimPrefix(arg, withValue)
		default:
			remaining = append(remaining, arg)
		}
	}

	return value, remaining, nil
}

func takeBoolFlag(args []string, name string) (bool, []string, error) {
	long := "--" + name
	remaining := make([]string, 0, len(args))
	value := false

	for _, arg := range args {
		switch {
		case arg == long:
			value = true
		case strings.HasPrefix(arg, long+"="):
			raw := strings.TrimPrefix(arg, long+"=")
			parsed, err := strconv.ParseBool(raw)
			if err != nil {
				return false, nil, fmt.Errorf("%s expects true or false", long)
			}
			value = parsed
		default:
			remaining = append(remaining, arg)
		}
	}

	return value, remaining, nil
}

func rejectUnknownFlags(args []string) error {
	for _, arg := range args {
		if strings.HasPrefix(arg, "-") {
			return fmt.Errorf("unknown flag %q", arg)
		}
	}
	return nil
}

func requestedOrSupportedRuntimes(raw string, supported []string) ([]string, error) {
	requested, err := runtime.ParseList(raw)
	if err != nil {
		return nil, err
	}
	if len(requested) == 0 {
		requested = append([]string(nil), supported...)
	}
	if len(requested) == 0 {
		return nil, errors.New("skill does not declare supported runtimes and no --runtime was provided")
	}

	supportedSet := map[string]bool{}
	for _, name := range supported {
		supportedSet[name] = true
	}
	for _, name := range requested {
		if len(supportedSet) > 0 && !supportedSet[name] {
			return nil, fmt.Errorf("skill does not support runtime %q", name)
		}
	}
	return requested, nil
}

func recordInstall(installed *state.InstalledState, skillID string, version string, runtimeName string, path string, hash string) {
	if installed.Skills == nil {
		installed.Skills = map[string]state.SkillState{}
	}
	skill := installed.Skills[skillID]
	if skill.ID == "" {
		skill.ID = skillID
	}
	skill.Version = version
	if skill.Runtimes == nil {
		skill.Runtimes = map[string]state.RuntimeState{}
	}
	skill.Runtimes[runtimeName] = state.RuntimeState{Path: path, Hash: hash}
	installed.Skills[skillID] = skill
}

func sortedInstalledIDs(installed state.InstalledState) []string {
	ids := make([]string, 0, len(installed.Skills))
	for id := range installed.Skills {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

func hasLocalChanges(skill state.SkillState) (bool, error) {
	for runtimeName, rt := range skill.Runtimes {
		hash, err := treehash.Hash(rt.Path)
		if err != nil {
			if os.IsNotExist(err) {
				return true, nil
			}
			return false, fmt.Errorf("hash %s install for %s: %w", runtimeName, skill.ID, err)
		}
		if hash != rt.Hash {
			return true, nil
		}
	}
	return false, nil
}

func chooseRuntime(skill state.SkillState, requested string) (string, error) {
	if requested != "" {
		if _, ok := skill.Runtimes[requested]; !ok {
			return "", fmt.Errorf("skill %q is not installed for %s", skill.ID, requested)
		}
		return requested, nil
	}
	if len(skill.Runtimes) == 1 {
		for name := range skill.Runtimes {
			return name, nil
		}
	}
	names := make([]string, 0, len(skill.Runtimes))
	for name := range skill.Runtimes {
		names = append(names, name)
	}
	sort.Strings(names)
	return "", fmt.Errorf("skill %q is installed for multiple runtimes (%s); pass --runtime", skill.ID, strings.Join(names, ","))
}

func gitDirty(repoPath string) (bool, error) {
	out, code, err := runCommand(repoPath, "git", "status", "--short")
	if err != nil {
		return false, fmt.Errorf("git status failed with exit code %d: %w", code, err)
	}
	return strings.TrimSpace(out) != "", nil
}

func gitCheckoutNewBranch(repoPath string, branch string) error {
	_, code, err := runCommand(repoPath, "git", "checkout", "-b", branch)
	if err != nil {
		return fmt.Errorf("git checkout -b %s failed with exit code %d: %w", branch, code, err)
	}
	return nil
}

func gitCommit(repoPath string, skillPath string, message string) error {
	_, code, err := runCommand(repoPath, "git", "add", skillPath)
	if err != nil {
		return fmt.Errorf("git add failed with exit code %d: %w", code, err)
	}
	_, code, err = runCommand(repoPath, "git", "commit", "-m", message)
	if err != nil {
		return fmt.Errorf("git commit failed with exit code %d: %w", code, err)
	}
	return nil
}

func runCommand(dir string, name string, args ...string) (string, int, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	if err == nil {
		return out.String(), 0, nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return out.String(), exitErr.ExitCode(), err
	}
	return out.String(), 1, err
}

func dirInPath(dir string) bool {
	for _, candidate := range filepath.SplitList(os.Getenv("PATH")) {
		if filepath.Clean(candidate) == filepath.Clean(dir) {
			return true
		}
	}
	return false
}
