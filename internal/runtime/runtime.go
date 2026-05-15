package runtime

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

var targets = map[string][]string{
	"codex":  {".agents", "skills"},
	"claude": {".claude", "skills"},
	"cursor": {".cursor", "skills"},
}

func All() []string {
	names := make([]string, 0, len(targets))
	for name := range targets {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func IsValid(name string) bool {
	_, ok := targets[name]
	return ok
}

func ParseList(raw string) ([]string, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}

	seen := map[string]bool{}
	var runtimes []string
	for _, part := range strings.Split(raw, ",") {
		name := strings.TrimSpace(part)
		if name == "" {
			continue
		}
		if !IsValid(name) {
			return nil, fmt.Errorf("unknown runtime %q: expected one of %s", name, strings.Join(All(), ","))
		}
		if !seen[name] {
			seen[name] = true
			runtimes = append(runtimes, name)
		}
	}
	return runtimes, nil
}

func TargetPath(homeDir string, runtimeName string, skillID string) (string, error) {
	base, ok := targets[runtimeName]
	if !ok {
		return "", fmt.Errorf("unknown runtime %q: expected one of %s", runtimeName, strings.Join(All(), ","))
	}

	parts := append([]string{homeDir}, base...)
	parts = append(parts, skillID)
	return filepath.Join(parts...), nil
}
