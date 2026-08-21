package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadExpandsEarlierValuesAndProvidedVariables(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "lab.conf")
	if err := os.WriteFile(path, []byte("SOURCE=/src/linux\nKERNEL=${SOURCE}/bzImage\nROOT=${KSL_ROOT}/images\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	v, err := Load(path, map[string]string{"KSL_ROOT": "/lab"})
	if err != nil {
		t.Fatal(err)
	}
	if v["KERNEL"] != "/src/linux/bzImage" || v["ROOT"] != "/lab/images" {
		t.Fatalf("unexpected expansion: %#v", v)
	}
}
