package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/anysoft/anyskill/internal/tomlmini"
)

type Config struct {
	Repo string
}

func ConfigPath(homeDir string) string {
	return filepath.Join(homeDir, ".anyskill", "config.toml")
}

func InstalledPath(homeDir string) string {
	return filepath.Join(homeDir, ".anyskill", "installed.toml")
}

func Load(homeDir string) (Config, error) {
	path := ConfigPath(homeDir)
	doc, err := tomlmini.ParseFile(path)
	if os.IsNotExist(err) {
		return Config{}, nil
	}
	if err != nil {
		return Config{}, err
	}
	return Config{Repo: doc.StringValue("repo")}, nil
}

func Save(homeDir string, cfg Config) error {
	path := ConfigPath(homeDir)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}

	var b strings.Builder
	b.WriteString("# Managed by AnySkill.\n")
	b.WriteString("repo = ")
	b.WriteString(strconv.Quote(cfg.Repo))
	b.WriteString("\n")

	return os.WriteFile(path, []byte(b.String()), 0o644)
}

func RequireRepo(homeDir string) (string, error) {
	cfg, err := Load(homeDir)
	if err != nil {
		return "", err
	}
	if cfg.Repo == "" {
		return "", fmt.Errorf("skills repo path is not configured; run `anyskill config set repo <path>`")
	}
	return cfg.Repo, nil
}
