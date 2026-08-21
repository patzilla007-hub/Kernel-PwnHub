package tests

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Patzilla0o7/kernel-security-lab/internal/emulate"
)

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
func TestRejectsInvalidForward(t *testing.T) {
	if _, err := emulate.Parse([]string{"--forward", "bad"}); err == nil {
		t.Fatal("expected invalid forward error")
	}
}
