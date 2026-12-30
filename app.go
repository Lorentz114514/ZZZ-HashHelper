package main

import (
	_ "embed"
	"errors"
	"slices"
	"strings"
)

type ScanRequest struct {
	Root  string `json:"root"`
	Mode  string `json:"mode"`
	Old   string `json:"old"`
	New   string `json:"new"`
	Rules string `json:"rules"`
}

// Compare a fresh single-character dump to the installed history. Unchanged
// profiles are retained only as a collision check; do not migrate their mods.
func newDump(base *Library, dir string) (*Catalog, error) {
	profiles, err := readProfiles(dir)
	if err != nil {
		return nil, err
	}
	out := &Library{Agents: map[string][]Edition{}, Date: "本地新版"}
	for name, h := range base.Agents {
		out.Agents[name] = slices.Clone(h)
	}
	names := map[string]bool{}
	for name, ed := range profiles {
		target := name
		for k := range base.Agents {
			if strings.EqualFold(k, name) {
				target = k
				break
			}
		}
		ed.Date = "本地新版"
		out.Agents[target] = append(out.Agents[target], ed)
		names[target] = true
	}
	cat := buildCatalog(out, "本地新版对照")
	// Filtering by the old hash alone could discard a known shared slot.
	// Keep its other owners as blockers, never as additional edit targets.
	cat.Scope = names
	cat.Info.Profiles = len(names)
	return cat, nil
}

func (db *database) plan(req ScanRequest) (*Plan, error) {
	cat := db.catalog
	var rules Manual
	var err error
	switch req.Mode {
	case "library", "":
	case "local":
		if strings.TrimSpace(req.New) == "" {
			return nil, errors.New("请提供新版角色资料目录")
		}
		if strings.TrimSpace(req.Old) == "" {
			cat, err = newDump(db.library, req.New)
		} else {
			var lib *Library
			lib, err = localLibrary(req.Old, req.New)
			if err == nil {
				cat = buildCatalog(lib, "本地新旧对照")
			}
		}
	case "reference":
		cat, err = referenceCatalog(db.catalog, req.Root, req.New)
	case "frame":
		cat, err = frameCatalog(db.catalog, req.New)
	case "manual":
		rules, err = parseManual(req.Rules)
	default:
		return nil, errors.New("无法识别的资料来源")
	}
	if err != nil {
		return nil, err
	}
	return scan(req.Root, cat, rules)
}

//go:embed examples/Mods/示例/安比.ini
var demoAnby []byte

//go:embed examples/Mods/示例/艾莲.ini
var demoEllen []byte

//go:embed examples/Mods/示例/蕾米埃尔.ini
var demoRemielle []byte

func demoPlan() (*Plan, error) {
	lib, err := decodeLibrary(embedded)
	if err != nil {
		return nil, err
	}
	cat := buildCatalog(lib, "示例 · 内置资料")
	p := newPlan(cat, nil)
	p.Demo = true
	for _, item := range []struct {
		name string
		b    []byte
	}{{"安比", demoAnby}, {"艾莲", demoEllen}, {"蕾米埃尔", demoRemielle}} {
		if err := p.addDoc(cat, nil, "示例/"+item.name+".ini", item.b); err != nil {
			return nil, err
		}
	}
	return p, nil
}

type Resource struct {
	Agent    string   `json:"agent"`
	Name     string   `json:"name"`
	Part     string   `json:"part"`
	Group    string   `json:"group,omitempty"`
	Kind     string   `json:"kind"`
	Hash     string   `json:"hash"`
	Previous []string `json:"previous,omitempty"`
	Date     string   `json:"date"`
}

func resources(lib *Library) []Resource {
	var list []Resource
	names := make([]string, 0, len(lib.Agents))
	for n := range lib.Agents {
		names = append(names, n)
	}
	slices.Sort(names)
	for _, name := range names {
		h := lib.Agents[name]
		latest := h[len(h)-1]
		if latest.Deleted {
			continue
		}
		past := map[slot][]string{}
		for i := len(h) - 2; i >= 0; i-- {
			eachSlot(name, h[i], func(b binding) {
				k := b.Key.id()
				if !slices.Contains(past[k], b.Hash) {
					past[k] = append(past[k], b.Hash)
				}
			})
		}
		eachSlot(name, latest, func(b binding) {
			k := b.Key
			var old []string
			for _, v := range past[k.id()] {
				if v != b.Hash {
					old = append(old, v)
				}
			}
			list = append(list, Resource{name, displayName(name), k.Part, k.Group, kindName(k.Kind), b.Hash, old, b.Date})
		})
	}
	return list
}
