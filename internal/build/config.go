package build

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Patzilla0o7/kernel-security-lab/internal/workspaces"
)

type configOptions struct {
	workspace, fragment, action string
	apply                       bool
}
type configEntry struct{ Symbol, Value string }

var configSet = regexp.MustCompile(`^(CONFIG_[A-Za-z0-9_]+)=(.+)$`)
var configUnset = regexp.MustCompile(`^# (CONFIG_[A-Za-z0-9_]+) is not set$`)

func configCommand(root string, args []string, out, errout io.Writer) int {
	o, err := parseConfigOptions(args)
	if err != nil {
		return usage(errout, err.Error())
	}
	p, err := workspaces.Current(root, o.workspace)
	if err != nil {
		return fail(errout, err)
	}
	if _, err := os.Stat(filepath.Join(p.Path, "Makefile")); err != nil {
		return fail(errout, fmt.Errorf("kernel source is not ready: %s", p.Path))
	}
	fragment := o.fragment
	if fragment == "" {
		fragment = p.ConfigFragment
	}
	if fragment != "" && !filepath.IsAbs(fragment) {
		fragment = filepath.Join(root, fragment)
	}
	var entries []configEntry
	if o.action == "generate" && fragment != "" {
		entries, err = loadFragment(fragment)
		if err != nil {
			return fail(errout, err)
		}
	}
	configPath := filepath.Join(p.OutDir, ".config")
	fmt.Fprintf(out, "Linux Kernel Config Plan\nWorkspace   : %s\nSource      : %s\nBuild dir   : %s\nConfig file : %s\nAction      : %s\nBase        : %s\nFragment    : %s\nRequests    : %d\nMode        : %s\n", p.Name, p.Path, p.OutDir, configPath, o.action, p.Defconfig, valueOr(fragment, "none"), len(entries), mode(o.apply))
	if !o.apply {
		fmt.Fprintln(out, "No configuration was changed. Add --apply to execute.")
		return 0
	}
	if err := os.MkdirAll(p.OutDir, 0755); err != nil {
		return fail(errout, err)
	}
	switch o.action {
	case "generate":
		if err := runMake(p, out, errout, p.Defconfig); err != nil {
			return fail(errout, fmt.Errorf("base config failed: %w", err))
		}
		if len(entries) > 0 {
			if err := applyFragment(p, configPath, entries, out, errout); err != nil {
				return fail(errout, err)
			}
		}
		if err := runMake(p, out, errout, "olddefconfig"); err != nil {
			return fail(errout, fmt.Errorf("olddefconfig failed: %w", err))
		}
		mismatches, err := auditConfig(configPath, entries)
		if err != nil {
			return fail(errout, err)
		}
		if len(mismatches) > 0 {
			fmt.Fprintln(errout, "[FAIL] Final .config does not satisfy the fragment:")
			for _, m := range mismatches {
				fmt.Fprintf(errout, "  %s\n", m)
			}
			fmt.Fprintf(errout, "Inspect: %s\n", configPath)
			return 1
		}
		fmt.Fprintf(out, "[ OK ] Reproducible kernel configuration generated: %s\n", configPath)
		return 0
	case "defconfig":
		if err := runMake(p, out, errout, p.Defconfig); err != nil {
			return fail(errout, err)
		}
	case "olddefconfig", "menuconfig":
		if _, err := os.Stat(configPath); err != nil {
			return fail(errout, fmt.Errorf("existing .config required: %s", configPath))
		}
		if err := runMake(p, out, errout, o.action); err != nil {
			return fail(errout, err)
		}
	}
	fmt.Fprintf(out, "[ OK ] Kernel configuration updated: %s\n", configPath)
	return 0
}

func parseConfigOptions(args []string) (configOptions, error) {
	o := configOptions{action: "generate"}
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		o.action = args[0]
		args = args[1:]
	}
	switch o.action {
	case "generate", "defconfig", "olddefconfig", "menuconfig":
	default:
		return o, fmt.Errorf("unknown config action: %s", o.action)
	}
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--workspace":
			if i+1 >= len(args) {
				return o, fmt.Errorf("missing --workspace value")
			}
			i++
			o.workspace = args[i]
		case "--fragment":
			if i+1 >= len(args) {
				return o, fmt.Errorf("missing --fragment value")
			}
			i++
			o.fragment = args[i]
		case "--apply":
			o.apply = true
		default:
			return o, fmt.Errorf("unknown config option: %s", args[i])
		}
	}
	if o.action != "generate" && o.fragment != "" {
		return o, fmt.Errorf("--fragment is only valid with config generate")
	}
	return o, nil
}
func loadFragment(path string) ([]configEntry, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open config fragment: %w", err)
	}
	defer f.Close()
	var entries []configEntry
	seen := map[string]int{}
	s := bufio.NewScanner(f)
	for line := 1; s.Scan(); line++ {
		text := strings.TrimSpace(s.Text())
		if text == "" || strings.HasPrefix(text, "##") {
			continue
		}
		var symbol, value string
		if m := configUnset.FindStringSubmatch(text); m != nil {
			symbol, value = m[1], "n"
		} else if m := configSet.FindStringSubmatch(text); m != nil {
			symbol, value = m[1], m[2]
		} else if strings.HasPrefix(text, "#") {
			continue
		} else {
			return nil, fmt.Errorf("%s:%d: invalid config fragment entry", path, line)
		}
		entry := configEntry{symbol, value}
		if index, ok := seen[symbol]; ok {
			entries[index] = entry
		} else {
			seen[symbol] = len(entries)
			entries = append(entries, entry)
		}
	}
	if err := s.Err(); err != nil {
		return nil, err
	}
	return entries, nil
}
func applyFragment(p workspaces.Profile, configPath string, entries []configEntry, out, errout io.Writer) error {
	script := filepath.Join(p.Path, "scripts", "config")
	if _, err := os.Stat(script); err != nil {
		return fmt.Errorf("kernel scripts/config is missing: %s", script)
	}
	args := []string{"--file", configPath}
	for _, e := range entries {
		name := strings.TrimPrefix(e.Symbol, "CONFIG_")
		switch e.Value {
		case "y":
			args = append(args, "--enable", name)
		case "m":
			args = append(args, "--module", name)
		case "n":
			args = append(args, "--disable", name)
		default:
			if len(e.Value) >= 2 && e.Value[0] == '"' && e.Value[len(e.Value)-1] == '"' {
				args = append(args, "--set-str", name, strings.Trim(e.Value, "\""))
			} else {
				args = append(args, "--set-val", name, e.Value)
			}
		}
	}
	cmd := exec.Command(script, args...)
	cmd.Stdout = out
	cmd.Stderr = errout
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("apply config fragment: %w", err)
	}
	return nil
}
func auditConfig(path string, expected []configEntry) ([]string, error) {
	actual, err := loadFragment(path)
	if err != nil {
		return nil, err
	}
	values := map[string]string{}
	for _, e := range actual {
		values[e.Symbol] = e.Value
	}
	var mismatches []string
	for _, e := range expected {
		got, ok := values[e.Symbol]
		if !ok {
			got = "missing"
		}
		if !ok || got != e.Value {
			mismatches = append(mismatches, fmt.Sprintf("%s requested=%s actual=%s", e.Symbol, e.Value, got))
		}
	}
	return mismatches, nil
}

func valueOr(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}
