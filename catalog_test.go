package main

import "testing"

func builtin(t *testing.T) *Catalog {
	t.Helper()
	lib, err := decodeLibrary(embedded)
	if err != nil {
		t.Fatal(err)
	}
	return buildCatalog(lib, "内置")
}
func TestPublicMetadata(t *testing.T) {
	c := builtin(t)
	t.Logf("%+v", c.Info)
	if c.Info.Profiles != 92 || c.Info.Versions != 193 || c.Info.Known < 1000 || c.Info.Changes < 100 {
		t.Fatal("unexpected catalog coverage")
	}
	for _, in := range []string{"39538886", "496a781d", "2f9df031", "4f4a54f0", "785b21f5", "ebac056e", "0f82a13e"} {
		s := &section{name: "TextureOverride", hash: &span{text: in}}
		r := c.match(s, nil, nil)
		t.Log(in, r.Agent, r.Part, r.Kind, r.Status, r.New, r.Why)
	}
}

func checkCatalogRow(t *testing.T, c *Catalog, ini string) Row {
	t.Helper()
	d, err := parseINI([]byte("[TextureOverride]\nhash=" + ini))
	if err != nil {
		t.Fatal(err)
	}
	return c.match(d.sections[0], nil, nil)
}

func TestAllBundledMappings(t *testing.T) {
	c := builtin(t)
	counts := map[string]int{}
	for h, list := range c.History {
		r := checkCatalogRow(t, c, h)
		counts[r.Status]++
		if r.selectable() {
			if len(r.Changes) != 1 || r.New == h || !hashRE.MatchString(r.New) {
				t.Fatalf("bad target %s %+v", h, r)
			}
			for _, orig := range list {
				dest := c.Current[orig.Key.id()]
				if len(dest) == 0 {
					t.Fatal("removed slot", h)
				}
				for _, v := range dest {
					if v.Hash != r.New || v.Key.Agent != r.Agent {
						t.Fatalf("ambiguous substitution %s", h)
					}
				}
			}
			again := checkCatalogRow(t, c, r.New)
			if again.selectable() {
				t.Fatal("non-idempotent", r, again)
			}
		}
	}
	for _, list := range c.Current {
		for _, b := range list {
			if r := checkCatalogRow(t, c, b.Hash); r.selectable() {
				t.Fatalf("already current %+v", r)
			}
		}
	}
	t.Logf("checked %d hashes, without additional INI conditions: %+v", len(c.History), counts)
}
func TestLocalCompare(t *testing.T) {
	c, err := localLibrary("examples/old", "examples/new")
	if err != nil {
		t.Fatal(err)
	}
	cat := buildCatalog(c, "本地")
	p := loadPlan(t, "examples/LocalMods", cat)
	if p.Summary.Review != 3 || len(p.Rows[1].Changes) != 3 || p.Rows[1].Changes[1].To != "135" || p.Rows[1].Changes[2].To != "90" {
		t.Fatal(p.Rows)
	}
	if r := checkCatalogRow(t, cat, "22222222\nmatch_first_index=91"); r.Status != blocked {
		t.Fatal("unverified guard")
	}
	// Only a key's ordering changed. Keep the original A/B classification.
	a := Part{Name: "Body", IB: "abc11111", Labels: []string{"A", "B"}, Starts: []int{0, 12}, Counts: []int{12, 24}}
	b := Part{Name: "Body", IB: "abc11111", Labels: []string{"B", "A"}, Starts: []int{0, 30}, Counts: []int{30, 15}}
	lib := &Library{Agents: map[string][]Edition{"Foo": {{Parts: []Part{a}}, {Parts: []Part{b}}}}}
	custom := buildCatalog(lib, "compare")
	r := checkCatalogRow(t, custom, "abc11111\nmatch_first_index=12\nmatch_index_count=24")
	if r.Status != review || len(r.Changes) != 2 || r.Changes[0].To != "0" || r.Changes[1].To != "30" {
		t.Fatalf("IB remained same, guards changed: %+v", r)
	}
	r = checkCatalogRow(t, custom, "abc11111\nmatch_first_index=0\nmatch_index_count=30")
	if r.Status != current || len(r.Changes) != 0 {
		t.Fatal(r)
	}
	lib.Agents["Bar"] = []Edition{{Parts: []Part{a}}, {Parts: []Part{{Name: "Body", IB: "56789876"}}}}
	if r := checkCatalogRow(t, buildCatalog(lib, "compare"), "abc11111"); r.Status != blocked {
		t.Fatal("reused across profiles", r)
	}
}
func TestSingleNewDumpAndRemoval(t *testing.T) {
	base, err := decodeLibrary(embedded)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := file(t, dir, "PlayerCharacterData/Anby/hash.json", []byte("[{\"component_name\":\"Hair\",\"texcoord_vb\":\"0x009999aa\"}]"))
	for _, input := range []string{dir, path} {
		c, e := newDump(base, input)
		if e != nil {
			t.Fatal(e)
		}
		if row := checkCatalogRow(t, c, "496a781d"); row.New != "009999aa" || !row.selectable() {
			t.Fatal(row)
		}
		if row := checkCatalogRow(t, c, "4f4a54f0"); row.selectable() {
			t.Fatal("outside new profile", row)
		}
		if row := checkCatalogRow(t, c, "4816de84"); row.Status != blocked {
			t.Fatal("removed part", row)
		}
	}
	if row := checkCatalogRow(t, buildCatalog(base, "original"), "496a781d"); row.Status != current {
		t.Fatal("input data mutated")
	}
	if _, e := localLibrary(dir, "examples/new"); e == nil {
		t.Fatal("different profiles should not be paired")
	}
	if _, e := readProfiles(t.TempDir()); e == nil {
		t.Fatal("empty dir")
	}
}
func TestInvalidProfiles(t *testing.T) {
	for _, bad := range []string{
		"[]", "null", "{}", "[@]", "[{}]",
		`[{"component_name":"A","ib":"1234"}]`,
		`[{"component_name":"A","ib":"12345678"},{"component_name":"a","ib":"12345679"}]`,
		`[{"component_name":"A","object_classifications":["A","A"]}]`,
		`[{"component_name":"A","object_indexes":[0,2],"object_classifications":["A"]}]`,
		`[{"component_name":"A","object_classifications":["A"],"texture_hashes":[[["Diffuse",".dds"]]]}]`,
		`[{"component_name":"A","object_indexes":[0,0],"object_classifications":["A","B"]}]`,
	} {
		if _, e := parseParts([]byte(bad)); e == nil {
			t.Errorf("invalid metadata accepted %s", bad)
		}
	}
}
