package tests

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Patzilla0o7/kernel-security-lab/internal/emulate"
)

type emulateMetadata struct {
	Status          string `json:"status"`
	KernelSHA256    string `json:"kernel_sha256"`
	RootFSSHA256    string `json:"rootfs_sha256"`
	QEMUVersion     string `json:"qemu_version"`
	Log             string `json:"log"`
	NetworkDisabled bool   `json:"network_disabled"`
}

func TestBuildCommand(t *testing.T) {
	dir := t.TempDir()
	kernel := filepath.Join(dir, "bzImage")
	if err := os.WriteFile(kernel, []byte("test"), 0o644); err != nil {
		t.Fatal(err)
	}
	o, err := emulate.Parse([]string{"--kernel", kernel, "--gdb", "--no-network", "--memory", "4G"})
	if err != nil {
		t.Fatal(err)
	}
	cmd, args, err := emulate.BuildCommand(o)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(args, " ")
	if cmd != "qemu-system-x86_64" || !strings.Contains(joined, "-S -gdb tcp::1234") || !strings.Contains(joined, "-nic none") || !strings.Contains(joined, "-m 4G") {
		t.Fatalf("unexpected command: %s %s", cmd, joined)
	}
}

func TestEmulateStatusWithoutHistory(t *testing.T) {
	root := t.TempDir()
	profileDir := filepath.Join(root, "config", "workspaces")
	if err := os.MkdirAll(profileDir, 0o755); err != nil {
		t.Fatal(err)
	}
	profile := "NAME=linux-test\nKERNEL_WORKSPACE=/tmp/linux\nKERNEL_GIT_URL=local\nKERNEL_REF=main\nKERNEL_ARCH=x86_64\nKERNEL_DEFCONFIG=defconfig\nKERNEL_OUT=/tmp/out\n"
	if err := os.WriteFile(filepath.Join(profileDir, "linux-test.conf"), []byte(profile), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".local"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".local", "active-workspace"), []byte("linux-test\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errout bytes.Buffer
	if code := emulate.Run(root, []string{"status"}, &out, &errout); code != 0 || !strings.Contains(out.String(), "No emulation history") {
		t.Fatalf("unexpected status (%d): %s%s", code, out.String(), errout.String())
	}
}
func TestRejectsInvalidForward(t *testing.T) {
	if _, err := emulate.Parse([]string{"--forward", "bad"}); err == nil {
		t.Fatal("expected invalid forward error")
	}
}

func TestRunWritesEmulationMetadata(t *testing.T) {
	root := t.TempDir()
	kernel := filepath.Join(root, "bzImage")
	rootfs := filepath.Join(root, "rootfs.cpio.gz")
	qemu := filepath.Join(root, "fake-qemu")
	if err := os.WriteFile(kernel, []byte("kernel"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(rootfs, []byte("rootfs"), 0o644); err != nil {
		t.Fatal(err)
	}
	fake := "#!/bin/sh\nif [ \"${1:-}\" = --version ]; then echo 'QEMU emulator version test'; else echo KSL_BOOT_OK; fi\n"
	if err := os.WriteFile(qemu, []byte(fake), 0o755); err != nil {
		t.Fatal(err)
	}
	var out, errout bytes.Buffer
	code := emulate.Run(root, []string{"--kernel", kernel, "--rootfs", rootfs, "--qemu", qemu, "--no-network", "--apply"}, &out, &errout)
	if code != 0 {
		t.Fatalf("emulate failed (%d): %s", code, errout.String())
	}
	data, err := os.ReadFile(filepath.Join(root, "output", "emulate", "manual", "latest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var got emulateMetadata
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if got.Status != "success" || got.KernelSHA256 == "" || got.RootFSSHA256 == "" || !got.NetworkDisabled || got.QEMUVersion != "QEMU emulator version test" {
		t.Fatalf("unexpected metadata: %+v", got)
	}
	log, err := os.ReadFile(got.Log)
	if err != nil || !strings.Contains(string(log), "KSL_BOOT_OK") {
		t.Fatalf("invalid emulation log: %v %s", err, log)
	}
}
