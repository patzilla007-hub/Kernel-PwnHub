package workspaces

import "testing"

func TestWorkspaceNames(t *testing.T) {
	valid := []string{"linux-6.6", "linux_6.6.45", "main"}
	for _, name := range valid {
		if !isValidName(name) {
			t.Errorf("expected valid workspace name: %s", name)
		}
	}
	invalid := []string{".linux", ".", "..", "linux..6", "linux/6.6", "linux 6.6"}
	for _, name := range invalid {
		if isValidName(name) {
			t.Errorf("expected invalid workspace name: %s", name)
		}
	}
}
