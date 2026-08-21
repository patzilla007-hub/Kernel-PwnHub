package tests

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	buildcommand "github.com/Patzilla0o7/kernel-security-lab/internal/build"
	repocommand "github.com/Patzilla0o7/kernel-security-lab/internal/repo"
	"github.com/Patzilla0o7/kernel-security-lab/internal/research"
	"github.com/Patzilla0o7/kernel-security-lab/internal/workspaces"
)

func TestWorkspaceLifecycle(t *testing.T) {
	root := newProject(t)
	source := filepath.Join(t.TempDir(), "linux")
	var out, errout bytes.Buffer

	code := workspaces.Run(root, []string{"add", "linux-test", "--path", source, "--ref", "main"}, &out, &errout)
	if code != 0 {
		t.Fatalf("workspace add failed (%d): %s", code, errout.String())
	}
	if got := runWorkspace(t, root, "current"); strings.TrimSpace(got) != "linux-test" {
		t.Fatalf("current workspace = %q", got)
	}
	if got := runWorkspace(t, root, "status"); !strings.Contains(got, "Git        : not initialized") {
		t.Fatalf("unexpected status:\n%s", got)
	}
	if got := runWorkspace(t, root, "list"); !strings.Contains(got, "* linux-test") {
		t.Fatalf("active workspace missing from list:\n%s", got)
	}
}

func TestSourceCloneAndStatus(t *testing.T) {
	root := newProject(t)
	remote := createGitRepository(t)
	checkout := filepath.Join(t.TempDir(), "checkout")
	if _, err := workspaces.Add(root, "linux", checkout, remote, "main", "x86_64", "defconfig", "", "", "", ""); err != nil {
		t.Fatal(err)
	}

	var out, errout bytes.Buffer
	if code := repocommand.Run(root, []string{"clone", "--workspace", "linux"}, &out, &errout); code != 0 {
		t.Fatalf("clone plan failed: %s", errout.String())
	}
	if _, err := os.Stat(checkout); !os.IsNotExist(err) {
		t.Fatalf("plan mode created checkout: %v", err)
	}
	out.Reset()
	if code := repocommand.Run(root, []string{"clone", "--workspace", "linux", "--apply"}, &out, &errout); code != 0 {
		t.Fatalf("clone failed: %s", errout.String())
	}
	if _, err := os.Stat(filepath.Join(checkout, ".git")); err != nil {
		t.Fatalf("checkout missing: %v", err)
	}
	out.Reset()
	if code := repocommand.Run(root, []string{"status", "--workspace", "linux"}, &out, &errout); code != 0 || !strings.Contains(out.String(), "## main") {
		t.Fatalf("unexpected source status (%d): %s%s", code, out.String(), errout.String())
	}
}

func TestKernelConfigBuildAndResearchCase(t *testing.T) {
	root := newProject(t)
	source := filepath.Join(t.TempDir(), "fake-linux")
	outDir := filepath.Join(t.TempDir(), "out")
	if err := os.MkdirAll(source, 0o755); err != nil {
		t.Fatal(err)
	}
	makefile := "defconfig:\n\tmkdir -p $(O)\n\tprintf 'CONFIG_TEST=y\\n' > $(O)/.config\n\nall modules:\n\tmkdir -p $(O)/arch/x86/boot\n\tprintf kernel > $(O)/arch/x86/boot/bzImage\n"
	if err := os.WriteFile(filepath.Join(source, "Makefile"), []byte(makefile), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := workspaces.Add(root, "linux", source, "local", "main", "x86_64", "defconfig", "", "", outDir, ""); err != nil {
		t.Fatal(err)
	}

	var out, errout bytes.Buffer
	if code := buildcommand.Run(root, []string{"config", "defconfig", "--workspace", "linux", "--apply"}, &out, &errout); code != 0 {
		t.Fatalf("config failed: %s", errout.String())
	}
	out.Reset()
	if code := buildcommand.Run(root, []string{"--workspace", "linux", "--jobs", "1", "--apply"}, &out, &errout); code != 0 {
		t.Fatalf("build failed: %s", errout.String())
	}
	if _, err := os.Stat(filepath.Join(outDir, "arch", "x86", "boot", "bzImage")); err != nil {
		t.Fatalf("kernel image missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "output", "build", "linux", "latest.json")); err != nil {
		t.Fatalf("build metadata missing: %v", err)
	}

	out.Reset()
	if code := research.Run(root, []string{"create", "CVE-test", "--workspace", "linux", "--title", "Test case"}, &out, &errout); code != 0 {
		t.Fatalf("research create failed: %s", errout.String())
	}
	data, err := os.ReadFile(filepath.Join(root, "research", "CVE-test", "metadata.json"))
	if err != nil || !strings.Contains(string(data), `"workspace": "linux"`) {
		t.Fatalf("invalid research metadata: %v %s", err, data)
	}
}

func newProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, dir := range []string{"config", "research", "output"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func runWorkspace(t *testing.T, root string, args ...string) string {
	t.Helper()
	var out, errout bytes.Buffer
	if code := workspaces.Run(root, args, &out, &errout); code != 0 {
		t.Fatalf("workspace %v failed (%d): %s", args, code, errout.String())
	}
	return out.String()
}

func createGitRepository(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	run := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=KSL Test", "GIT_AUTHOR_EMAIL=ksl@example.invalid", "GIT_COMMITTER_NAME=KSL Test", "GIT_COMMITTER_EMAIL=ksl@example.invalid")
		if data, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, data)
		}
	}
	run("init", "-b", "main")
	if err := os.WriteFile(filepath.Join(dir, "README"), []byte("test\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "README")
	run("commit", "-m", "initial")
	return dir
}
