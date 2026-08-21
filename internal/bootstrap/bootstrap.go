package bootstrap

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

type tool struct{ Name, Path, Package string }

var tools = []tool{
	{Name: "git", Package: "git"}, {Name: "make", Package: "make"}, {Name: "gcc", Package: "build-essential"},
	{Name: "bc", Package: "bc"}, {Name: "bison", Package: "bison"}, {Name: "flex", Package: "flex"},
	{Name: "pkg-config", Package: "pkg-config"}, {Name: "OpenSSL headers", Path: "/usr/include/openssl/bio.h", Package: "libssl-dev"},
	{Name: "libelf headers", Path: "/usr/include/libelf.h", Package: "libelf-dev"}, {Name: "pahole", Package: "dwarves"},
	{Name: "gdb", Package: "gdb"}, {Name: "qemu-system-x86_64", Package: "qemu-system-x86"}, {Name: "cpio", Package: "cpio"}, {Name: "rsync", Package: "rsync"},
	{Name: "busybox", Package: "busybox-static"},
}

func Run(root string, args []string, out, errout io.Writer) int {
	apply := false
	if len(args) == 1 && args[0] == "--apply" {
		apply = true
	} else if len(args) > 1 || (len(args) == 1 && args[0] != "plan" && args[0] != "--help" && args[0] != "-h") {
		return usage(errout, "invalid bootstrap arguments")
	}
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		Usage(out)
		return 0
	}
	var ok, missing []string
	var pkgs []string
	seen := map[string]bool{}
	for _, t := range tools {
		installed := false
		if t.Path != "" {
			_, err := os.Stat(t.Path)
			installed = err == nil
		} else {
			_, err := exec.LookPath(t.Name)
			installed = err == nil
		}
		if installed {
			ok = append(ok, t.Name)
		} else {
			missing = append(missing, t.Name)
			if !seen[t.Package] {
				pkgs = append(pkgs, t.Package)
				seen[t.Package] = true
			}
		}
	}
	fmt.Fprintf(out, "Bootstrap Plan\nMode              : %s\nAlready installed : %s\nMissing tools     : %s\nAPT packages      : %s\n", mode(apply), display(ok), display(missing), display(pkgs))
	if !apply {
		fmt.Fprintln(out, "No changes were made. Run 'lab bootstrap --apply' to install packages.")
		return 0
	}
	if len(pkgs) == 0 {
		return 0
	}
	argv := append([]string{"apt-get", "install", "-y"}, pkgs...)
	cmd := exec.Command("sudo", argv...)
	cmd.Dir = root
	cmd.Stdin = os.Stdin
	cmd.Stdout = out
	cmd.Stderr = errout
	if err := cmd.Run(); err != nil {
		return 1
	}
	return 0
}
func display(v []string) string {
	if len(v) == 0 {
		return "none"
	}
	return strings.Join(v, ", ")
}
func mode(a bool) string {
	if a {
		return "apply"
	}
	return "plan"
}
func Usage(w io.Writer)               { fmt.Fprint(w, "Usage: lab bootstrap [plan|--apply]\n") }
func usage(w io.Writer, s string) int { fmt.Fprintf(w, "[FAIL] %s\n", s); Usage(w); return 2 }
