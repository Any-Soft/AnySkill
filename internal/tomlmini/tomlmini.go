package tomlmini

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Document map[string]Value

type Value struct {
	String string
	Bool   bool
	Array  []string
	Kind   Kind
}

type Kind int

const (
	String Kind = iota
	Bool
	Array
)

func ParseFile(path string) (Document, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	doc := Document{}
	scanner := bufio.NewScanner(f)
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := stripComment(strings.TrimSpace(scanner.Text()))
		if line == "" || strings.HasPrefix(line, "[") {
			continue
		}

		key, value, ok := strings.Cut(line, "=")
		if !ok {
			return nil, fmt.Errorf("%s:%d: expected key = value", path, lineNo)
		}

		parsed, err := parseValue(strings.TrimSpace(value))
		if err != nil {
			return nil, fmt.Errorf("%s:%d: %w", path, lineNo, err)
		}
		doc[strings.TrimSpace(key)] = parsed
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return doc, nil
}

func (d Document) StringValue(key string) string {
	v, ok := d[key]
	if !ok || v.Kind != String {
		return ""
	}
	return v.String
}

func (d Document) BoolValue(key string) bool {
	v, ok := d[key]
	if !ok || v.Kind != Bool {
		return false
	}
	return v.Bool
}

func (d Document) ArrayValue(key string) []string {
	v, ok := d[key]
	if !ok || v.Kind != Array {
		return nil
	}
	return append([]string(nil), v.Array...)
}

func parseValue(raw string) (Value, error) {
	switch {
	case strings.HasPrefix(raw, "\""):
		s, err := strconv.Unquote(raw)
		if err != nil {
			return Value{}, err
		}
		return Value{String: s, Kind: String}, nil
	case raw == "true":
		return Value{Bool: true, Kind: Bool}, nil
	case raw == "false":
		return Value{Bool: false, Kind: Bool}, nil
	case strings.HasPrefix(raw, "[") && strings.HasSuffix(raw, "]"):
		items, err := parseStringArray(raw)
		if err != nil {
			return Value{}, err
		}
		return Value{Array: items, Kind: Array}, nil
	default:
		return Value{}, fmt.Errorf("unsupported value %q", raw)
	}
}

func parseStringArray(raw string) ([]string, error) {
	body := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(raw, "["), "]"))
	if body == "" {
		return []string{}, nil
	}

	parts := strings.Split(body, ",")
	items := make([]string, 0, len(parts))
	for _, part := range parts {
		value := strings.TrimSpace(part)
		s, err := strconv.Unquote(value)
		if err != nil {
			return nil, err
		}
		items = append(items, s)
	}
	return items, nil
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
