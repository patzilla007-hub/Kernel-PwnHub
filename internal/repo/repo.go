package repo

import (
	"fmt"
	"github.com/Patzilla0o7/kernel-security-lab/internal/workspaces"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func Run(root string, args []string, out, errout io.Writer) int {
	cmd := "status"
	if len(args) > 0 {
		cmd, args = args[0], args[1:]
	}
	switch cmd {
	case "help", "--help", "-h":
		Usage(out)
		return 0
	case "status":
		return status(root, args, out, errout)
	case "clone", "init":
		return initRepo(root, args, out, errout)
	case "update", "sync":
		return syncRepo(root, args, out, errout)
	case "branch":
		return branch(root, args, out, errout)
	case "patch":
		return patch(root, args, out, errout)
	default:
		return usage(errout, "unknown repo subcommand: "+cmd)
	}
}
func parse(args []string, applyOK bool) (string, bool, []string, error) {
	ws := ""
	apply := false
	rest := []string{}
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--workspace":
			if i+1 >= len(args) {
				return "", false, nil, fmt.Errorf("missing --workspace value")
			}
			i++
			ws = args[i]
		case "--apply":
			if !applyOK {
				return "", false, nil, fmt.Errorf("--apply not supported")
			}
			apply = true
		default:
			rest = append(rest, args[i])
		}
	}
	return ws, apply, rest, nil
}
func profile(root string, args []string, applyOK bool) (workspaces.Profile, bool, []string, error) {
	ws, a, r, e := parse(args, applyOK)
	if e != nil {
		return workspaces.Profile{}, false, nil, e
	}
	p, e := workspaces.Current(root, ws)
	return p, a, r, e
}
func status(root string, args []string, out, errout io.Writer) int {
	p, _, rest, err := profile(root, args, false)
	if err != nil || len(rest) > 0 {
		if err == nil {
			err = fmt.Errorf("unexpected arguments")
		}
		return fail(errout, err)
	}
	fmt.Fprintf(out, "Git Repository Status\nWorkspace : %s\nPath      : %s\nRemote    : %s\nRef       : %s\n", p.Name, p.Path, p.URL, p.Ref)
	if !isGit(p.Path) {
		fmt.Fprintln(out, "Checkout  : not initialized")
		return 0
	}
	return runGit(p.Path, out, errout, "status", "--short", "--branch")
}
func initRepo(root string, args []string, out, errout io.Writer) int {
	p, apply, rest, err := profile(root, args, true)
	depth := ""
	for i := 0; i < len(rest); i++ {
		if rest[i] == "--depth" && i+1 < len(rest) {
			i++
			depth = rest[i]
			value, convErr := strconv.Atoi(depth)
			if convErr != nil || value < 1 {
				return usage(errout, "depth must be a positive integer")
			}
		} else {
			return usage(errout, "init supports --depth <n>")
		}
	}
	if err != nil {
		return fail(errout, err)
	}
	argv := []string{"clone", "--progress"}
	if depth != "" {
		argv = append(argv, "--depth", depth)
	}
	argv = append(argv, "--branch", p.Ref, "--", p.URL, p.Path)
	fmt.Fprintf(out, "Git Clone Plan\nWorkspace : %s\nURL       : %s\nRef       : %s\nPath      : %s\nMode      : %s\n", p.Name, p.URL, p.Ref, p.Path, mode(apply))
	if !apply {
		fmt.Fprintln(out, "No changes were made. Add --apply to clone.")
		return 0
	}
	if isGit(p.Path) {
		return fail(errout, fmt.Errorf("workspace is already a Git checkout"))
	}
	return execute(root, p, "clone", "", argv, out, errout)
}
func syncRepo(root string, args []string, out, errout io.Writer) int {
	p, apply, rest, err := profile(root, args, true)
	if err != nil {
		return fail(errout, err)
	}
	if len(rest) > 0 {
		return usage(errout, "sync accepts only --workspace and --apply")
	}
	if !isGit(p.Path) {
		return fail(errout, fmt.Errorf("workspace is not initialized"))
	}
	fmt.Fprintf(out, "Git Sync Plan\nWorkspace : %s\nFetch     : origin --tags --prune\nCheckout  : %s\nMode      : %s\n", p.Name, p.Ref, mode(apply))
	if !apply {
		fmt.Fprintln(out, "No changes were made. Add --apply to fetch and checkout.")
		return 0
	}
	if code := execute(root, p, "fetch", p.Path, []string{"fetch", "--progress", "origin", "--tags", "--prune"}, out, errout); code != 0 {
		return code
	}
	return execute(root, p, "checkout", p.Path, []string{"checkout", p.Ref}, out, errout)
}
func branch(root string, args []string, out, errout io.Writer) int {
	if len(args) == 0 {
		return usage(errout, "branch requires list or create")
	}
	sub := args[0]
	p, apply, rest, err := profile(root, args[1:], true)
	if err != nil {
		return fail(errout, err)
	}
	if !isGit(p.Path) {
		return fail(errout, fmt.Errorf("workspace is not initialized"))
	}
	if sub == "list" {
		if len(rest) > 0 || apply {
			return usage(errout, "branch list accepts only --workspace")
		}
		return runGit(p.Path, out, errout, "branch", "--all")
	}
	if sub != "create" || len(rest) != 1 {
		return usage(errout, "branch create requires one name")
	}
	if check := exec.Command("git", "check-ref-format", "--branch", rest[0]); check.Run() != nil {
		return usage(errout, "invalid branch name: "+rest[0])
	}
	fmt.Fprintf(out, "Branch: %s\nMode  : %s\n", rest[0], mode(apply))
	if !apply {
		fmt.Fprintln(out, "No changes were made. Add --apply to create.")
		return 0
	}
	return execute(root, p, "branch-create", p.Path, []string{"switch", "-c", rest[0]}, out, errout)
}
func patch(root string, args []string, out, errout io.Writer) int {
	if len(args) == 0 {
		return usage(errout, "patch requires export or import")
	}
	sub := args[0]
	p, apply, rest, err := profile(root, args[1:], true)
	if err != nil {
		return fail(errout, err)
	}
	if !isGit(p.Path) {
		return fail(errout, fmt.Errorf("workspace is not initialized"))
	}
	if sub == "export" {
		commits := "1"
		if len(rest) == 2 && rest[0] == "--commits" {
			commits = rest[1]
			value, convErr := strconv.Atoi(commits)
			if convErr != nil || value < 1 {
				return usage(errout, "commits must be a positive integer")
			}
		} else if len(rest) > 0 {
			return usage(errout, "patch export supports --commits <n>")
		}
		dir := filepath.Join(root, "output", "repo", p.Name, "patches", time.Now().Format("20060102-150405"))
		if err := os.MkdirAll(dir, 0755); err != nil {
			return fail(errout, err)
		}
		cmd := exec.Command("git", "format-patch", "-"+commits, "-o", dir)
		cmd.Dir = p.Path
		cmd.Stdout = out
		cmd.Stderr = errout
		if err := cmd.Run(); err != nil {
			return 1
		}
		diff, _ := exec.Command("git", "-C", p.Path, "diff", "--binary", "HEAD").Output()
		if len(diff) > 0 {
			_ = os.WriteFile(filepath.Join(dir, "working-tree.diff"), diff, 0644)
		}
		fmt.Fprintf(out, "[ OK ] Patch bundle: %s\n", dir)
		return 0
	}
	if sub == "import" {
		if len(rest) != 2 || rest[0] != "--file" {
			return usage(errout, "patch import requires --file <path>")
		}
		file, err := filepath.Abs(rest[1])
		if err != nil {
			return fail(errout, err)
		}
		check := exec.Command("git", "apply", "--check", file)
		check.Dir = p.Path
		if data, err := check.CombinedOutput(); err != nil {
			return fail(errout, fmt.Errorf("patch check failed: %s", data))
		}
		fmt.Fprintf(out, "Patch check passed\nMode: %s\n", mode(apply))
		if !apply {
			return 0
		}
		return execute(root, p, "patch-import", p.Path, []string{"apply", file}, out, errout)
	}
	return usage(errout, "unknown patch subcommand")
}
func execute(root string, p workspaces.Profile, op, dir string, args []string, out, errout io.Writer) int {
	logdir := filepath.Join(root, "output", "source", p.Name)
	_ = os.MkdirAll(logdir, 0755)
	log, err := os.Create(filepath.Join(logdir, time.Now().Format("20060102-150405")+"-"+op+".log"))
	if err != nil {
		return fail(errout, err)
	}
	defer log.Close()
	cmd := exec.Command("git", args...)
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.Stdin = os.Stdin
	cmd.Stdout = io.MultiWriter(out, log)
	cmd.Stderr = io.MultiWriter(errout, log)
	fmt.Fprintf(out, "[INFO] git %s\n", strings.Join(args, " "))
	if err := cmd.Run(); err != nil {
		return 1
	}
	return 0
}
func runGit(dir string, out, errout io.Writer, args ...string) int {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Stdout = out
	cmd.Stderr = errout
	if err := cmd.Run(); err != nil {
		return 1
	}
	return 0
}
func isGit(p string) bool { _, e := os.Stat(filepath.Join(p, ".git")); return e == nil }
func mode(a bool) string {
	if a {
		return "apply"
	}
	return "plan"
}
func Usage(w io.Writer) {
	fmt.Fprint(w, `Usage: lab source <command>
  status [--workspace <name>]
  clone [--workspace <name>] [--depth <n>] [--apply]
  update [--workspace <name>] [--apply]
  branch list [--workspace <name>]
  branch create <name> [--workspace <name>] [--apply]
  patch export [--workspace <name>] [--commits <n>]
  patch import [--workspace <name>] --file <patch> [--apply]
`)
}
func usage(w io.Writer, s string) int { fmt.Fprintf(w, "[FAIL] %s\n", s); Usage(w); return 2 }
func fail(w io.Writer, e error) int   { fmt.Fprintf(w, "[FAIL] %v\n", e); return 1 }
