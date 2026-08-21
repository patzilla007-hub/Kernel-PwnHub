package safety

import (
	"fmt"
	"path/filepath"
)

func RefuseDangerous(label, path, projectRoot string) error {
	if !filepath.IsAbs(path) {
		return fmt.Errorf("%s must be an absolute path: %s", label, path)
	}
	clean := filepath.Clean(path)
	if clean == "/" || clean == filepath.Clean(projectRoot) || clean == filepath.Dir(filepath.Clean(projectRoot)) {
		return fmt.Errorf("refusing dangerous %s: %s", label, clean)
	}
	return nil
}
