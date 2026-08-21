package cli

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/Patzilla0o7/kernel-security-lab/internal/bootstrap"
	buildcommand "github.com/Patzilla0o7/kernel-security-lab/internal/build"
	"github.com/Patzilla0o7/kernel-security-lab/internal/emulate"
	repocommand "github.com/Patzilla0o7/kernel-security-lab/internal/repo"
	"github.com/Patzilla0o7/kernel-security-lab/internal/research"
	"github.com/Patzilla0o7/kernel-security-lab/internal/workspaces"
)

func Run(args []string, stdout, stderr io.Writer) int {
	command := "help"
	if len(args) > 0 {
		command, args = args[0], args[1:]
	}
	switch command {
	case "help", "-h", "--help":
		printHelp(stdout)
		return 0
	case "version", "-V", "--version":
		return version(stdout, stderr)
	case "doctor":
		return doctor(stdout, stderr)
	case "bootstrap":
		root, err := projectRoot()
		if err != nil {
			return fail(stderr, err)
		}
		return bootstrap.Run(root, args, stdout, stderr)
	case "workspace":
		root, err := projectRoot()
		if err != nil {
			return fail(stderr, err)
		}
		return workspaces.Run(root, args, stdout, stderr)
	case "source", "repo":
		root, err := projectRoot()
		if err != nil {
			return fail(stderr, err)
		}
		return repocommand.Run(root, args, stdout, stderr)
	case "build":
		root, err := projectRoot()
		if err != nil {
			return fail(stderr, err)
		}
		return buildcommand.Run(root, args, stdout, stderr)
	case "research":
		root, err := projectRoot()
		if err != nil {
			return fail(stderr, err)
		}
		return research.Run(root, args, stdout, stderr)
	case "emulate", "run", "qemu":
		root, err := projectRoot()
		if err != nil {
			return fail(stderr, err)
		}
		if len(args) > 0 && (args[0] == "--help" || args[0] == "-h") {
			emulate.Usage(stdout)
			return 0
		}
		return emulate.Run(root, args, stdout, stderr)
	default:
		fmt.Fprintf(stderr, "[FAIL] unknown command: %s\n\n", command)
		printHelp(stderr)
		return 2
	}
}

func printHelp(w io.Writer) {
	fmt.Fprint(w, `Linux Kernel Security Lab

Usage: lab <command> [options]

Commands:
  doctor              check the local research toolchain
  bootstrap           plan or install host dependencies
  workspace           manage kernel source profiles
  source              manage Linux kernel Git sources
  repo                compatibility alias for source
  build               configure and build the Linux kernel
  emulate             plan or launch a kernel in QEMU
  research            manage vulnerability research cases
  version             show the lab version
  help                show this help

Use 'lab <command> --help' for command-specific options.
`)
}

func doctor(stdout, stderr io.Writer) int {
	tools := []string{"git", "make", "gcc", "gdb", "qemu-system-x86_64", "cpio", "busybox"}
	headers := []string{"/usr/include/openssl/bio.h", "/usr/include/libelf.h"}
	failed := false
	fmt.Fprintln(stdout, "Linux Kernel Security Lab Doctor")
	for _, tool := range tools {
		path, err := exec.LookPath(tool)
		if err != nil {
			fmt.Fprintf(stdout, "[MISS] %-24s\n", tool)
			failed = true
		} else {
			fmt.Fprintf(stdout, "[ OK ] %-24s %s\n", tool, path)
		}
	}
	for _, header := range headers {
		if _, err := os.Stat(header); err != nil {
			fmt.Fprintf(stdout, "[MISS] %-24s %s\n", "development header", header)
			failed = true
		} else {
			fmt.Fprintf(stdout, "[ OK ] %-24s %s\n", "development header", header)
		}
	}
	if failed {
		fmt.Fprintln(stderr, "[FAIL] required research tools are missing")
		return 1
	}
	return 0
}
func version(stdout, stderr io.Writer) int {
	root, err := projectRoot()
	if err != nil {
		return fail(stderr, err)
	}
	data, err := os.ReadFile(filepath.Join(root, "VERSION"))
	if err != nil {
		return fail(stderr, err)
	}
	fmt.Fprintf(stdout, "Linux Kernel Security Lab\nVersion: %s\n", strings.TrimSpace(string(data)))
	return 0
}
func projectRoot() (string, error) {
	if root := os.Getenv("KSL_ROOT"); root != "" {
		return filepath.Abs(root)
	}
	wd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for dir := wd; ; dir = filepath.Dir(dir) {
		if _, err := os.Stat(filepath.Join(dir, "VERSION")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
	}
	return "", fmt.Errorf("unable to locate KSL project root")
}
func fail(w io.Writer, err error) int { fmt.Fprintf(w, "[FAIL] %v\n", err); return 1 }
