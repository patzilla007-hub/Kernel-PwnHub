package emulate

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	buildcommand "github.com/Patzilla0o7/kernel-security-lab/internal/build"
	"github.com/Patzilla0o7/kernel-security-lab/internal/config"
	"github.com/Patzilla0o7/kernel-security-lab/internal/workspaces"
)

type metadata struct {
	Workspace       string `json:"workspace"`
	Status          string `json:"status"`
	Started         string `json:"started"`
	Ended           string `json:"ended"`
	Log             string `json:"log"`
	Kernel          string `json:"kernel"`
	KernelSHA256    string `json:"kernel_sha256"`
	KernelCommit    string `json:"kernel_commit,omitempty"`
	KernelConfig    string `json:"kernel_config,omitempty"`
	ConfigSHA256    string `json:"config_sha256,omitempty"`
	CompilerVersion string `json:"compiler_version,omitempty"`
	RootFS          string `json:"rootfs,omitempty"`
	RootFSSHA256    string `json:"rootfs_sha256,omitempty"`
	Architecture    string `json:"architecture"`
	KernelCommand   string `json:"kernel_command_line"`
	QEMU            string `json:"qemu"`
	QEMUVersion     string `json:"qemu_version"`
	Command         string `json:"command"`
	NetworkDisabled bool   `json:"network_disabled"`
	Share           string `json:"share,omitempty"`
	ExitCode        int    `json:"exit_code"`
}

func Run(root string, args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "status" {
		return status(root, args[1:], stdout, stderr)
	}
	o, err := Parse(args)
	if err != nil {
		return usageError(stderr, err)
	}
	if err := mergeConfig(root, &o); err != nil {
		return fail(stderr, err)
	}
	command, qargs, err := BuildCommand(o)
	if err != nil {
		return fail(stderr, err)
	}
	fmt.Fprintln(stdout, "Linux Kernel QEMU Plan")
	fmt.Fprintf(stdout, "Architecture : %s\nKernel       : %s\nRootFS       : %s\nMemory/CPU   : %s / %s vCPU\nKVM          : %t\nGDB          : %t (tcp::1234)\nNetwork      : %s\nMode         : %s\nCommand      : %s\n", o.Arch, o.Kernel, valueOr(o.RootFS, "initramfs/kernel built-in"), o.Memory, o.SMP, o.KVM, o.GDB, map[bool]string{true: "disabled", false: "user-mode"}[o.NoNetwork], map[bool]string{true: "apply", false: "plan"}[o.Apply], shellDisplay(command, qargs))
	if !o.Apply {
		fmt.Fprintln(stdout, "No VM was started. Add --apply to launch QEMU.")
		return 0
	}
	logDir := filepath.Join(root, "output", "emulate", valueOr(o.Workspace, "manual"))
	if err := os.MkdirAll(logDir, 0755); err != nil {
		return fail(stderr, err)
	}
	stamp := time.Now().Format("20060102-150405")
	logPath := filepath.Join(logDir, stamp+"-emulate.log")
	log, err := os.Create(logPath)
	if err != nil {
		return fail(stderr, err)
	}
	defer log.Close()
	started := time.Now()
	cmd := exec.Command(command, qargs...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = io.MultiWriter(stdout, log)
	cmd.Stderr = io.MultiWriter(stderr, log)
	runErr := cmd.Run()
	rec := metadata{
		Workspace: valueOr(o.Workspace, "manual"), Status: "success",
		Started: started.Format(time.RFC3339), Ended: time.Now().Format(time.RFC3339),
		Log: logPath, Kernel: o.Kernel, KernelSHA256: fileSHA256(o.Kernel),
		RootFS: o.RootFS, RootFSSHA256: fileSHA256(o.RootFS), Architecture: o.Arch,
		KernelCommand: o.Append, QEMU: command, QEMUVersion: commandVersion(command),
		Command: shellDisplay(command, qargs), NetworkDisabled: o.NoNetwork, Share: o.Share,
	}
	if o.Workspace != "" {
		if p, err := workspaces.Current(root, o.Workspace); err == nil {
			rec.KernelCommit = commandOutput("git", "-C", p.Path, "rev-parse", "HEAD")
			rec.KernelConfig = filepath.Join(p.OutDir, ".config")
			rec.ConfigSHA256 = fileSHA256(rec.KernelConfig)
			compiler := "gcc"
			if p.CrossCompile != "" {
				compiler = p.CrossCompile + "gcc"
			}
			rec.CompilerVersion = commandOutput(compiler, "--version")
		}
	}
	if runErr != nil {
		rec.Status = "failed"
		rec.ExitCode = exitCode(runErr)
	}
	if err := writeMetadata(logDir, stamp, rec); err != nil {
		return fail(stderr, err)
	}
	if runErr != nil {
		return fail(stderr, fmt.Errorf("QEMU failed: %w; log: %s", runErr, logPath))
	}
	fmt.Fprintf(stdout, "[ OK ] QEMU exited; log: %s\n", logPath)
	return 0
}

func fileSHA256(path string) string {
	if path == "" {
		return ""
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}

func commandVersion(command string) string {
	version := commandOutput(command, "--version")
	if version == "" {
		return "unknown"
	}
	return version
}

func commandOutput(command string, args ...string) string {
	data, err := exec.Command(command, args...).Output()
	if err != nil {
		return ""
	}
	line, _, _ := strings.Cut(strings.TrimSpace(string(data)), "\n")
	return line
}

func exitCode(err error) int {
	if e, ok := err.(*exec.ExitError); ok {
		return e.ExitCode()
	}
	return 1
}

func writeMetadata(dir, stamp string, rec metadata) error {
	data, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := os.WriteFile(filepath.Join(dir, stamp+"-emulate.json"), data, 0644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "latest.json"), data, 0644)
}

func status(root string, args []string, out, errout io.Writer) int {
	workspace := ""
	if len(args) == 2 && args[0] == "--workspace" {
		workspace = args[1]
	} else if len(args) != 0 {
		return usageError(errout, fmt.Errorf("status accepts --workspace <name>"))
	}
	if workspace == "" {
		p, err := workspaces.Current(root, "")
		if err != nil {
			return fail(errout, err)
		}
		workspace = p.Name
	}
	data, err := os.ReadFile(filepath.Join(root, "output", "emulate", workspace, "latest.json"))
	if os.IsNotExist(err) {
		fmt.Fprintf(out, "No emulation history for %s.\n", workspace)
		return 0
	}
	if err != nil {
		return fail(errout, err)
	}
	fmt.Fprint(out, string(data))
	return 0
}

func BuildCommand(o Options) (string, []string, error) {
	if o.Kernel == "" {
		return "", nil, fmt.Errorf("kernel image is required; use --kernel or KERNEL_IMAGE")
	}
	kernel, err := filepath.Abs(o.Kernel)
	if err != nil {
		return "", nil, err
	}
	if info, err := os.Stat(kernel); err != nil || info.IsDir() {
		return "", nil, fmt.Errorf("kernel image not found: %s", kernel)
	}
	qemu := o.QEMU
	if qemu == "" {
		qemu = map[string]string{"x86_64": "qemu-system-x86_64", "arm64": "qemu-system-aarch64"}[o.Arch]
	}
	a := []string{"-kernel", kernel, "-m", o.Memory, "-smp", o.SMP, "-cpu", o.CPU, "-nographic", "-no-reboot", "-append", o.Append}
	if o.Arch == "arm64" {
		a = append([]string{"-machine", "virt"}, a...)
	}
	if o.RootFS != "" {
		rootfs, e := filepath.Abs(o.RootFS)
		if e != nil {
			return "", nil, e
		}
		if info, e := os.Stat(rootfs); e != nil || info.IsDir() {
			return "", nil, fmt.Errorf("rootfs not found: %s", rootfs)
		}
		if strings.HasSuffix(rootfs, ".cpio") || strings.Contains(rootfs, ".cpio.") {
			a = append(a, "-initrd", rootfs)
		} else {
			a = append(a, "-drive", "file="+rootfs+",format=raw,if=virtio")
		}
	}
	if o.KVM {
		a = append(a, "-enable-kvm")
	}
	if o.GDB {
		a = append(a, "-S", "-gdb", "tcp::1234")
	}
	if o.NoNetwork {
		a = append(a, "-nic", "none")
	} else {
		forwards := "user,id=net0"
		for _, f := range o.Forwards {
			p := strings.Split(f, ":")
			forwards += ",hostfwd=tcp::" + p[0] + "-:" + p[1]
		}
		a = append(a, "-netdev", forwards, "-device", map[string]string{"x86_64": "e1000", "arm64": "virtio-net-device"}[o.Arch]+",netdev=net0")
	}
	if o.Share != "" {
		share, e := filepath.Abs(o.Share)
		if e != nil {
			return "", nil, e
		}
		if info, e := os.Stat(share); e != nil || !info.IsDir() {
			return "", nil, fmt.Errorf("share directory not found: %s", share)
		}
		a = append(a, "-virtfs", "local,path="+share+",mount_tag=hostshare,security_model=none")
	}
	a = append(a, o.Extras...)
	return qemu, a, nil
}

func mergeConfig(root string, o *Options) error {
	if o.Workspace != "" || o.Kernel == "" {
		if p, err := workspaces.Current(root, o.Workspace); err == nil {
			o.Workspace = p.Name
			if o.Kernel == "" {
				o.Kernel = buildcommand.KernelImage(p)
			}
			if o.RootFS == "" {
				o.RootFS = p.RootFS
			}
			if o.Arch == "x86_64" && p.Arch != "" {
				o.Arch = p.Arch
			}
		} else if o.Workspace != "" {
			return err
		}
	}
	path := o.Config
	if path == "" {
		path = filepath.Join(root, "config", "lab.conf")
	}
	v, err := config.Load(path, map[string]string{"KSL_ROOT": root})
	if os.IsNotExist(err) && o.Config == "" {
		return nil
	}
	if err != nil {
		return err
	}
	if o.Kernel == "" {
		o.Kernel = v["KERNEL_IMAGE"]
	}
	if o.RootFS == "" {
		o.RootFS = v["ROOTFS_IMAGE"]
	}
	if o.Share == "" {
		o.Share = v["SHARE_DIR"]
	}
	if o.QEMU == "" {
		o.QEMU = v["QEMU_BINARY"]
	}
	return nil
}
func shellDisplay(cmd string, args []string) string {
	all := append([]string{cmd}, args...)
	for i, s := range all {
		if strings.ContainsAny(s, " \t'") {
			all[i] = "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
		}
	}
	return strings.Join(all, " ")
}
func valueOr(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}
func fail(w io.Writer, err error) int       { fmt.Fprintf(w, "[FAIL] %v\n", err); return 1 }
func usageError(w io.Writer, err error) int { fmt.Fprintf(w, "[FAIL] %v\n", err); Usage(w); return 2 }

func Usage(w io.Writer) {
	fmt.Fprint(w, `Usage: lab emulate [options]

  lab emulate status [--workspace <name>]

	--kernel <path>     bzImage/Image path (or KERNEL_IMAGE in config)
	--workspace <name>  derive arch, kernel image and rootfs from a profile
  --rootfs <path>     initramfs cpio or raw disk image
  --arch <name>       x86_64 (default) or arm64
  --memory <size>     guest RAM (default: 2G)
  --smp <count>       virtual CPUs (default: 2)
  --cpu <model>       QEMU CPU model (default: max)
  --append <args>     kernel command line
  --kvm               enable hardware acceleration
  --gdb               stop at boot and listen on tcp::1234
  --no-network        disable guest networking
  --forward H:G       add TCP host-to-guest forwarding (repeatable)
  --share <dir>       expose directory as 9p tag "hostshare"
  --qemu <binary>     override QEMU binary
  --extra <arg>       append one raw QEMU argument (repeatable)
  --config <path>     use another lab config
  --apply             launch; otherwise only print the plan
`)
}
