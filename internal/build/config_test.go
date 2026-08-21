package build

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadFragmentEnableDisableAndValues(t *testing.T) {
	path := filepath.Join(t.TempDir(), "security.config")
	data := "CONFIG_KASAN=y\nCONFIG_KCOV=m\n# CONFIG_RANDOMIZE_BASE is not set\nCONFIG_CMDLINE=\"console=ttyS0\"\nCONFIG_LOG_BUF_SHIFT=18\n"
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	entries, err := loadFragment(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 5 || entries[2].Symbol != "CONFIG_RANDOMIZE_BASE" || entries[2].Value != "n" {
		t.Fatalf("unexpected entries: %#v", entries)
	}
}
func TestLoadFragmentRejectsInvalidLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.config")
	_ = os.WriteFile(path, []byte("KASAN=yes\n"), 0600)
	if _, err := loadFragment(path); err == nil {
		t.Fatal("expected error")
	}
}
