package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

const (
	backupName = "DISABLED_ZZZHashBackups"
	maxINI     = 16 << 20
	maxTotal   = 256 << 20
	maxRows    = 100000
	maxFiles   = 20000
)

type Summary struct {
	Files   int `json:"files"`
	Skipped int `json:"skipped"`
	Ready   int `json:"ready"`
	Review  int `json:"review"`
	Blocked int `json:"blocked"`
	Current int `json:"current"`
	Unknown int `json:"unknown"`
}
type Plan struct {
	ID       string   `json:"id"`
	Root     string   `json:"root"`
	Source   Info     `json:"source"`
	Summary  Summary  `json:"summary"`
	Rows     []Row    `json:"rows"`
	Notices  []string `json:"notices"`
	Demo     bool     `json:"demo,omitempty"`
	files    map[string]string
	rootInfo os.FileInfo
}

func randomID(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
func digest(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

func cleanInput(input string) (string, error) {
	p := strings.TrimSpace(input)
	if len(p) >= 2 && p[0] == '"' && p[len(p)-1] == '"' {
		p = p[1 : len(p)-1]
	}
	if p == "" {
		return "", errors.New("请先选择目录")
	}
	if strings.IndexByte(p, 0) >= 0 || strings.HasPrefix(p, "//") || strings.HasPrefix(p, `\\`) {
		return "", errors.New("请使用本地磁盘路径")
	}
	v, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	if filepath.Dir(v) == v {
		return "", errors.New("不要选整个磁盘，请选择 Mods 或角色目录")
	}
	if runtime.GOOS == "windows" && strings.HasPrefix(v, `\\`) {
		return "", errors.New("请选择本地目录")
	}
	return v, nil
}

func skipDir(name string) bool {
	n := strings.ToLower(name)
	if n == strings.ToLower(workBackup) || n == "mod_temp" || n == "mods_temp" || strings.HasPrefix(n, ".") || strings.HasPrefix(n, "disabled") || strings.HasPrefix(n, "frameanalysis-") ||
		strings.HasPrefix(n, "backup_") || strings.HasPrefix(n, "backup-") {
		return true
	}
	switch n {
	case "gimi", "srmi", "wwmi", "himi", "efmi", "backup", "backups", "bak", "core", "shaderfixes", "shadercache", "shaderfromgame", "cache", "recycle.bin", "__macosx", "备份", "模组备份", "zzmi_core":
		return true
	}
	return strings.HasSuffix(n, ".bak") || strings.HasSuffix(n, ".backup") || strings.HasSuffix(n, "_backup")
}
func skipINI(name string) bool {
	n := strings.ToLower(name)
	if !strings.HasSuffix(n, ".ini") || skipDir(n) || strings.HasPrefix(n, "bak_") {
		return true
	}
	switch n {
	case "desktop.ini", "d3dx.ini", "d3dx_user.ini", "d3dx_settings.ini", "d3d11.ini", "dxgi.ini", "xxmi.ini", "zzmi.ini", "reshade.ini":
		return true
	}
	for _, end := range []string{".bak.ini", "-backup.ini", "_backup.ini", ".backup.ini", ".orig.ini", ".old.ini", "_bak.ini", "_disabled.ini"} {
		if strings.HasSuffix(n, end) {
			return true
		}
	}
	return false
}
func hasDir(p string) bool { s, err := os.Lstat(p); return err == nil && s.IsDir() && !isLink(s) }
func modsPath(input string) (string, error) {
	dir, err := cleanInput(input)
	if err != nil {
		return "", err
	}
	if strings.EqualFold(filepath.Base(dir), "d3dx.ini") {
		dir = filepath.Dir(dir)
	}
	if !hasDir(dir) {
		return "", fmt.Errorf("请选本地 Mods 文件夹，目录不存在或为链接 %s", dir)
	}
	if dirs, e := choicesFor(dir); e != nil {
		return "", e
	} else if len(dirs) > 0 {
		dir, err = onlyWork(dirs)
		if err != nil {
			return "", err
		}
	}
	if !strings.EqualFold(filepath.Base(dir), "Mods") {
		for _, sub := range []string{filepath.Join("ZZMI", "Mods"), "Mods"} {
			if hasDir(filepath.Join(dir, sub)) {
				dir = filepath.Join(dir, sub)
				break
			}
		}
	}
	// Resolve stable path and disallow selecting a disabled tree directly.
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", err
	}
	if filepath.Dir(real) == real {
		return "", errors.New("请选 Mods 目录")
	}
	for p := real; p != filepath.Dir(p); p = filepath.Dir(p) {
		name := filepath.Base(p)
		if strings.EqualFold(name, "Mods") {
			break
		}
		if skipDir(name) {
			return "", fmt.Errorf("请不要直接扫描已停用、备份或系统目录 %s", name)
		}
	}
	return real, nil
}

func detectMods() string {
	exe, _ := os.Executable()
	cwd, _ := os.Getwd()
	bases := []string{filepath.Dir(exe), cwd}
	for _, key := range []string{"APPDATA", "LOCALAPPDATA", "PROGRAMFILES"} {
		if v := os.Getenv(key); v != "" {
			bases = append(bases, filepath.Join(v, "XXMI Launcher"))
		}
	}
	for _, base := range bases {
		if strings.EqualFold(filepath.Base(base), "Mods") && hasDir(base) {
			return base
		}
		for _, sub := range []string{filepath.Join("ZZMI", "Mods"), "Mods"} {
			if p := filepath.Join(base, sub); hasDir(p) {
				return p
			}
		}
	}
	return ""
}

func validINI(rel string) bool {
	if !fs.ValidPath(rel) || !filepath.IsLocal(rel) || strings.ContainsAny(rel, "\\:") || skipINI(filepath.Base(rel)) {
		return false
	}
	for _, part := range strings.Split(rel, "/") {
		if skipDir(part) || strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") {
			return false
		}
	}
	return true
}

// Reject links and Windows junctions even if they point back inside this root.
func checked(root *os.Root, rel string) (os.FileInfo, error) {
	if !fs.ValidPath(rel) || !filepath.IsLocal(rel) || strings.ContainsAny(rel, "\\:") {
		return nil, errors.New("非法相对路径")
	}
	var name string
	var st os.FileInfo
	var err error
	for _, s := range strings.Split(rel, "/") {
		name = filepath.Join(name, s)
		st, err = root.Lstat(name)
		if err != nil {
			return nil, err
		}
		if isLink(st) {
			return nil, fmt.Errorf("跳过链接 %s", rel)
		}
	}
	return st, nil
}
func readAt(root *os.Root, rel string, limit int64) ([]byte, os.FileInfo, error) {
	st, err := checked(root, rel)
	if err != nil {
		return nil, nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, nil, fmt.Errorf("%s 不是普通文件", rel)
	}
	f, err := root.Open(filepath.FromSlash(rel))
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	actual, err := f.Stat()
	if err != nil {
		return nil, nil, err
	}
	if !os.SameFile(st, actual) {
		return nil, nil, fmt.Errorf("%s 在读取时被替换", rel)
	}
	b, err := readLimit(f, limit)
	return b, actual, err
}

func (p *Plan) notice(s string) {
	if len(p.Notices) < 100 {
		p.Notices = append(p.Notices, s)
	}
}
func newPlan(cat *Catalog, manual Manual) *Plan {
	p := &Plan{ID: randomID(16), Source: cat.Info, files: map[string]string{}, Rows: []Row{}, Notices: []string{}}
	if cat.Frame != nil || cat.Reference != nil {
		p.notice(cat.Info.Note)
	}
	if manual != nil {
		p.Source = Info{Source: "手动对照表", Known: len(manual), Changes: len(manual), Date: "本地"}
	}
	return p
}
func (p *Plan) addDoc(cat *Catalog, manual Manual, rel string, raw []byte) error {
	d, err := parseINI(raw)
	if err != nil {
		return err
	}
	p.Summary.Files++
	start := len(p.Rows)
	anchors := cat.anchors(d)
	for _, s := range d.sections {
		if s.hash == nil && s.problem == "" {
			continue
		}
		row := cat.match(s, manual, anchors)
		row.ID = len(p.Rows) + 1
		row.Path = rel
		p.Rows = append(p.Rows, row)
	}
	checkConvergence(p.Rows[start:])
	for i := start; i < len(p.Rows); i++ {
		r := p.Rows[i]
		if r.selectable() {
			if _, ok := p.files[rel]; !ok {
				p.files[rel] = digest(raw)
			}
		}
		switch r.Status {
		case ready:
			p.Summary.Ready++
		case review:
			p.Summary.Review++
		case current:
			p.Summary.Current++
		case blocked:
			p.Summary.Blocked++
		case unknown:
			p.Summary.Unknown++
		}
	}
	return nil
}
func scan(input string, cat *Catalog, manual Manual) (*Plan, error) {
	dir, err := modsPath(input)
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	p := newPlan(cat, manual)
	p.Root = dir
	if workMods(dir) {
		p.notice("D3dx · 只扫描已解压的启用项，跳过 disabled- 停用缓存。修复只影响工作副本，清缓存或重新解压后需要重新扫描。")
	}
	p.rootInfo, err = root.Stat(".")
	if err != nil {
		return nil, err
	}
	total, visited := 0, 0
	err = fs.WalkDir(root.FS(), ".", func(rel string, d fs.DirEntry, e error) error {
		visited++
		if visited > 500000 {
			return errors.New("目录文件过多，请选择较小的 Mod 子目录")
		}
		if e != nil {
			if rel == "." {
				return e
			}
			p.notice(fmt.Sprintf("跳过 %s · %v", rel, e))
			p.Summary.Skipped++
			return nil
		}
		if rel == "." {
			return nil
		}
		if d.IsDir() {
			if skipDir(d.Name()) {
				p.Summary.Skipped++
				return fs.SkipDir
			}
			if st, err := d.Info(); err != nil || isLink(st) {
				p.Summary.Skipped++
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(strings.ToLower(d.Name()), ".ini") {
			return nil
		}
		if !validINI(rel) {
			p.Summary.Skipped++
			return nil
		}
		if p.Summary.Files >= maxFiles {
			return errors.New("配置数量过多，请缩小扫描目录")
		}
		data, _, err := readAt(root, rel, maxINI)
		if err == nil {
			total += len(data)
			if total > maxTotal {
				return errors.New("配置总量过大，请选择较小的 Mod 子目录")
			}
			err = p.addDoc(cat, manual, rel, data)
			if len(p.Rows) > maxRows {
				return errors.New("覆盖段过多，请选择较小的 Mod 子目录")
			}
		}
		if err != nil {
			p.Summary.Skipped++
			p.notice(fmt.Sprintf("跳过 %s · %v", rel, err))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	p.crossFileCheck()
	if p.Summary.Files == 0 && workMods(dir) {
		p.notice("请在 D3dx 选择角色并启用一个含 INI 的 Mod，等待解压完成后再扫描。")
	} else if p.Summary.Files == 0 {
		p.notice("未找到可读的 Mod INI，请确认目录并解压 Mod 压缩包。")
	}
	if len(p.Rows) == 0 && p.Summary.Files > 0 {
		p.notice("没有找到含有效 hash 字段的 TextureOverride 段。")
	}
	if len(p.Notices) >= 100 {
		p.Notices = append(p.Notices, "只显示前 100 条提示。")
	}
	return p, nil
}
func (p *Plan) readyIDs() []int {
	var ids []int
	for _, r := range p.Rows {
		if r.Status == ready {
			ids = append(ids, r.ID)
		}
	}
	return ids
}
func (p *Plan) selection(ids []int, confirmed bool) (map[string][]change, []string, error) {
	if p.Demo || p.rootInfo == nil {
		return nil, nil, errors.New("示例仅供预览")
	}
	if len(ids) == 0 {
		return nil, nil, errors.New("请先选择要修复的记录")
	}
	seen := map[int]bool{}
	edits := map[string][]change{}
	var paths []string
	for _, id := range ids {
		if id <= 0 || id > len(p.Rows) || seen[id] {
			return nil, nil, errors.New("选择无效或重复，请重新扫描")
		}
		seen[id] = true
		r := p.Rows[id-1]
		if !r.selectable() || len(r.Changes) == 0 || !validINI(r.Path) || p.files[r.Path] == "" {
			return nil, nil, errors.New("所选记录不能修改")
		}
		if r.Status == review && !confirmed {
			return nil, nil, errors.New("所选项目中有需要手动确认的修改")
		}
		if _, ok := edits[r.Path]; !ok {
			paths = append(paths, r.Path)
		}
		edits[r.Path] = append(edits[r.Path], r.Changes...)
	}
	slices.Sort(paths)
	return edits, paths, nil
}
