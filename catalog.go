package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The embedded file contains only public PlayerCharacterData/*/hash.json
// metadata and its source revisions. See tools/catalog.py and THIRD_PARTY.md.
//
//go:embed data/history.json
var embedded []byte

const (
	maxCatalog  = 32 << 20
	maxProfile  = 1 << 20
	maxProfiles = 1024
)

var (
	hashRE = regexp.MustCompile(`^[0-9a-f]{8}$`)
	oidRE  = regexp.MustCompile(`^[0-9a-f]{40}$`)
	dateRE = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
)

type Library struct {
	Schema int                  `json:"schema"`
	Head   string               `json:"head"`
	Date   string               `json:"date"`
	Agents map[string][]Edition `json:"agents"`
}

type Edition struct {
	Rev     string `json:"rev"`
	Date    string `json:"date"`
	Blob    string `json:"blob,omitempty"`
	Deleted bool   `json:"deleted,omitempty"`
	Parts   []Part `json:"parts,omitempty"`
}

type Part struct {
	Name     string       `json:"component_name"`
	Draw     string       `json:"draw_vb"`
	Position string       `json:"position_vb"`
	Blend    string       `json:"blend_vb"`
	Texcoord string       `json:"texcoord_vb"`
	IB       string       `json:"ib"`
	Starts   []int        `json:"object_indexes"`
	Counts   []int        `json:"object_index_counts"`
	Labels   []string     `json:"object_classifications"`
	Textures [][][]string `json:"texture_hashes"`
}

type Info struct {
	Date     string `json:"date"`
	Head     string `json:"head"`
	Profiles int    `json:"profiles"`
	Versions int    `json:"versions"`
	Known    int    `json:"known"`
	Changes  int    `json:"changes"`
	Source   string `json:"source"`
	Note     string `json:"note,omitempty"`
}

func canonical(h string) string {
	return strings.TrimPrefix(strings.ToLower(strings.TrimSpace(h)), "0x")
}
func labelOK(s string) bool {
	return len(s) <= 160 && s != "" && s != "." && s != ".." && strings.TrimSpace(s) == s &&
		!strings.ContainsAny(s, "/\\:|") && !strings.ContainsRune(s, utf8.RuneError) &&
		strings.IndexFunc(s, unicode.IsControl) < 0
}

// Some dumps provide a single component with only position/IB hashes.
// Texture alignment is accepted only when a label exists for every group.
func validateParts(parts []Part) error {
	if len(parts) == 0 || len(parts) > 512 {
		return errors.New("角色部件为空或数量超限")
	}
	names := map[string]bool{}
	for i := range parts {
		p := &parts[i]
		key := strings.ToLower(p.Name)
		if !labelOK(p.Name) || names[key] {
			return fmt.Errorf("部件名为空、重复或无效 %q", p.Name)
		}
		names[key] = true
		for _, hp := range []*string{&p.Draw, &p.Position, &p.Blend, &p.Texcoord, &p.IB} {
			h := canonical(*hp)
			if *hp != "" && !hashRE.MatchString(h) {
				return fmt.Errorf("%s 的资源哈希无效 %q", p.Name, *hp)
			}
			*hp = h
		}
		n := len(p.Labels)
		if n > 1024 || (len(p.Starts) > 0 && len(p.Starts) != n) || (len(p.Counts) > 0 && len(p.Counts) != n) || (len(p.Textures) > 0 && len(p.Textures) != n) {
			return fmt.Errorf("%s 的分组、索引或贴图数量不一致", p.Name)
		}
		labels := map[string]bool{}
		starts := map[int]bool{}
		for j, label := range p.Labels {
			k := strings.ToLower(label)
			if !labelOK(label) || labels[k] {
				return fmt.Errorf("%s 的分组名重复或无效", p.Name)
			}
			labels[k] = true
			if len(p.Starts) > 0 {
				x := p.Starts[j]
				if x < 0 || x > 0x7fffffff || starts[x] {
					return fmt.Errorf("%s 起始索引无效或重复", p.Name)
				}
				starts[x] = true
			}
			if len(p.Counts) > 0 && (p.Counts[j] < 0 || p.Counts[j] > 0x7fffffff) {
				return fmt.Errorf("%s 索引数量无效", p.Name)
			}
		}
		for _, group := range p.Textures {
			for _, t := range group {
				if len(t) != 3 || !labelOK(t[0]) || !hashRE.MatchString(canonical(t[2])) {
					return fmt.Errorf("%s 贴图记录无效", p.Name)
				}
				t[2] = canonical(t[2])
			}
		}
	}
	return nil
}

func decodeLibrary(b []byte) (*Library, error) {
	var lib Library
	if len(b) > maxCatalog || !utf8.Valid(b) {
		return nil, errors.New("资料库过大或编码异常")
	}
	if err := json.Unmarshal(b, &lib); err != nil {
		return nil, err
	}
	if lib.Schema != 1 || !oidRE.MatchString(lib.Head) || !dateRE.MatchString(lib.Date) || len(lib.Agents) == 0 || len(lib.Agents) > maxProfiles {
		return nil, errors.New("不支持的资料库格式")
	}
	seen := map[string]bool{}
	for name, history := range lib.Agents {
		key := strings.ToLower(name)
		if len(history) == 0 || !labelOK(name) || seen[key] {
			return nil, fmt.Errorf("无效的角色目录 %q", name)
		}
		seen[key] = true
		for _, ed := range history {
			if !oidRE.MatchString(ed.Rev) || !dateRE.MatchString(ed.Date) || (!ed.Deleted && !oidRE.MatchString(ed.Blob)) {
				return nil, fmt.Errorf("版本信息无效 %s", name)
			}
			if ed.Deleted {
				continue
			}
			if err := validateParts(ed.Parts); err != nil {
				return nil, fmt.Errorf("%s %s · %w", name, ed.Date, err)
			}
		}
	}
	return &lib, nil
}

func readLimit(r io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("文件超出 %d KiB 的读取上限", limit>>10)
	}
	return data, nil
}
func readRegular(path string, limit int64) ([]byte, error) {
	st, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() || isLink(st) {
		return nil, fmt.Errorf("请使用普通文件 %s", path)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return readLimit(f, limit)
}
func parseParts(b []byte) ([]Part, error) {
	var parts []Part
	if !utf8.Valid(b) {
		return nil, errors.New("hash.json 应使用 UTF-8")
	}
	if err := json.Unmarshal(bytes.TrimPrefix(b, []byte{0xef, 0xbb, 0xbf}), &parts); err != nil {
		return nil, err
	}
	return parts, validateParts(parts)
}

type profiles map[string]Edition

// A local source is a single hash.json or a collection of named character
// directories. Do not guess the identity of two differently named folders.
func readProfiles(path string) (profiles, error) {
	base, err := cleanInput(path)
	if err != nil {
		return nil, err
	}
	st, err := os.Lstat(base)
	if err != nil {
		return nil, err
	}
	if isLink(st) {
		return nil, errors.New("资料路径不能是链接")
	}
	if st.IsDir() {
		sub := filepath.Join(base, "PlayerCharacterData")
		if s, e := os.Lstat(sub); e == nil && s.IsDir() && !isLink(s) {
			base = sub
		}
	} else if !strings.EqualFold(filepath.Base(base), "hash.json") {
		return nil, errors.New("请选择角色资料目录或名为 hash.json 的文件")
	}
	out := profiles{}
	known := map[string]bool{}
	total, entries := 0, 0
	err = filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		entries++
		if entries > 100000 {
			return errors.New("资料目录太大，请直接选 PlayerCharacterData")
		}
		if d.IsDir() {
			if p != base && skipDir(d.Name()) {
				return fs.SkipDir
			}
			if s, e := d.Info(); e != nil {
				return e
			} else if isLink(s) {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.EqualFold(d.Name(), "hash.json") {
			return nil
		}
		name := filepath.Base(filepath.Dir(p))
		low := strings.ToLower(name)
		if !labelOK(name) || known[low] {
			return fmt.Errorf("资料中的角色名重复或无效 %q", name)
		}
		known[low] = true
		b, err := readRegular(p, maxProfile)
		if err != nil {
			return err
		}
		total += len(b)
		if total > maxCatalog || len(out) >= maxProfiles {
			return errors.New("角色资料超过上限")
		}
		parts, err := parseParts(b)
		if err != nil {
			return fmt.Errorf("%s · %w", p, err)
		}
		out[name] = Edition{Parts: parts, Date: "本地"}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, errors.New("未找到 hash.json，请选择 PlayerCharacterData 或其角色子目录")
	}
	return out, nil
}

func localLibrary(oldPath, newPath string) (*Library, error) {
	before, err := readProfiles(oldPath)
	if err != nil {
		return nil, fmt.Errorf("旧版资料 · %w", err)
	}
	after, err := readProfiles(newPath)
	if err != nil {
		return nil, fmt.Errorf("新版资料 · %w", err)
	}
	lib := &Library{Agents: map[string][]Edition{}, Date: "本地对比"}
	oldKeys := map[string]string{}
	for name, ed := range before {
		oldKeys[strings.ToLower(name)] = name
		ed.Date = "旧版"
		lib.Agents[name] = []Edition{ed, {Deleted: true, Date: "新版"}}
	}
	common := 0
	for name, ed := range after {
		ed.Date = "新版"
		if oldName, ok := oldKeys[strings.ToLower(name)]; ok {
			common++
			lib.Agents[oldName][1] = ed
		} else {
			lib.Agents[name] = []Edition{ed}
		}
	}
	if common == 0 {
		return nil, errors.New("两份资料里没有同名角色。请确保路径为 旧版/角色名/hash.json 和 新版/角色名/hash.json")
	}
	return lib, nil
}

// A slot is a semantic resource identity. Textures additionally require the
// same object classification (A/B/...) and texture name, never array position.
type slot struct{ Agent, Part, Kind, Group string }
type binding struct {
	Key  slot
	Part *Part
	Hash string
	Date string
}
type Catalog struct {
	Frame     *frameIndex
	Reference *refIndex
	Scope     map[string]bool
	Info      Info
	History   map[string][]binding
	Current   map[slot][]binding
	ByName    map[string][]binding
	Agents    []string
}

func (s slot) id() slot {
	return slot{strings.ToLower(s.Agent), strings.ToLower(s.Part), strings.ToLower(s.Kind), strings.ToLower(s.Group)}
}
func kindName(kind string) string {
	switch kind {
	case "ib":
		return "IB"
	case "draw_vb":
		return "VertexLimitRaise"
	case "position_vb":
		return "Position"
	case "blend_vb":
		return "Blend"
	case "texcoord_vb":
		return "Texcoord"
	default:
		return kind
	}
}
func eachSlot(name string, ed Edition, fn func(binding)) {
	for i := range ed.Parts {
		p := &ed.Parts[i]
		emit := func(kind, group, h string) {
			if h != "" && h != "00000000" {
				fn(binding{slot{name, p.Name, kind, group}, p, h, ed.Date})
			}
		}
		emit("ib", "", p.IB)
		emit("draw_vb", "", p.Draw)
		emit("position_vb", "", p.Position)
		emit("blend_vb", "", p.Blend)
		emit("texcoord_vb", "", p.Texcoord)
		for j, group := range p.Textures {
			for _, tex := range group {
				emit(tex[0], p.Labels[j], tex[2])
			}
		}
	}
}

func buildCatalog(lib *Library, source string) *Catalog {
	cat := &Catalog{Info: Info{Head: lib.Head, Date: lib.Date, Source: source}, History: map[string][]binding{}, Current: map[slot][]binding{}, ByName: map[string][]binding{}}
	for name := range lib.Agents {
		cat.Agents = append(cat.Agents, name)
	}
	slices.Sort(cat.Agents)
	for _, name := range cat.Agents {
		h := lib.Agents[name]
		if !h[len(h)-1].Deleted {
			cat.Info.Profiles++
		}
		for i := len(h) - 1; i >= 0; i-- {
			if h[i].Deleted {
				continue
			}
			cat.Info.Versions++
			eachSlot(name, h[i], func(b binding) {
				cat.History[b.Hash] = append(cat.History[b.Hash], b)
				if i == len(h)-1 {
					id := b.Key.id()
					cat.Current[id] = append(cat.Current[id], b)
					for _, key := range b.sectionKeys() {
						cat.ByName[key] = append(cat.ByName[key], b)
					}
				}
			})
		}
	}
	cat.Info.Known = len(cat.History)
	for old, list := range cat.History {
		if slices.ContainsFunc(list, func(o binding) bool {
			return slices.ContainsFunc(cat.Current[o.Key.id()], func(n binding) bool { return n.Hash != old })
		}) {
			cat.Info.Changes++
		}
	}
	return cat
}
