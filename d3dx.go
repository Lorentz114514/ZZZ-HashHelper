package main

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

//go:embed plugins/ZZZSlots/main.py plugins/ZZZSlots/agents.json plugins/ZZZSlots/description.txt LICENSE THIRD_PARTY.md
var bundledSlots embed.FS

const (
	managerEXE = "d3dxSkinManage.exe"
	slotPlugin = "plugins/ZZZSlots"
)

var pluginParts = []string{"agents.json", "description.txt", "LICENSE", "THIRD_PARTY.md", "main.py"}

func slotFile(name string) ([]byte, error) {
	if name == "LICENSE" || name == "THIRD_PARTY.md" {
		return bundledSlots.ReadFile(name)
	}
	return bundledSlots.ReadFile(slotPlugin + "/" + name)
}

type managerInfo struct {
	Root   string   `json:"root"`
	Status string   `json:"status"`
	Users  []string `json:"users"`
	ID     string   `json:"id,omitempty"`
	dir    os.FileInfo
}

// Only offer automatic upgrade for a recognized, unmodified v1.1.0 plugin.
// Preserve the entire old folder outside the loader path before switching.
var originalPlugin = map[string]string{
	"main.py":         "ba7637ef52c2881b26db74352ace01198cc65e8f9bf30262ef2a06d0ca4a2b00",
	"description.txt": "63f568ec01eafd587ab7b60bc265446d383964cfff2fdfc2cac88420d190f212",
	"agents.json":     "0c442510d28bd40394e9eac5eb3b8d822d3352564ddc2eb9195ecf0e75f65ca8",
}

func priorPlugin(root *os.Root) bool {
	for name, sum := range originalPlugin {
		data, _, err := readAt(root, slotPlugin+"/"+name, 2<<20)
		if err != nil || digest(data) != sum {
			return false
		}
	}
	return true
}

func findManager(input string) string {
	dir, err := cleanInput(input)
	if err != nil {
		return ""
	}
	if strings.EqualFold(filepath.Base(dir), managerEXE) {
		dir = filepath.Dir(dir)
	}
	if !hasDir(dir) {
		return ""
	}
	for i := 0; i < 7 && filepath.Dir(dir) != dir; i++ {
		if standardManager(dir) {
			return dir
		}
		dir = filepath.Dir(dir)
	}
	return ""
}
func managerGuess(mods string) string {
	exe, _ := os.Executable()
	working, _ := os.Getwd()
	for _, start := range []string{mods, filepath.Dir(exe), working} {
		if dir := findManager(start); dir != "" {
			return dir
		}
	}
	for _, base := range []string{filepath.Dir(exe), working, os.Getenv("LOCALAPPDATA"), os.Getenv("APPDATA"), os.Getenv("PROGRAMFILES")} {
		if base != "" {
			if dir := findManager(filepath.Join(base, "d3dxSkinManage")); dir != "" {
				return dir
			}
		}
	}
	return ""
}

func inspectManager(input string) (*managerInfo, error) {
	dir := findManager(input)
	if dir == "" {
		return nil, errors.New("未识别 numlinka 管理器。请先登录一次，再选择包含 d3dxSkinManage.exe 和 home 的目录")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	st, err := root.Stat(".")
	if err != nil {
		return nil, err
	}
	m := &managerInfo{Root: dir, dir: st, Status: "ready", Users: []string{}, ID: randomID(16)}
	if _, err = checked(root, "home"); err != nil {
		return nil, err
	}
	home, err := root.Open("home")
	if err != nil {
		return nil, err
	}
	users, err := home.ReadDir(1024)
	home.Close()
	if len(users) == 0 && err != nil {
		return nil, errors.New("未找到用户，请先在 D3dx 中登录一次绝区零")
	}
	for _, entry := range users {
		if !entry.IsDir() || !labelOK(entry.Name()) {
			continue
		}
		if d, e := checked(root, "home/"+entry.Name()+"/classification"); e == nil && d.IsDir() {
			m.Users = append(m.Users, entry.Name())
		}
	}
	slices.Sort(m.Users)
	if len(m.Users) == 0 {
		return nil, errors.New("没有找到用户的 classification 目录。请先登录一次，并检查用户目录是否为链接")
	}
	for _, rel := range []string{"plugins", slotPlugin} {
		d, e := checked(root, rel)
		if os.IsNotExist(e) {
			return m, nil
		}
		if e != nil || !d.IsDir() {
			return nil, fmt.Errorf("插件路径无效或是链接 · %s", rel)
		}
	}
	if priorPlugin(root) {
		m.Status = "upgrade"
		return m, nil
	}
	m.ID = ""
	m.Status = "installed"
	for _, file := range []string{"agents.json", "description.txt", "main.py"} {
		expected, e := slotFile(file)
		existing, _, err := readAt(root, slotPlugin+"/"+file, 2<<20)
		if e != nil || err != nil || !bytes.Equal(existing, expected) {
			m.Status = "conflict"
			break
		}
	}
	return m, nil
}

func installSlots(preview *managerInfo, id string) (*managerInfo, error) {
	if preview == nil || (preview.Status != "ready" && preview.Status != "upgrade") || id == "" || id != preview.ID {
		return nil, errors.New("请先重新检测管理器")
	}
	m, err := inspectManager(preview.Root)
	if err != nil {
		return nil, err
	}
	if m.Status != preview.Status || !os.SameFile(m.dir, preview.dir) || m.Root != preview.Root {
		return nil, errors.New("管理器或插件目录已变化，未覆盖现有文件，请重新检测")
	}
	root, err := os.OpenRoot(m.Root)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	if st, e := root.Stat("."); e != nil || !os.SameFile(st, m.dir) {
		return nil, errors.New("管理器目录已变化")
	}
	if err := root.Mkdir("plugins", 0755); err != nil && !os.IsExist(err) {
		return nil, err
	}
	if d, e := checked(root, "plugins"); e != nil || !d.IsDir() {
		return nil, errors.New("插件目录不可用")
	}
	// Stage outside the loader's search path. It must never see a half-written plugin.
	tmp := ".zzz-slots-" + randomID(10)
	if err := root.Mkdir(tmp, 0700); err != nil {
		return nil, err
	}
	defer func() { _ = root.RemoveAll(tmp) }()
	for _, file := range pluginParts {
		data, err := slotFile(file)
		if err != nil {
			return nil, err
		}
		rel := tmp + "/" + file
		if err := putFile(root, rel, data, 0644, false); err != nil {
			return nil, err
		}
		got, _, e := readAt(root, rel, 2<<20)
		if e != nil || !bytes.Equal(got, data) {
			return nil, errors.New("插件文件校验失败")
		}
	}
	old := ""
	if m.Status == "upgrade" {
		if !priorPlugin(root) {
			return nil, errors.New("旧插件已修改，取消升级")
		}
		old = "ZZZSlots-v1.1.0-backup-" + randomID(6)
		if err := root.Rename(filepath.FromSlash(slotPlugin), old); err != nil {
			return nil, err
		}
	} else if _, err := checked(root, slotPlugin); !os.IsNotExist(err) {
		return nil, errors.New("插件目录已存在或不可写，未覆盖")
	}
	if err := root.Rename(tmp, filepath.FromSlash(slotPlugin)); err != nil {
		if old != "" {
			if e := root.Rename(old, filepath.FromSlash(slotPlugin)); e != nil {
				return nil, fmt.Errorf("请从 %s 恢复旧插件 · %w", old, e)
			}
		}
		return nil, err
	}
	return inspectManager(m.Root)
}
