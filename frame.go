package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
)

// Only parse names of already-exported 3DMigoto files. A frame may contain
// thousands of textures and large buffers; never open or upload any of them.
// Support counter-first and filename_reg layouts, optional hold frame prefix.
var dumpName = regexp.MustCompile(`(?i)^(?:(\d{1,10}\.)?(\d{6,10})-(ib|vb[012])|(ib|vb[012])-(\d{1,10}\.)?(\d{6,10}))=(.*)\.(?:txt|buf|ib|vb)$`)
var dumpHash = regexp.MustCompile(`(?i)^([a-f0-9]{8})(?:@[0-9a-fx]+)?(?:-[vphdg]s=[0-9a-f]{16})*$`)
var dumpVS = regexp.MustCompile(`(?i)-vs=([0-9a-f]{16})(?:-|$)`)

type draw struct {
	hashes  [4]string // IB, VB0, VB1, VB2
	vs      string
	invalid bool
}
type observation struct {
	values   map[string]bool
	draws    int
	sample   string
	evidence string
}
type frameIndex struct {
	bySlot  map[slot]*observation
	byHash  map[string]map[slot]bool
	seen    map[string]bool
	draws   int
	matched int
}

func (f *frameIndex) record(drawID string, k slot, hash, evidence string) {
	key := k.id()
	o := f.bySlot[key]
	if o == nil {
		o = &observation{values: map[string]bool{}}
		f.bySlot[key] = o
	}
	o.values[hash] = true
	o.draws++
	if o.sample == "" || drawID < o.sample {
		o.sample = drawID
		o.evidence = evidence
	}
	if f.byHash[hash] == nil {
		f.byHash[hash] = map[slot]bool{}
	}
	f.byHash[hash][key] = true
}

func readFrame(dir string, cat *Catalog) (*frameIndex, error) {
	base, err := cleanInput(dir)
	if err != nil {
		return nil, err
	}
	if !hasDir(base) {
		return nil, errors.New("请选择已导出的 FrameAnalysis 文件夹")
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	draws := map[string]*draw{}
	f := &frameIndex{bySlot: map[slot]*observation{}, byHash: map[string]map[slot]bool{}, seen: map[string]bool{}}
	visited := 0
	err = fs.WalkDir(root.FS(), ".", func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == "." {
			return nil
		}
		visited++
		if visited > 450000 {
			return errors.New("文件过多，请只选择一份帧分析目录")
		}
		if e.IsDir() {
			if path.Dir(p) != "." || !strings.HasPrefix(strings.ToLower(e.Name()), "ctx-0x") {
				return fs.SkipDir
			}
			if s, err := e.Info(); err != nil || isLink(s) {
				return fs.SkipDir
			}
			return nil
		}
		if !e.Type().IsRegular() {
			return nil
		}
		m := dumpName.FindStringSubmatch(strings.ToLower(e.Name()))
		if m == nil {
			return nil
		}
		slotName, id := m[3], m[1]+m[2]
		if slotName == "" {
			slotName = m[4]
			id = m[5] + m[6]
		}
		key := path.Join(path.Dir(p), id)
		d := draws[key]
		if d == nil {
			d = &draw{}
			draws[key] = d
		}
		v := dumpHash.FindStringSubmatch(m[7])
		// Contaminated or rewritten hashes contain !flags! or (original).
		// An unsupported name invalidates this draw instead of supplying a guess.
		if v == nil || v[1] == "00000000" {
			d.invalid = true
			return nil
		}
		h := v[1]
		f.seen[h] = true
		i := map[string]int{"ib": 0, "vb0": 1, "vb1": 2, "vb2": 3}[slotName]
		if prev := d.hashes[i]; prev != "" && prev != h {
			d.invalid = true
		}
		if vs := dumpVS.FindStringSubmatch(m[7]); vs != nil {
			if d.vs != "" && d.vs != vs[1] {
				d.invalid = true
			}
			d.vs = vs[1]
		}
		d.hashes[i] = h
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(draws) == 0 {
		return nil, errors.New("未找到可识别的 IB 或 VB 文件名，请选单个 FrameAnalysis 目录")
	}
	f.draws = len(draws)
	for id, d := range draws {
		if d.invalid || d.hashes[0] == "" {
			continue
		}
		f.observe(cat, id, d)
	}
	return f, nil
}

// In ZZMI an indexed pass can bind draw_vb or position_vb at VB0.
// Its value is corroboration only. Do not infer which VB0 should change.
func (f *frameIndex) observe(cat *Catalog, id string, d *draw) {
	type component struct{ agent, part string }
	candidates := map[component]map[string]string{}
	var ownerSets []map[component]bool
	seen := map[string]bool{}
	for i, h := range d.hashes {
		if h == "" {
			continue
		}
		if seen[h] {
			return
		}
		seen[h] = true
		known := cat.History[h]
		if len(known) == 0 {
			continue
		}
		owners := map[component]bool{}
		for _, b := range known {
			k := b.Key
			if k.Group != "" {
				continue
			}
			if !(i == 0 && k.Kind == "ib" || i == 1 && (k.Kind == "draw_vb" || k.Kind == "position_vb") || i == 2 && k.Kind == "texcoord_vb" || i == 3 && k.Kind == "blend_vb") {
				continue
			}
			if !slices.ContainsFunc(cat.Current[k.id()], func(cur binding) bool { return cur.Hash == h }) {
				continue
			}
			agent := component{k.Agent, k.Part}
			owners[agent] = true
			if candidates[agent] == nil {
				candidates[agent] = map[string]string{}
			}
			candidates[agent][h] = []string{"IB", "VB0", "VB1", "VB2"}[i] + "=" + h
		}
		// A recognized value from another role or an obsolete capture is
		// contradictory evidence, never a target for an automatic downgrade.
		if len(owners) == 0 {
			return
		}
		ownerSets = append(ownerSets, owners)
	}
	var winners []component
	for c, evidence := range candidates {
		if len(evidence) < 2 {
			continue
		}
		if slices.ContainsFunc(ownerSets, func(group map[component]bool) bool { return !group[c] }) {
			continue
		}
		winners = append(winners, c)
	}
	if len(winners) != 1 {
		return
	}
	best := winners[0]
	f.matched++
	var why []string
	for _, h := range d.hashes {
		if anchor := candidates[best][h]; anchor != "" {
			why = append(why, anchor)
		}
	}
	for i, kind := range []string{"ib", "", "texcoord_vb", "blend_vb"} {
		if kind == "" || d.hashes[i] == "" {
			continue
		}
		k := slot{Agent: best.agent, Part: best.part, Kind: kind}
		if len(cat.Current[k.id()]) == 0 {
			continue
		}
		f.record(id, k, d.hashes[i], strings.Join(why, "、"))
	}
}

func frameCatalog(base *Catalog, dir string) (*Catalog, error) {
	index, err := readFrame(dir, base)
	if err != nil {
		return nil, err
	}
	result := *base
	result.Frame = index
	result.Info.Source = "帧分析对照"
	result.Info.Changes = 0
	result.Info.Note = fmt.Sprintf("帧分析共 %d 组绘制记录，%d 组能定位到唯一部件。只对照 IB、VB1、VB2。候选值需核对，索引条件不会随之更改。", index.draws, index.matched)
	return &result, nil
}

func (c *Catalog) frameRow(s *section) Row {
	r := newRow(s)
	r.mark(unknown, "帧中缺少足够的对应信息，或此资源不支持帧分析匹配")
	list := c.History[r.Old]
	if len(list) == 0 {
		// A successfully applied capture may contain a hash the published
		// catalog does not yet know. A repeat scan must still recognize it.
		if slots := c.Frame.byHash[r.Old]; len(slots) == 1 {
			for key := range slots {
				if o := c.Frame.bySlot[key]; o != nil && len(o.values) == 1 {
					r.identity(c.Current[key][0].Key)
					r.Source = "绘制 " + o.sample + " · " + o.evidence
					r.mark(current, "帧分析中存在此值，未校验索引条件")
				}
			}
		}
		return r
	}
	k := list[0].Key
	if slices.ContainsFunc(list, func(b binding) bool { return k.id() != b.Key.id() }) {
		r.mark(blocked, "旧值被多个资源共用，不能据此判断帧中的对应关系")
		return r
	}
	r.identity(k)
	o := c.Frame.bySlot[k.id()]
	if o == nil {
		return r
	}
	if len(o.values) != 1 {
		r.mark(blocked, "同一资源出现多个帧候选值 "+shortSet(o.values))
		return r
	}
	var h string
	for v := range o.values {
		h = v
	}
	r.Source = fmt.Sprintf("绘制 %s · %s · 共 %d 组", o.sample, o.evidence, o.draws)
	if h == r.Old {
		r.mark(current, "帧分析中存在此值，未校验索引条件")
		return r
	}
	if c.Frame.seen[r.Old] || len(c.Frame.byHash[h]) > 1 {
		r.mark(blocked, "帧中仍存在旧值，或新值同时指向多个资源")
		return r
	}
	if named := c.ByName[s.key()]; len(named) > 0 && !slices.ContainsFunc(named, func(b binding) bool { return b.Key.id() == k.id() }) {
		r.mark(blocked, "段名和帧中识别出的角色部件不一致")
		return r
	}
	r.replace(s, h)
	r.mark(review, "按同次绘制中至少两个独立的库值定位。请确认来自新版原始资源，已有索引条件保持不变")
	return r
}
