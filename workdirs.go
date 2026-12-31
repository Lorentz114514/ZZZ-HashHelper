package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const workBackup = "_ZZZHashBackups"

func named(p, n string) bool { return strings.EqualFold(filepath.Base(p), n) }
func workMods(dir string) bool {
	return named(dir, "Mods") && named(filepath.Dir(dir), "work")
}
func zzzName(name string) bool {
	s := strings.ToLower(name)
	return strings.Contains(s, "绝区零") || strings.Contains(s, "绝區零") || strings.Contains(s, "zzz") || strings.Contains(s, "zzmi")
}

// Use known relative paths only. An archive name is not a resource hash.
func workChoices(base string) []string {
	home := filepath.Join(base, "home")
	if !hasDir(base) || !hasDir(home) {
		return nil
	}
	h, err := os.Open(home)
	if err != nil {
		return nil
	}
	defer h.Close()
	users, _ := h.ReadDir(1024)
	var dirs []string
	for _, u := range users {
		if !u.IsDir() {
			continue
		}
		user := filepath.Join(home, u.Name())
		work := filepath.Join(user, "work")
		if hasDir(user) && hasDir(work) && hasDir(filepath.Join(work, "Mods")) {
			dirs = append(dirs, filepath.Join(work, "Mods"))
		}
	}
	slices.Sort(dirs)
	return dirs
}

func workUser(dir string) string { return filepath.Base(filepath.Dir(filepath.Dir(dir))) }

func standardManager(base string) bool {
	if !hasDir(base) || !hasDir(filepath.Join(base, "home")) {
		return false
	}
	st, err := os.Lstat(filepath.Join(base, managerEXE))
	return err == nil && st.Mode().IsRegular() && !isLink(st) ||
		hasDir(filepath.Join(base, "resources")) && hasDir(filepath.Join(base, "resources", "mods")) && hasDir(filepath.Join(base, "plugins"))
}

// Return work paths for a manager root, warehouse, user, or misplaced tools
// directory. Preserve explicit Mod subfolders and real independent XXMI trees.
func choicesFor(dir string) ([]string, error) {
	if workMods(dir) {
		return nil, nil
	}
	if named(dir, "mod_temp") || named(dir, "mods_temp") {
		return nil, errors.New("这是临时目录。请选管理器根目录或 home 下当前用户的 work\\Mods。")
	}
	parent := filepath.Dir(dir)
	if named(dir, "Mods") && named(parent, "XXMI") && named(filepath.Dir(parent), "work") {
		actual := filepath.Join(filepath.Dir(parent), "Mods")
		if hasDir(actual) && !hasModContent(dir) {
			return []string{actual}, nil
		}
	}
	if named(dir, "work") && named(filepath.Dir(parent), "home") && hasDir(filepath.Join(dir, "Mods")) {
		return []string{filepath.Join(dir, "Mods")}, nil
	}
	if named(parent, "home") && hasDir(filepath.Join(dir, "work")) && hasDir(filepath.Join(dir, "work", "Mods")) {
		return []string{filepath.Join(dir, "work", "Mods")}, nil
	}
	base := dir
	warehouse := named(dir, "mods") && named(parent, "resources")
	switch {
	case warehouse:
		base = filepath.Dir(parent)
	case named(dir, "resources") || named(dir, "home"):
		base = parent
	case named(dir, managerEXE):
		base = parent
	}
	if standardManager(base) || (warehouse && hasDir(filepath.Join(base, "home"))) {
		dirs := workChoices(base)
		if len(dirs) == 0 {
			return nil, errors.New("找到 D3dx，但还没有工作目录。请登录绝区零用户，启用一个 Mod 后重新检测。")
		}
		return dirs, nil
	}
	if warehouse && !hasModContent(dir) {
		return nil, errors.New("resources\\mods 存放压缩包。请先在 D3dx 启用 Mod，再选 home\\用户名\\work\\Mods。")
	}
	return nil, nil
}

func hasModContent(dir string) bool {
	f, err := os.Open(dir)
	if err != nil {
		return true
	}
	defer f.Close()
	items, err := f.ReadDir(1025)
	if len(items) > 1024 || (err != nil && err != io.EOF) {
		return true
	}
	for _, e := range items {
		if e.IsDir() || !skipINI(e.Name()) {
			return true
		}
	}
	return false
}

// Prefer a single explicitly named ZZZ account. Otherwise require a choice.
func uniqueWork(dirs []string) string {
	if len(dirs) == 1 {
		return dirs[0]
	}
	selected := ""
	for _, p := range dirs {
		if zzzName(workUser(p)) {
			if selected != "" {
				return ""
			}
			selected = p
		}
	}
	return selected
}

func onlyWork(dirs []string) (string, error) {
	if len(dirs) == 1 {
		return dirs[0], nil
	}
	return "", fmt.Errorf("有多个用户，请选择具体的工作目录\n%s", strings.Join(dirs, "\n"))
}

func autoWork(roots []string) []string {
	var dirs []string
	for _, base := range roots {
		if !standardManager(base) {
			continue
		}
		for _, d := range workChoices(base) {
			if !slices.ContainsFunc(dirs, func(p string) bool { return strings.EqualFold(p, d) }) {
				dirs = append(dirs, d)
			}
		}
	}
	return dirs
}
