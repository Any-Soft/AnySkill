package state

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

type InstalledState struct {
	Skills map[string]SkillState
}

type SkillState struct {
	ID       string
	Version  string
	Pinned   bool
	Runtimes map[string]RuntimeState
}

type RuntimeState struct {
	Path string
	Hash string
}

func Empty() InstalledState {
	return InstalledState{Skills: map[string]SkillState{}}
}

func LoadInstalled(path string) (InstalledState, error) {
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return Empty(), nil
	}
	if err != nil {
		return InstalledState{}, err
	}
	defer f.Close()

	state := Empty()
	var current *SkillState

	scanner := bufio.NewScanner(f)
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := stripComment(strings.TrimSpace(scanner.Text()))
		if line == "" {
			continue
		}
		if line == "[[skills]]" {
			if current != nil {
				state.Skills[current.ID] = *current
			}
			current = &SkillState{Runtimes: map[string]RuntimeState{}}
			continue
		}
		if current == nil {
			return InstalledState{}, fmt.Errorf("%s:%d: key outside [[skills]] block", path, lineNo)
		}

		key, raw, ok := strings.Cut(line, "=")
		if !ok {
			return InstalledState{}, fmt.Errorf("%s:%d: expected key = value", path, lineNo)
		}
		key = strings.TrimSpace(key)
		raw = strings.TrimSpace(raw)

		switch {
		case key == "id":
			value, err := strconv.Unquote(raw)
			if err != nil {
				return InstalledState{}, fmt.Errorf("%s:%d: %w", path, lineNo, err)
			}
			current.ID = value
		case key == "version":
			value, err := strconv.Unquote(raw)
			if err != nil {
				return InstalledState{}, fmt.Errorf("%s:%d: %w", path, lineNo, err)
			}
			current.Version = value
		case key == "pinned":
			current.Pinned = raw == "true"
		case strings.HasPrefix(key, "runtime."):
			if err := parseRuntimeKey(current, key, raw); err != nil {
				return InstalledState{}, fmt.Errorf("%s:%d: %w", path, lineNo, err)
			}
		default:
			return InstalledState{}, fmt.Errorf("%s:%d: unknown key %q", path, lineNo, key)
		}
	}
	if err := scanner.Err(); err != nil {
		return InstalledState{}, err
	}
	if current != nil {
		state.Skills[current.ID] = *current
	}
	delete(state.Skills, "")
	return state, nil
}

func SaveInstalled(path string, installed InstalledState) error {
	if installed.Skills == nil {
		installed.Skills = map[string]SkillState{}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}

	var b strings.Builder
	b.WriteString("# Managed by AnySkill.\n")

	skillIDs := sortedSkillIDs(installed)
	for _, id := range skillIDs {
		skill := installed.Skills[id]
		b.WriteString("\n[[skills]]\n")
		writeString(&b, "id", skill.ID)
		writeString(&b, "version", skill.Version)
		b.WriteString("pinned = ")
		if skill.Pinned {
			b.WriteString("true\n")
		} else {
			b.WriteString("false\n")
		}

		runtimeNames := sortedRuntimeNames(skill)
		for _, name := range runtimeNames {
			rt := skill.Runtimes[name]
			writeString(&b, "runtime."+name+".path", rt.Path)
			writeString(&b, "runtime."+name+".hash", rt.Hash)
		}
	}

	return os.WriteFile(path, []byte(b.String()), 0o644)
}

func parseRuntimeKey(skill *SkillState, key string, raw string) error {
	parts := strings.Split(key, ".")
	if len(parts) != 3 {
		return fmt.Errorf("invalid runtime key %q", key)
	}
	value, err := strconv.Unquote(raw)
	if err != nil {
		return err
	}

	name := parts[1]
	rt := skill.Runtimes[name]
	switch parts[2] {
	case "path":
		rt.Path = value
	case "hash":
		rt.Hash = value
	default:
		return fmt.Errorf("invalid runtime field %q", parts[2])
	}
	skill.Runtimes[name] = rt
	return nil
}

func sortedSkillIDs(installed InstalledState) []string {
	ids := make([]string, 0, len(installed.Skills))
	for id := range installed.Skills {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

func sortedRuntimeNames(skill SkillState) []string {
	names := make([]string, 0, len(skill.Runtimes))
	for name := range skill.Runtimes {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func writeString(b *strings.Builder, key string, value string) {
	b.WriteString(key)
	b.WriteString(" = ")
	b.WriteString(strconv.Quote(value))
	b.WriteString("\n")
}

func stripComment(line string) string {
	inString := false
	escaped := false
	for i, r := range line {
		if escaped {
			escaped = false
			continue
		}
		if r == '\\' && inString {
			escaped = true
			continue
		}
		if r == '"' {
			inString = !inString
			continue
		}
		if r == '#' && !inString {
			return strings.TrimSpace(line[:i])
		}
	}
	return line
}
