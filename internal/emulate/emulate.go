package emulate

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	buildcommand "github.com/Patzilla0o7/kernel-security-lab/internal/build"
	"github.com/Patzilla0o7/kernel-security-lab/internal/config"
	"github.com/Patzilla0o7/kernel-security-lab/internal/workspaces"
)

func Run(root string, args []string, stdout, stderr io.Writer) int {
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
	cmd := exec.Command(command, qargs...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, stdout, stderr
	if err := cmd.Run(); err != nil {
		return fail(stderr, fmt.Errorf("QEMU failed: %w", err))
	}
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
