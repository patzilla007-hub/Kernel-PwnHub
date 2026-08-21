package research

import (
	"encoding/json"
	"fmt"
	"github.com/Patzilla0o7/kernel-security-lab/internal/workspaces"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

var valid = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

type meta struct {
	Name      string `json:"name"`
	Workspace string `json:"workspace"`
	Title     string `json:"title"`
	Created   string `json:"created_at"`
}

func Run(root string, args []string, out, errout io.Writer) int {
	cmd := "list"
	if len(args) > 0 {
		cmd, args = args[0], args[1:]
	}
	switch cmd {
	case "help", "--help", "-h":
		Usage(out)
		return 0
	case "list":
		entries, _ := os.ReadDir(filepath.Join(root, "research"))
		var names []string
		for _, e := range entries {
			if e.IsDir() {
				names = append(names, e.Name())
			}
		}
		sort.Strings(names)
		for _, n := range names {
			fmt.Fprintln(out, n)
		}
		return 0
	case "create":
		return create(root, args, out, errout)
	case "status":
		if len(args) != 1 {
			return usage(errout, "status requires case name")
		}
		data, err := os.ReadFile(filepath.Join(root, "research", args[0], "metadata.json"))
		if err != nil {
			return fail(errout, err)
		}
		fmt.Fprint(out, string(data))
		return 0
	default:
		return usage(errout, "unknown research subcommand: "+cmd)
	}
}
func create(root string, args []string, out, errout io.Writer) int {
	if len(args) < 1 || !valid.MatchString(args[0]) {
		return usage(errout, "create requires a valid case name")
	}
	name := args[0]
	ws, title := "", ""
	for i := 1; i < len(args); i += 2 {
		if i+1 >= len(args) {
			return usage(errout, "missing option value")
		}
		if args[i] == "--workspace" {
			ws = args[i+1]
		} else if args[i] == "--title" {
			title = args[i+1]
		} else {
			return usage(errout, "unknown option: "+args[i])
		}
	}
	p, err := workspaces.Current(root, ws)
	if err != nil {
		return fail(errout, err)
	}
	dir := filepath.Join(root, "research", name)
	if _, err := os.Stat(dir); err == nil {
		return fail(errout, fmt.Errorf("research case already exists"))
	}
	if err := os.MkdirAll(filepath.Join(dir, "artifacts"), 0755); err != nil {
		return fail(errout, err)
	}
	m := meta{name, p.Name, title, time.Now().Format(time.RFC3339)}
	data, _ := json.MarshalIndent(m, "", "  ")
	_ = os.WriteFile(filepath.Join(dir, "metadata.json"), append(data, '\n'), 0644)
	readme := fmt.Sprintf("# %s\n\nWorkspace: `%s`\n\n## Reproduction\n\n## Crash\n\n## Root cause\n\n## Patch verification\n", value(title, name), p.Name)
	_ = os.WriteFile(filepath.Join(dir, "README.md"), []byte(readme), 0644)
	fmt.Fprintf(out, "[ OK ] Research case created: %s\n", dir)
	return 0
}
func value(v, f string) string {
	if strings.TrimSpace(v) == "" {
		return f
	}
	return v
}
func Usage(w io.Writer) {
	fmt.Fprint(w, `Usage: lab research <command>
  list
  create <case> [--workspace <name>] [--title <title>]
  status <case>
`)
}
func usage(w io.Writer, s string) int { fmt.Fprintf(w, "[FAIL] %s\n", s); Usage(w); return 2 }
func fail(w io.Writer, e error) int   { fmt.Fprintf(w, "[FAIL] %v\n", e); return 1 }
