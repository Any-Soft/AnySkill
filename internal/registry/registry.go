package registry

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/anysoft/anyskill/internal/semver"
	"github.com/anysoft/anyskill/internal/tomlmini"
)

type Registry struct {
	RepoPath string
	Skills   []Skill
}

type Skill struct {
	ID          string
	Name        string
	Version     semver.Version
	Description string
	Tags        []string
	Owners      []string
	Runtimes    []string
	SourcePath  string
}

func LoadRepository(repoPath string) (Registry, error) {
	skillsDir := filepath.Join(repoPath, "skills")
	entries, err := os.ReadDir(skillsDir)
	if err != nil {
		return Registry{}, fmt.Errorf("read skills directory %q: %w", skillsDir, err)
	}

	reg := Registry{RepoPath: repoPath}
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		skill, err := loadSkill(filepath.Join(skillsDir, entry.Name()))
		if err != nil {
			return Registry{}, err
		}
		reg.Skills = append(reg.Skills, skill)
	}

	sort.Slice(reg.Skills, func(i, j int) bool {
		return reg.Skills[i].ID < reg.Skills[j].ID
	})

	return reg, nil
}

func (r Registry) Find(id string) (Skill, bool) {
	for _, skill := range r.Skills {
		if skill.ID == id {
			return skill, true
		}
	}
	return Skill{}, false
}

func (r Registry) FilterByTag(tag string) []Skill {
	if tag == "" {
		return append([]Skill(nil), r.Skills...)
	}

	var filtered []Skill
	for _, skill := range r.Skills {
		for _, candidate := range skill.Tags {
			if candidate == tag {
				filtered = append(filtered, skill)
				break
			}
		}
	}
	return filtered
}

func UpdateManifestVersion(skillPath string, version semver.Version) error {
	manifestPath := filepath.Join(skillPath, "anyskill.toml")
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return err
	}

	lines := strings.Split(string(data), "\n")
	replaced := false
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "version") {
			prefix := line[:strings.Index(line, "version")]
			lines[i] = fmt.Sprintf("%sversion = %q", prefix, version.String())
			replaced = true
			break
		}
	}
	if !replaced {
		lines = append(lines, fmt.Sprintf("version = %q", version.String()))
	}

	return os.WriteFile(manifestPath, []byte(strings.Join(lines, "\n")), 0o644)
}

func loadSkill(skillPath string) (Skill, error) {
	manifestPath := filepath.Join(skillPath, "anyskill.toml")
	doc, err := tomlmini.ParseFile(manifestPath)
	if err != nil {
		return Skill{}, fmt.Errorf("parse %q: %w", manifestPath, err)
	}

	id := doc.StringValue("id")
	if id == "" {
		id = filepath.Base(skillPath)
	}

	version, err := semver.Parse(doc.StringValue("version"))
	if err != nil {
		return Skill{}, fmt.Errorf("%s: %w", manifestPath, err)
	}

	if _, err := os.Stat(filepath.Join(skillPath, "SKILL.md")); err != nil {
		return Skill{}, fmt.Errorf("%s: missing SKILL.md: %w", skillPath, err)
	}

	return Skill{
		ID:          id,
		Name:        firstNonEmpty(doc.StringValue("name"), id),
		Version:     version,
		Description: doc.StringValue("description"),
		Tags:        doc.ArrayValue("tags"),
		Owners:      doc.ArrayValue("owners"),
		Runtimes:    doc.ArrayValue("runtimes"),
		SourcePath:  skillPath,
	}, nil
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
