package config

import (
	"bufio"
	"fmt"
	"os"
	"regexp"
	"strings"
)

var keyPattern = regexp.MustCompile(`^[A-Z_][A-Z0-9_]*$`)

type Values map[string]string

// Load treats configuration as data, never as executable shell.
func Load(path string, variables map[string]string) (Values, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	values := make(Values)
	s := bufio.NewScanner(f)
	for line := 1; s.Scan(); line++ {
		text := strings.TrimSpace(s.Text())
		if text == "" || strings.HasPrefix(text, "#") {
			continue
		}
		key, raw, ok := strings.Cut(text, "=")
		key, raw = strings.TrimSpace(key), strings.TrimSpace(raw)
		if !ok || !keyPattern.MatchString(key) {
			return nil, fmt.Errorf("%s:%d: invalid assignment", path, line)
		}
		if len(raw) >= 2 && ((raw[0] == '"' && raw[len(raw)-1] == '"') || (raw[0] == '\'' && raw[len(raw)-1] == '\'')) {
			raw = raw[1 : len(raw)-1]
		}
		values[key] = os.Expand(raw, func(name string) string {
			if value, ok := variables[name]; ok {
				return value
			}
			if value, ok := values[name]; ok {
				return value
			}
			return os.Getenv(name)
		})
	}
	if err := s.Err(); err != nil {
		return nil, err
	}
	return values, nil
}
