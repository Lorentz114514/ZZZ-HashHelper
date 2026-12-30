package main

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
)

const (
	ready   = "ready"
	review  = "review"
	blocked = "blocked"
	current = "current"
	unknown = "unknown"
)

type Row struct {
	ID           int      `json:"id"`
	Path         string   `json:"path"`
	Section      string   `json:"section"`
	Line         int      `json:"line"`
	Old          string   `json:"old"`
	New          string   `json:"new"`
	Agent        string   `json:"agent"`
	Label        string   `json:"label"`
	Part         string   `json:"part"`
	Kind         string   `json:"kind"`
	Source       string   `json:"source,omitempty"`
	Status       string   `json:"status"`
	Why          string   `json:"why"`
	Changes      []change `json:"changes,omitempty"`
	first, count int
}

func (r *Row) mark(status, why string) {
	r.Status = status
	r.Why = why
	if !r.selectable() {
		r.Changes = nil
	}
}
func (r *Row) selectable() bool { return r.Status == ready || r.Status == review }
func (r *Row) identity(s slot) {
	r.Agent = s.Agent
	r.Label = displayName(s.Agent)
	r.Part = s.Part
	r.Kind = kindName(s.Kind)
}
func (r *Row) replace(s *section, h string) {
	r.New = h
	if h != r.Old {
		r.Changes = append(r.Changes, edit("hash", s.hash, formatted(s.hash.text, h)))
	}
}
func newRow(s *section) Row {
	r := Row{Section: strings.ToValidUTF8(s.name, "�"), Line: s.line, Old: s.hashValue(), first: number(s.first), count: number(s.count)}
	if s.hash != nil {
		r.Line = s.hash.line
	}
	return r
}

type ManualRule struct{ From, To, Agent, Part string }
type Manual map[string]ManualRule

// A user-supplied list is a separate source, never an overlay that might
// silently override the catalog. All its matches require per-row approval.
func parseManual(text string) (Manual, error) {
	rd := csv.NewReader(strings.NewReader(strings.TrimPrefix(text, "\ufeff")))
	rd.TrimLeadingSpace = true
	rd.FieldsPerRecord = -1
	rd.Comment = '#'
	out := Manual{}
	for i := 1; ; i++ {
		fields, err := rd.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if len(fields) < 2 || len(fields) > 4 {
			return nil, fmt.Errorf("第 %d 条应为 旧哈希,新哈希,角色,部件", i)
		}
		a, b := canonical(fields[0]), canonical(fields[1])
		if i == 1 && ((a == "old" && b == "new") || (a == "旧哈希" && b == "新哈希")) {
			continue
		}
		if !hashRE.MatchString(a) || !hashRE.MatchString(b) || a == b || a == "00000000" || b == "00000000" {
			return nil, fmt.Errorf("第 %d 条需要两个不同的非零 8 位哈希", i)
		}
		if _, ok := out[a]; ok {
			return nil, fmt.Errorf("旧哈希 %s 出现了多次", a)
		}
		m := ManualRule{From: a, To: b}
		if len(fields) > 2 {
			m.Agent = strings.TrimSpace(fields[2])
		}
		if len(fields) > 3 {
			m.Part = strings.TrimSpace(fields[3])
		}
		if (m.Agent != "" && !labelOK(m.Agent)) || (m.Part != "" && !labelOK(m.Part)) {
			return nil, fmt.Errorf("第 %d 条的名称无效", i)
		}
		out[a] = m
		if len(out) > 10000 {
			return nil, errors.New("对照表超出 10000 条")
		}
	}
	if len(out) == 0 {
		return nil, errors.New("对照表为空")
	}
	for _, m := range out {
		if _, ok := out[m.To]; ok {
			return nil, fmt.Errorf("%s 同时是新旧值，请直接填写最终目标，勿使用链式或循环规则", m.To)
		}
	}
	return out, nil
}

func layoutChanged(a, b *Part) bool {
	return !slices.EqualFunc(a.Labels, b.Labels, strings.EqualFold) ||
		(len(a.Starts) > 0 && len(b.Starts) > 0 && !slices.Equal(a.Starts, b.Starts)) ||
		(len(a.Counts) > 0 && len(b.Counts) > 0 && !slices.Equal(a.Counts, b.Counts))
}

type pair struct{ from, to binding }
type indices struct{ first, count int }

func (s *section) indexes() indices { return indices{number(s.first), number(s.count)} }
func groupIndex(p *Part, label string) int {
	return slices.IndexFunc(p.Labels, func(v string) bool { return strings.EqualFold(v, label) })
}

func matchesIndex(p *Part, i int, want indices) bool {
	return (want.first < 0 || (len(p.Starts) > i && p.Starts[i] == want.first)) &&
		(want.count < 0 || (len(p.Counts) > i && p.Counts[i] > 0 && p.Counts[i] == want.count))
}

// A historical IB can represent different layouts. Every source group matching
// the old guards must lead to a single target tuple. Never introduce a new key.
func aligned(pairs []pair, want indices) (indices, bool) {
	values := map[indices]bool{}
	for _, p := range pairs {
		a, b := p.from.Part, p.to.Part
		for i, label := range a.Labels {
			if !matchesIndex(a, i, want) {
				continue
			}
			j := groupIndex(b, label)
			if j < 0 {
				return indices{}, false
			}
			out := indices{-1, -1}
			if want.first >= 0 {
				if len(b.Starts) <= j {
					return indices{}, false
				}
				out.first = b.Starts[j]
			}
			if want.count >= 0 {
				if len(b.Counts) <= j || b.Counts[j] <= 0 {
					return indices{}, false
				}
				out.count = b.Counts[j]
			}
			values[out] = true
		}
	}
	if len(values) == 1 {
		for v := range values {
			return v, true
		}
	}
	return indices{}, false
}

func shortSet(set map[string]bool) string {
	names := make([]string, 0, len(set))
	for n := range set {
		names = append(names, n)
	}
	slices.Sort(names)
	if len(names) > 4 {
		return strings.Join(names[:3], "、") + fmt.Sprintf(" 等 %d 项", len(names))
	}
	return strings.Join(names, "、")
}

func (c *Catalog) match(s *section, manual Manual, anchors map[string]bool) Row {
	r := newRow(s)
	if s.problem != "" {
		r.mark(blocked, s.problem)
		return r
	}
	if c.Reference != nil {
		return c.referenceRow(s)
	}
	if c.Frame != nil {
		return c.frameRow(s)
	}
	if manual != nil {
		m, ok := manual[r.Old]
		if !ok {
			r.mark(unknown, "对照表中未指定此值")
			return r
		}
		r.identity(slot{Agent: m.Agent, Part: m.Part, Kind: "手动"})
		r.replace(s, m.To)
		r.Source = "手动对照表"
		r.mark(review, "来自手动对照表，角色和部件只作标注，请核对作用范围")
		return r
	}
	oldList := c.History[r.Old]
	named := c.ByName[s.key()]
	if c.Scope != nil {
		inScope := func(b binding) bool { return c.Scope[b.Key.Agent] }
		if (len(oldList) > 0 && !slices.ContainsFunc(oldList, inScope)) || (len(oldList) == 0 && !slices.ContainsFunc(named, inScope)) {
			r.mark(unknown, "不在已选的本地资料范围")
			return r
		}
	}
	if len(oldList) == 0 {
		r.mark(unknown, "资料中没有此哈希，可能是自定义资源或未收录的版本")
		if len(named) > 0 {
			b := named[0]
			if slices.ContainsFunc(named, func(t binding) bool {
				return t.Hash != b.Hash || t.Key.Agent != b.Key.Agent || t.Key.Part != b.Key.Part
			}) {
				return r
			}
			r.identity(b.Key)
			r.Why = "仅段名符合，旧哈希未收录，缺少同一部件的独立依据"
			// Even exact names can refer to custom resources. A suggestion
			// needs a second matching hash from the same agent and component.
			if anchors[anchorKey(b)] && s.first == nil && s.count == nil && b.Key.Group == "" && b.Key.Kind != "ib" {
				r.Source = "段名推测"
				r.replace(s, b.Hash)
				r.mark(review, "旧值未收录。仅按完整段名和同文件的部件线索推测，可能是自定义哈希，请对照新资料")
			}
		}
		return r
	}
	actors, parts, kinds, targets := map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}
	var pairs []pair
	var missing, changed, texture bool
	for _, old := range oldList {
		k := old.Key
		actors[k.Agent] = true
		parts[k.Part] = true
		kinds[kindName(k.Kind)] = true
		texture = texture || k.Group != ""
		now := c.Current[k.id()]
		if len(now) == 0 {
			missing = true
			continue
		}
		for _, n := range now {
			targets[n.Hash] = true
			pairs = append(pairs, pair{old, n})
			changed = changed || layoutChanged(old.Part, n.Part)
		}
	}
	r.identity(oldList[0].Key)
	if len(actors) > 1 {
		r.Label = "共享资源"
		r.Agent = ""
		r.Part = shortSet(actors)
	} else if len(parts) > 1 {
		r.Part = shortSet(parts)
	}
	r.Kind = shortSet(kinds)
	if len(targets) == 0 {
		r.mark(blocked, "新版缺失相同的角色、部件或分组，无法直接对应")
		return r
	}
	if len(targets) > 1 {
		r.mark(blocked, "同一旧值有多个目标 "+shortSet(targets)+"，已跳过")
		return r
	}
	dest := pairs[0].to
	r.Source = pairs[0].from.Date + " → " + dest.Date
	same := dest.Hash == r.Old
	guard := s.first != nil || s.count != nil
	if same {
		if len(named) > 0 && !slices.ContainsFunc(named, func(b binding) bool { return b.Hash == r.Old }) {
			r.mark(blocked, "该哈希仍在使用，但与当前段名对应的资源不一致")
			return r
		}
		// Current IB guards can evolve independently of the resource ID.
		validNow := !guard || r.Kind != "IB"
		for i := range dest.Part.Labels {
			if matchesIndex(dest.Part, i, s.indexes()) {
				validNow = true
				break
			}
		}
		if validNow {
			r.mark(current, "当前资料中存在此值")
			if len(actors) > 1 || len(parts) > 1 {
				r.Why = "多处共用此值，当前资料中仍然存在"
			}
			return r
		}
	}
	if missing || len(actors) > 1 || len(parts) > 1 {
		r.mark(blocked, "旧值被多个角色或部件共用，或部分旧资源已移除")
		return r
	}
	if len(named) > 0 && !slices.ContainsFunc(named, func(n binding) bool {
		return n.Hash == dest.Hash && n.Key.Agent == dest.Key.Agent && n.Key.Part == dest.Key.Part
	}) {
		r.mark(blocked, "段名对应的角色或资源与哈希记录不一致")
		return r
	}
	r.replace(s, dest.Hash)
	r.mark(ready, "历史哈希唯一对应到同一角色、部件和资源类型")
	if slices.ContainsFunc(c.History[dest.Hash], func(other binding) bool {
		return (other.Key.Agent != dest.Key.Agent || other.Key.Part != dest.Key.Part) &&
			slices.ContainsFunc(c.Current[other.Key.id()], func(cur binding) bool { return cur.Hash == dest.Hash })
	}) {
		r.mark(review, "目标值也被其他角色或部件使用，请核对影响范围")
	}
	if texture {
		r.mark(review, "贴图可能有多种分辨率，请确认当前贴图规格")
	}
	if len(kinds) > 1 {
		r.mark(review, "多个资源槽共用相同目标，请核对段名")
	}
	if changed {
		r.mark(review, "该部件分组或索引已变更，可能还需作者调整模型或权重")
	}
	if guard {
		if r.Kind != "IB" {
			r.mark(review, "该段含索引条件，但哈希不是独立 IB，条件保持原样")
			return r
		}
		v, ok := aligned(pairs, s.indexes())
		if !ok {
			r.mark(blocked, "无法把索引条件唯一对应到新版分组，整段保留")
			return r
		}
		if v.first != number(s.first) {
			r.Changes = append(r.Changes, edit("match_first_index", s.first, strconv.Itoa(v.first)))
		}
		if v.count != number(s.count) {
			r.Changes = append(r.Changes, edit("match_index_count", s.count, strconv.Itoa(v.count)))
		}
		if v != s.indexes() {
			r.mark(review, "同名分组的索引条件已移动，需连同该段一起确认")
		}
	}
	if len(r.Changes) == 0 {
		r.mark(current, "当前资料中存在此值")
	}
	return r
}

func anchorKey(b binding) string { return b.Key.Agent + "\x00" + b.Key.Part }
func (c *Catalog) anchors(doc *doc) map[string]bool {
	anchors := map[string]bool{}
	for _, s := range doc.sections {
		if s.problem != "" {
			continue
		}
		bindings := c.History[s.hashValue()]
		if len(bindings) == 0 {
			continue
		}
		k := anchorKey(bindings[0])
		if slices.ContainsFunc(bindings, func(b binding) bool { return anchorKey(b) != k }) {
			continue
		}
		anchors[k] = true
	}
	return anchors
}

// Prevent a repair from silently merging distinct original overrides in the
// same file, e.g. a mod carrying both the old and new texture resolution.
func checkConvergence(rows []Row) {
	seen := map[string]map[string]bool{}
	for i := range rows {
		r := &rows[i]
		if r.Old == "" {
			continue
		}
		for _, h := range []string{r.Old, r.New} {
			if h == "" {
				continue
			}
			if seen[h] == nil {
				seen[h] = map[string]bool{}
			}
			seen[h][r.Old] = true
		}
	}
	for i := range rows {
		r := &rows[i]
		if r.selectable() && len(seen[r.New]) > 1 {
			r.mark(blocked, "目标哈希与同一文件中的其他覆盖段重合，避免重复加载")
		}
	}
}

// Distinct old IDs can converge on the same current ID across files. Keep
// already intentional duplicates (same source value) and disjoint IB guards
// separate from newly introduced conflicts. Do not perform quadratic work
// on a frequently repeated shared texture.
func (p *Plan) crossFileCheck() {
	type use struct {
		row   int
		guard indices
	}
	used := map[string][]use{}
	for i, r := range p.Rows {
		if r.Old == "" {
			continue
		}
		g := indices{r.first, r.count}
		used[r.Old] = append(used[r.Old], use{i, g})
		if r.selectable() && r.New != r.Old {
			for _, op := range r.Changes {
				if op.Field == "match_first_index" {
					g.first, _ = strconv.Atoi(op.To)
				}
				if op.Field == "match_index_count" {
					g.count, _ = strconv.Atoi(op.To)
				}
			}
			used[r.New] = append(used[r.New], use{i, g})
		}
	}
	for target, uses := range used {
		if len(uses) < 2 {
			continue
		}
		source := p.Rows[uses[0].row].Old
		if !slices.ContainsFunc(uses, func(u use) bool { return p.Rows[u.row].Old != source }) {
			continue
		}
		for _, item := range uses {
			r := &p.Rows[item.row]
			if !r.selectable() || r.New != target || r.Old == r.New {
				continue
			}
			why := ""
			if len(uses) > 256 {
				why = "多个文件可能同时覆盖此值，请确认重复项"
			} else {
				for _, other := range uses {
					o := &p.Rows[other.row]
					if o.Path == r.Path || o.Old == r.Old {
						continue
					}
					a, b := item.guard, other.guard
					if a.first >= 0 && b.first >= 0 && a.first != b.first || a.count >= 0 && b.count >= 0 && a.count != b.count {
						continue
					}
					why = fmt.Sprintf("可能与 %s 第 %d 行的覆盖冲突", o.Path, o.Line)
					break
				}
			}
			if why != "" {
				if r.Status == ready {
					r.mark(review, why)
					p.Summary.Ready--
					p.Summary.Review++
				} else {
					r.Why += "。" + why
				}
			}
		}
	}
}
