package workspaces

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
)

func Run(root string, args []string, out, stderr io.Writer) int {
	cmd := "status"
	if len(args) > 0 {
		cmd, args = args[0], args[1:]
	}
	switch cmd {
	case "help", "--help", "-h":
		Usage(out)
		return 0
	case "list":
		all, err := All(root)
		if err != nil {
			return fail(stderr, err)
		}
		active, _ := Active(root)
		if len(all) == 0 {
			fmt.Fprintln(out, "No workspace profiles configured.")
		}
		for _, p := range all {
			mark := " "
			if p.Name == active {
				mark = "*"
			}
			fmt.Fprintf(out, "%s %-20s %s (%s %s)\n", mark, p.Name, p.Path, p.Arch, p.Ref)
		}
		return 0
	case "add":
		return add(root, args, out, stderr)
	case "use":
		if len(args) != 1 {
			return usage(stderr, "use requires one name")
		}
		if err := Select(root, args[0]); err != nil {
			return fail(stderr, err)
		}
		fmt.Fprintf(out, "[ OK ] Active workspace: %s\n", args[0])
		return 0
	case "current":
		p, err := Current(root, "")
		if err != nil {
			return fail(stderr, err)
		}
		fmt.Fprintln(out, p.Name)
		return 0
	case "config":
		return configCommand(root, args, out, stderr)
	case "init":
		p, err := pick(root, args)
		if err != nil {
			return fail(stderr, err)
		}
		if err := os.MkdirAll(p.Path, 0755); err != nil {
			return fail(stderr, err)
		}
		fmt.Fprintf(out, "[ OK ] Workspace directory ready: %s\n", p.Path)
		return 0
	case "status":
		p, err := pick(root, args)
		if err != nil {
			return fail(stderr, err)
		}
		fmt.Fprintf(out, "Workspace Status\nProfile    : %s\nPath       : %s\nGit URL    : %s\nRef        : %s\nArch       : %s\nDefconfig  : %s\nFragment   : %s\nOutput     : %s\n", p.Name, p.Path, p.URL, p.Ref, p.Arch, p.Defconfig, valueOr(p.ConfigFragment, "none"), p.OutDir)
		if _, err := os.Stat(filepath.Join(p.Path, ".git")); err == nil {
			fmt.Fprintln(out, "Git        : initialized")
		} else {
			fmt.Fprintln(out, "Git        : not initialized")
		}
		return 0
	default:
		return usage(stderr, "unknown workspace subcommand: "+cmd)
	}
}
func add(root string, args []string, out, errout io.Writer) int {
	if len(args) < 3 {
		return usage(errout, "add requires <name> --path <path>")
	}
	name := args[0]
	o := map[string]string{}
	for i := 1; i < len(args); i += 2 {
		if i+1 >= len(args) {
			return usage(errout, "missing value for "+args[i])
		}
		switch args[i] {
		case "--path", "--url", "--ref", "--arch", "--defconfig", "--config", "--cross-compile", "--out", "--rootfs":
			o[args[i]] = args[i+1]
		default:
			return usage(errout, "unknown add option: "+args[i])
		}
	}
	if o["--path"] == "" {
		return usage(errout, "add requires --path")
	}
	activated, err := Add(root, name, o["--path"], o["--url"], o["--ref"], o["--arch"], o["--defconfig"], o["--config"], o["--cross-compile"], o["--out"], o["--rootfs"])
	if err != nil {
		return fail(errout, err)
	}
	fmt.Fprintf(out, "[ OK ] Workspace added: %s\n", name)
	if activated {
		fmt.Fprintf(out, "[ OK ] Active workspace: %s\n", name)
	}
	return 0
}
func pick(root string, args []string) (Profile, error) {
	if len(args) > 1 {
		return Profile{}, fmt.Errorf("accepts at most one workspace name")
	}
	name := ""
	if len(args) == 1 {
		name = args[0]
	}
	return Current(root, name)
}
func configCommand(root string, args []string, out, errout io.Writer) int {
	name := ""
	fragment := ""
	clear := false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--set":
			if i+1 >= len(args) {
				return usage(errout, "--set requires a fragment path")
			}
			i++
			fragment = args[i]
		case "--clear":
			clear = true
		default:
			if name != "" {
				return usage(errout, "config accepts at most one workspace name")
			}
			name = args[i]
		}
	}
	if fragment != "" && clear {
		return usage(errout, "use either --set or --clear")
	}
	p, err := Current(root, name)
	if err != nil {
		return fail(errout, err)
	}
	if fragment == "" && !clear {
		fmt.Fprintln(out, valueOr(p.ConfigFragment, "none"))
		return 0
	}
	if err := SetConfigFragment(root, name, fragment); err != nil {
		return fail(errout, err)
	}
	fmt.Fprintf(out, "[ OK ] Workspace config fragment: %s\n", valueOr(fragment, "none"))
	return 0
}
func Usage(w io.Writer) {
	fmt.Fprint(w, `Usage: lab workspace <list|add|use|current|status|init>
  add <name> --path <absolute> [--url <git-url>] [--ref <tag/branch>]
      [--arch x86_64|arm64] [--defconfig <target>] [--config <fragment>]
      [--cross-compile <prefix>]
      [--out <path>] [--rootfs <path>]
  config [name] [--set <fragment>|--clear]
`)
}
func usage(w io.Writer, s string) int { fmt.Fprintf(w, "[FAIL] %s\n", s); Usage(w); return 2 }
func fail(w io.Writer, e error) int   { fmt.Fprintf(w, "[FAIL] %v\n", e); return 1 }
func valueOr(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}
