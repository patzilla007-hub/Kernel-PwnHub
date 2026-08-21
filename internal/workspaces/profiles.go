package workspaces

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/Patzilla0o7/kernel-security-lab/internal/config"
	"github.com/Patzilla0o7/kernel-security-lab/internal/safety"
)

var validName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

func isValidName(name string) bool {
	return validName.MatchString(name) && name != "." && name != ".." && !strings.Contains(name, "..")
}

type Profile struct{ Name, Path, URL, Ref, Arch, Defconfig, ConfigFragment, CrossCompile, OutDir, RootFS, File string }

func profilesDir(root string) string { return filepath.Join(root, "config", "workspaces") }
func activeFile(root string) string  { return filepath.Join(root, ".local", "active-workspace") }

func Load(root, name string) (Profile, error) {
	if !isValidName(name) {
		return Profile{}, fmt.Errorf("invalid workspace name: %s", name)
	}
	file := filepath.Join(profilesDir(root), name+".conf")
	v, err := config.Load(file, map[string]string{"KSL_ROOT": root})
	if os.IsNotExist(err) {
		return Profile{}, fmt.Errorf("workspace profile not found: %s", name)
	}
	if err != nil {
		return Profile{}, err
	}
	for _, key := range []string{"KERNEL_WORKSPACE", "KERNEL_GIT_URL", "KERNEL_REF", "KERNEL_ARCH", "KERNEL_DEFCONFIG"} {
		if strings.TrimSpace(v[key]) == "" {
			return Profile{}, fmt.Errorf("profile %s: missing %s", name, key)
		}
	}
	p := Profile{Name: name, Path: filepath.Clean(v["KERNEL_WORKSPACE"]), URL: v["KERNEL_GIT_URL"], Ref: v["KERNEL_REF"], Arch: v["KERNEL_ARCH"], Defconfig: v["KERNEL_DEFCONFIG"], ConfigFragment: v["KERNEL_CONFIG_FRAGMENT"], CrossCompile: v["CROSS_COMPILE"], OutDir: v["KERNEL_OUT"], RootFS: v["ROOTFS_IMAGE"], File: file}
	if p.OutDir == "" {
		p.OutDir = filepath.Join(filepath.Dir(p.Path), "out", name)
	}
	if err := safety.RefuseDangerous("workspace path", p.Path, root); err != nil {
		return Profile{}, err
	}
	return p, nil
}
func All(root string) ([]Profile, error) {
	entries, err := os.ReadDir(profilesDir(root))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var all []Profile
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".conf" {
			continue
		}
		p, err := Load(root, strings.TrimSuffix(e.Name(), ".conf"))
		if err != nil {
			return nil, err
		}
		all = append(all, p)
	}
	sort.Slice(all, func(i, j int) bool { return all[i].Name < all[j].Name })
	return all, nil
}
func Active(root string) (string, error) {
	data, err := os.ReadFile(activeFile(root))
	if err != nil {
		return "", err
	}
	name := strings.TrimSpace(string(data))
	if !isValidName(name) {
		return "", fmt.Errorf("invalid active workspace")
	}
	return name, nil
}
func Select(root, name string) error {
	if _, err := Load(root, name); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(activeFile(root)), 0700); err != nil {
		return err
	}
	return os.WriteFile(activeFile(root), []byte(name+"\n"), 0600)
}
func Current(root, requested string) (Profile, error) {
	if requested != "" {
		return Load(root, requested)
	}
	name, err := Active(root)
	if err != nil {
		return Profile{}, fmt.Errorf("no active workspace; run 'lab workspace add <name> --path <absolute-path>'")
	}
	return Load(root, name)
}
func Add(root, name, path, url, ref, arch, defconfig, fragment, cross, outDir, rootfs string) (bool, error) {
	if !isValidName(name) {
		return false, fmt.Errorf("invalid workspace name")
	}
	path = filepath.Clean(path)
	if err := safety.RefuseDangerous("workspace path", path, root); err != nil {
		return false, err
	}
	if url == "" {
		url = "https://git.kernel.org/pub/scm/linux/kernel/git/torvalds/linux.git"
	}
	if ref == "" {
		ref = "master"
	}
	if arch == "" {
		arch = "x86_64"
	}
	if defconfig == "" {
		defconfig = "defconfig"
	}
	if outDir == "" {
		outDir = filepath.Join(filepath.Dir(path), "out", name)
	}
	if arch != "x86_64" && arch != "arm64" {
		return false, fmt.Errorf("arch must be x86_64 or arm64")
	}
	all, err := All(root)
	if err != nil {
		return false, err
	}
	for _, p := range all {
		if p.Name == name {
			return false, fmt.Errorf("workspace already exists: %s", name)
		}
		if p.Path == path {
			return false, fmt.Errorf("path already used by %s", p.Name)
		}
	}
	if err := os.MkdirAll(profilesDir(root), 0755); err != nil {
		return false, err
	}
	content := fmt.Sprintf("NAME=%q\nKERNEL_WORKSPACE=%q\nKERNEL_GIT_URL=%q\nKERNEL_REF=%q\nKERNEL_ARCH=%q\nKERNEL_DEFCONFIG=%q\nKERNEL_CONFIG_FRAGMENT=%q\nCROSS_COMPILE=%q\nKERNEL_OUT=%q\nROOTFS_IMAGE=%q\n", name, path, url, ref, arch, defconfig, fragment, cross, outDir, rootfs)
	if err := os.WriteFile(filepath.Join(profilesDir(root), name+".conf"), []byte(content), 0600); err != nil {
		return false, err
	}
	_, err = Active(root)
	if err != nil {
		return true, Select(root, name)
	}
	return false, nil
}

func SetConfigFragment(root, name, fragment string) error {
	p, err := Current(root, name)
	if err != nil {
		return err
	}
	if fragment != "" {
		check := fragment
		if !filepath.IsAbs(check) {
			check = filepath.Join(root, check)
		}
		info, err := os.Stat(check)
		if err != nil || info.IsDir() {
			return fmt.Errorf("config fragment is not readable: %s", check)
		}
	}
	p.ConfigFragment = fragment
	content := fmt.Sprintf("NAME=%q\nKERNEL_WORKSPACE=%q\nKERNEL_GIT_URL=%q\nKERNEL_REF=%q\nKERNEL_ARCH=%q\nKERNEL_DEFCONFIG=%q\nKERNEL_CONFIG_FRAGMENT=%q\nCROSS_COMPILE=%q\nKERNEL_OUT=%q\nROOTFS_IMAGE=%q\n", p.Name, p.Path, p.URL, p.Ref, p.Arch, p.Defconfig, p.ConfigFragment, p.CrossCompile, p.OutDir, p.RootFS)
	return os.WriteFile(p.File, []byte(content), 0600)
}
