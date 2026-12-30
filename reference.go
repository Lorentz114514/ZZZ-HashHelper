package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
)

// A reference is a separate, known-working Mod folder. Only recognizable
// buffer slots can be evidence. Never copy commands or asset paths.
type refGuard struct {
	indices
	key string
}
type refValue struct {
	hash, issue string
	proof       map[refGuard]string
}
type refIndex struct {
	slots map[slot]*refValue
	seen  map[string]bool
}

// A guard can refer to a particular object group. When present, require the
// exact same normalized section name and guard values on both sides.
func referenceGuard(s *section) refGuard {
	v := refGuard{indices: s.indexes()}
	if v.first >= 0 || v.count >= 0 {
		v.key = s.key()
	}
	return v
}
func oneBuffer(list []binding) (binding, bool) {
	if len(list) == 0 || list[0].Key.Group != "" {
		return binding{}, false
	}
	id := list[0].Key.id()
	return list[0], !slices.ContainsFunc(list[1:], func(b binding) bool { return b.Key.id() != id })
}

func referenceCatalog(base *Catalog, root, source string) (*Catalog, error) {
	dir, err := modsPath(root)
	if err != nil {
		return nil, err
	}
	ref, err := modsPath(source)
	if err != nil {
		return nil, fmt.Errorf("参考 Mod · %w", err)
	}
	within := func(a, b string) bool { rel, e := filepath.Rel(a, b); return e == nil && filepath.IsLocal(rel) }
	if within(dir, ref) || within(ref, dir) {
		return nil, errors.New("请将参考 Mod 单独解压到待修复目录之外，两边目录不能重叠")
	}
	// The regular planner also validates duplicate sections and excludes
	// disabled configs, reparse points and backups. Its edit plan is discarded.
	p, err := scan(ref, base, nil)
	if err != nil {
		return nil, err
	}
	if len(p.Notices) > 0 {
		return nil, fmt.Errorf("参考 Mod 读取不完整 · %s", p.Notices[0])
	}
	idx := &refIndex{slots: map[slot]*refValue{}, seen: map[string]bool{}}
	type anchor struct{ file, component string }
	known := map[anchor]string{}
	reverse := map[string]map[slot]bool{}
	for _, r := range p.Rows {
		if r.Old != "" {
			idx.seen[r.Old] = true
		}
		b, ok := oneBuffer(base.ByName[(&section{name: r.Section}).key()])
		if !ok || r.Old == "" {
			continue
		}
		if reverse[r.Old] == nil {
			reverse[r.Old] = map[slot]bool{}
		}
		reverse[r.Old][b.Key.id()] = true
		old, unique := oneBuffer(base.History[r.Old])
		if r.Status != blocked && r.Old == b.Hash && unique && old.Key.id() == b.Key.id() {
			known[anchor{r.Path, anchorKey(b)}] = r.Old
		}
	}
	for _, r := range p.Rows {
		key := (&section{name: r.Section}).key()
		b, ok := oneBuffer(base.ByName[key])
		if !ok {
			continue
		}
		id := b.Key.id()
		v := idx.slots[id]
		if v == nil {
			v = &refValue{hash: r.Old, proof: map[refGuard]string{}}
			idx.slots[id] = v
		}
		anchorHash := known[anchor{r.Path, anchorKey(b)}]
		switch {
		case r.Old == "" || r.Status == blocked:
			v.issue = "参考 Mod 的对应配置存在错误或冲突"
		case v.hash != r.Old || len(reverse[r.Old]) != 1:
			v.issue = "参考 Mod 中有多个可能的对应值或资源"
		case r.Old != b.Hash && len(base.History[r.Old]) > 0:
			v.issue = "参考值在库中属于旧版或其他资源，避免误改"
		case r.Old != b.Hash && anchorHash == "":
			v.issue = "参考值未收录，且同文件没有同角色、同部件的另一条已知记录"
		default:
			g := refGuard{indices: indices{r.first, r.count}}
			if g.first >= 0 || g.count >= 0 {
				g.key = key
			}
			proof := fmt.Sprintf("%s 第 %d 行 [%s]", r.Path, r.Line, r.Section)
			if r.Old != b.Hash {
				proof += " · 同部件已知值 " + anchorHash
			}
			v.proof[g] = proof
		}
	}
	if len(idx.slots) == 0 {
		return nil, errors.New("参考目录没有可唯一识别的标准角色缓冲区段名，请选单个已更新的 Mod")
	}
	result := *base
	result.Reference = idx
	result.Info.Source = "参考 Mod"
	result.Info.Changes = 0
	result.Info.Note = fmt.Sprintf("参考目录中识别到 %d 个缓冲区资源。请核对新旧 Mod 的角色和服装。只参考哈希，不复制命令、资源文件或索引条件。", len(idx.slots))
	return &result, nil
}

func (c *Catalog) referenceRow(s *section) Row {
	r := newRow(s)
	r.mark(unknown, "参考目录中未找到可唯一对应的缓冲区资源")
	known := c.History[r.Old]
	b, ok := oneBuffer(known)
	names := c.ByName[s.key()]
	if len(known) == 0 {
		b, ok = oneBuffer(names)
		if !ok {
			return r
		}
	} else if !ok {
		if slices.ContainsFunc(known, func(q binding) bool { return q.Key.Group == "" }) {
			r.mark(blocked, "旧值被多个资源共用，无法确定对应关系")
		}
		return r
	}
	r.identity(b.Key)
	id := b.Key.id()
	if len(names) > 0 && !slices.ContainsFunc(names, func(n binding) bool { return n.Key.id() == id }) {
		r.mark(blocked, "原配置段名与资料中的资源不符")
		return r
	}
	v := c.Reference.slots[id]
	if v == nil {
		return r
	}
	if v.issue != "" {
		r.mark(blocked, v.issue)
		return r
	}
	source, valid := v.proof[referenceGuard(s)]
	if !valid {
		r.mark(blocked, "参考段的索引条件或对应分组不同，请使用新旧角色资料核对")
		return r
	}
	r.Source = source
	if r.Old == v.hash {
		r.mark(current, "与参考 Mod 中的哈希及索引条件一致")
		return r
	}
	if len(known) == 0 {
		r.mark(blocked, "原哈希未收录，无法确认更新方向")
		return r
	}
	if c.Reference.seen[r.Old] {
		r.mark(blocked, "参考目录仍在使用旧值，可能同时包含不同版本")
		return r
	}
	r.replace(s, v.hash)
	r.mark(review, "依据参考 Mod 的标准段名与资源记录匹配。请确认参考版本有效且服装相同")
	return r
}
