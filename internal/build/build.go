package build

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/Patzilla0o7/kernel-security-lab/internal/workspaces"
)

type options struct {
	workspace string
	jobs      int
	targets   []string
	apply     bool
}
type metadata struct {
	Workspace, Status, Started, Ended, Log, Output, Kernel string
	ExitCode                                               int `json:"exit_code"`
}

func Run(root string, args []string, out, errout io.Writer) int {
	if len(args) > 0 && (args[0] == "--help" || args[0] == "help") {
		Usage(out)
		return 0
	}
	if len(args) > 0 && args[0] == "status" {
		return status(root, args[1:], out, errout)
	}
	if len(args) > 0 && args[0] == "config" {
		return configCommand(root, args[1:], out, errout)
	}
	o, err := parse(args)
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
	configPath := filepath.Join(p.OutDir, ".config")
	if _, err := os.Stat(configPath); err != nil {
		return fail(errout, fmt.Errorf("kernel configuration is not ready: %s; run 'lab build config --workspace %s --apply' first", configPath, p.Name))
	}
	targets := o.targets
	if len(targets) == 0 {
		targets = []string{"all", "modules"}
	}
	fmt.Fprintf(out, "Linux Kernel Build Plan\nWorkspace : %s\nSource    : %s\nOutput    : %s\nArch      : %s\nConfig    : %s (existing; unchanged)\nTargets   : %s\nJobs      : %d\nMode      : %s\n", p.Name, p.Path, p.OutDir, p.Arch, configPath, strings.Join(targets, ", "), o.jobs, mode(o.apply))
	if !o.apply {
		fmt.Fprintln(out, "No changes were made. Add --apply to build.")
		return 0
	}
	logdir := filepath.Join(root, "output", "build", p.Name)
	_ = os.MkdirAll(logdir, 0755)
	stamp := time.Now().Format("20060102-150405")
	logpath := filepath.Join(logdir, stamp+"-build.log")
	log, err := os.Create(logpath)
	if err != nil {
		return fail(errout, err)
	}
	defer log.Close()
	started := time.Now()
	argv := []string{"-j", strconv.Itoa(o.jobs)}
	argv = append(argv, targets...)
	err = runMake(p, io.MultiWriter(out, log), io.MultiWriter(errout, log), argv...)
	ended := time.Now()
	rec := metadata{Workspace: p.Name, Status: "success", Started: started.Format(time.RFC3339), Ended: ended.Format(time.RFC3339), Log: logpath, Output: p.OutDir, Kernel: kernelImage(p)}
	if err != nil {
		rec.Status = "failed"
		rec.ExitCode = 1
	}
	data, _ := json.MarshalIndent(rec, "", "  ")
	data = append(data, '\n')
	_ = os.WriteFile(filepath.Join(logdir, stamp+"-build.json"), data, 0644)
	_ = os.WriteFile(filepath.Join(logdir, "latest.json"), data, 0644)
	if err != nil {
		return fail(errout, fmt.Errorf("kernel build failed; log: %s", logpath))
	}
	fmt.Fprintf(out, "[ OK ] Kernel build completed; image: %s\n", rec.Kernel)
	return 0
}

func runMake(p workspaces.Profile, out, errout io.Writer, args ...string) error {
	base := []string{"-C", p.Path, "O=" + p.OutDir, "ARCH=" + makeArch(p.Arch)}
	if p.CrossCompile != "" {
		base = append(base, "CROSS_COMPILE="+p.CrossCompile)
	}
	cmd := exec.Command("make", append(base, args...)...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = out
	cmd.Stderr = errout
	return cmd.Run()
}
func parse(args []string) (options, error) {
	o := options{jobs: runtime.NumCPU()}
	for i := 0; i < len(args); i++ {
		val := func() (string, error) {
			if i+1 >= len(args) {
				return "", fmt.Errorf("missing value for %s", args[i])
			}
			i++
			return args[i], nil
		}
		var v string
		var e error
		switch args[i] {
		case "--workspace":
			v, e = val()
			o.workspace = v
		case "--jobs":
			v, e = val()
			o.jobs, _ = strconv.Atoi(v)
			if o.jobs < 1 {
				e = fmt.Errorf("jobs must be positive")
			}
		case "--target":
			v, e = val()
			o.targets = append(o.targets, v)
		case "--apply":
			o.apply = true
		default:
			e = fmt.Errorf("unknown option: %s", args[i])
		}
		if e != nil {
			return o, e
		}
	}
	return o, nil
}
func status(root string, args []string, out, errout io.Writer) int {
	ws := ""
	if len(args) == 2 && args[0] == "--workspace" {
		ws = args[1]
	} else if len(args) > 0 {
		return usage(errout, "status accepts --workspace <name>")
	}
	p, err := workspaces.Current(root, ws)
	if err != nil {
		return fail(errout, err)
	}
	data, err := os.ReadFile(filepath.Join(root, "output", "build", p.Name, "latest.json"))
	if os.IsNotExist(err) {
		fmt.Fprintf(out, "No build history for %s.\n", p.Name)
		return 0
	}
	if err != nil {
		return fail(errout, err)
	}
	fmt.Fprint(out, string(data))
	return 0
}
func KernelImage(p workspaces.Profile) string { return kernelImage(p) }
func kernelImage(p workspaces.Profile) string {
	if p.Arch == "arm64" {
		return filepath.Join(p.OutDir, "arch", "arm64", "boot", "Image")
	}
	return filepath.Join(p.OutDir, "arch", "x86", "boot", "bzImage")
}
func makeArch(a string) string {
	if a == "x86_64" {
		return "x86"
	}
	return a
}
func mode(a bool) string {
	if a {
		return "apply"
	}
	return "plan"
}
func Usage(w io.Writer) {
	fmt.Fprint(w, `Usage: lab build [options]
  --workspace <name> --jobs <n> --target <target> (repeatable) --apply

Configuration:
  lab build config [generate] [--workspace <name>] [--fragment <path>] [--apply]
  lab build config defconfig|olddefconfig|menuconfig [--workspace <name>] [--apply]

Status:
  lab build status [--workspace <name>]
`)
}
func usage(w io.Writer, s string) int { fmt.Fprintf(w, "[FAIL] %s\n", s); Usage(w); return 2 }
func fail(w io.Writer, e error) int   { fmt.Fprintf(w, "[FAIL] %v\n", e); return 1 }
