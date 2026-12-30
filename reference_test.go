package main

import (
	"io"
	"path/filepath"
	"strings"
	"testing"
)

const referenceExample = "[TextureOverrideAnbyHairTexcoord]\nhash = faded001\n[TextureOverrideAnbyHairBlend]\nhash=313933a0\n[CommandListTest]\nrun = CustomShaderNotCopied\n"

func TestReferenceMod(t *testing.T) {
	db, e := openDatabase("")
	if e != nil {
		t.Fatal(e)
	}
	mods, dir := t.TempDir(), t.TempDir()
	fileTmp := file(t, mods, "old.ini", []byte(example2))
	refFile := file(t, dir, "sub/new.ini", []byte(referenceExample))
	file(t, dir, "DISABLED_Old/new.ini", []byte(example2))
	req := ScanRequest{Root: mods, Mode: "reference", New: dir}
	p, e := db.plan(req)
	if e != nil {
		t.Fatal(e)
	}
	if len(p.Rows) != 1 || p.Summary.Review != 1 || len(p.readyIDs()) != 0 || p.Rows[0].Agent != "Anby" || p.Rows[0].New != "faded001" || !strings.Contains(p.Rows[0].Source, "313933a0") {
		t.Fatal(p.Rows)
	}
	if _, e := apply(p, []int{1}, false); e == nil {
		t.Fatal("reference can write unchecked")
	}
	if e := run([]string{"scan", "-mods", mods, "-ref", dir, "-apply"}, io.Discard); e == nil {
		t.Fatal("CLI writes without confirmation")
	}
	if e := run([]string{"scan", "-mods", mods, "-ref", dir, "-json"}, io.Discard); e != nil {
		t.Fatal(e)
	}
	batch, e := apply(p, []int{1}, true)
	if e != nil {
		t.Fatal(e)
	}
	assertContents(t, fileTmp, []byte(strings.ReplaceAll(example2, "39538886", "faded001")))
	assertContents(t, refFile, []byte(referenceExample))
	if p, e := db.plan(req); e != nil || p.Summary.Current != 1 {
		t.Fatal(e, p)
	}
	if _, e := restore(mods, batch.ID); e != nil {
		t.Fatal(e)
	}
	assertContents(t, fileTmp, []byte(example2))
	if db.catalog.Reference != nil {
		t.Fatal("changed global catalog")
	}
	for _, pair := range [][2]string{{dir, dir}, {dir, filepath.Join(dir, "sub")}, {filepath.Join(dir, "sub"), dir}} {
		if _, e := referenceCatalog(db.catalog, pair[0], pair[1]); e == nil {
			t.Fatal("overlapping reference allowed")
		}
	}
}

func TestReferenceExclusions(t *testing.T) {
	c := builtin(t)
	mods := t.TempDir()
	file(t, mods, "test.ini", []byte(example2))
	for _, tt := range []struct{ name, source, extra string }{
		{"no anchor", "[TextureOverrideAnbyHairTexcoord]\nhash = faded001", ""},
		{"ambiguous", referenceExample, "[TextureOverrideAnbyHairTexcoord]\nhash = faded002"},
		{"only a different component", strings.Replace(referenceExample, "HairBlend]\nhash=313933a0", "BodyIB]\nhash=4816de84", 1), ""},
		{"other agent", strings.Replace(referenceExample, "faded001", "ed9cb852", 1), ""},
		{"older version", strings.Replace(referenceExample, "faded001", "39538886", 1), ""},
		{"conflicting roles", referenceExample + "[TextureOverrideAnbyBodyBlend]\nhash=faded001\n", ""},
		{"index mismatch", strings.Replace(referenceExample, "faded001", "faded001\nmatch_first_index=0", 1), ""},
		{"source still present", referenceExample, "[TextureOverrideOther]\nhash=39538886"},
		{"anchor from another file", "[TextureOverrideAnbyHairTexcoord]\nhash = faded001", "[TextureOverrideAnbyHairBlend]\nhash=313933a0"},
		{"duplicate", referenceExample + "[TextureOverrideAnbyHairTexcoord]\nhash = faded001", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			file(t, dir, "new.ini", []byte(tt.source))
			if tt.extra != "" {
				file(t, dir, "other.ini", []byte(tt.extra))
			}
			ref, e := referenceCatalog(c, mods, dir)
			if e != nil {
				t.Fatal(e)
			}
			p := loadPlan(t, mods, ref)
			if len(p.Rows) != 1 || p.Rows[0].Status != blocked || len(p.Rows[0].Changes) > 0 {
				t.Fatal(p.Rows)
			}
		})
	}
	if _, e := referenceCatalog(c, mods, t.TempDir()); e == nil {
		t.Fatal("accepted empty reference")
	}
}
