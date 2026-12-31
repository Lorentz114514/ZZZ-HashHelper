package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func file(t *testing.T, dir, rel string, data []byte) string {
	t.Helper()
	name := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(name), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, data, 0640); err != nil {
		t.Fatal(err)
	}
	return name
}
func read(t *testing.T, p string) []byte {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
func assertContents(t *testing.T, p string, want []byte) {
	t.Helper()
	got := read(t, p)
	if !bytes.Equal(got, want) {
		t.Fatalf("%s\\nwant %q\\ngot %q", p, want, got)
	}
}

const example1 = "\ufeff;艾莲 4f4a54f0\r\n[TextureOverrideEllenBodyBlend]\r\n  HASH\t= 0x4F4A54F0 ; 4f4a54f0\r\nvb2 = ResourceBodyBlend\r\n;hash = 4f4a54f0\r\n[ShaderOverrideOther]\r\nhash = 4f4a54f0\r\n[ResourceTest]\r\nfilename = 4f4a54f0.dds"
const example2 = "[textureoverrideAnbyHairTexcoord]\nhash=39538886# comment \n"
const example3 = "[TextureOverrideRemielleBodyB]\r\nhash = 785b21f5\r\nmatch_first_index = 57612\r\nmatch_index_count = 1014\r\nib = ResourceBodyIB\r\n"

func loadPlan(t *testing.T, dir string, c *Catalog) *Plan {
	t.Helper()
	p, err := scan(dir, c, nil)
	if err != nil {
		t.Fatal(err)
	}
	return p
}
func TestApplyScanRestore(t *testing.T) {
	c := builtin(t)
	base := t.TempDir()
	dir := filepath.Join(base, "ZZMI", "Mods")
	a := file(t, dir, "01 艾莲/a.ini", []byte(example1))
	b := file(t, dir, "02 安比/B.INI", []byte(example2))
	x := file(t, dir, "03 新角色/c.ini", []byte(example3))
	excluded := []string{"d3dx.ini", "d3dx_user.ini", "disabled-A.ini", "备份/a.ini", "old.bak.ini", "DISABLED_stuff/a.ini", "ShaderFixes/x.ini", "a.txt", "Core/lib.ini", "texture.dds", "mesh.buf"}
	for _, f := range excluded {
		file(t, dir, f, []byte(example1))
	}
	p := loadPlan(t, base, c)
	if p.Summary.Files != 3 || p.Summary.Ready != 2 || p.Summary.Review != 1 {
		t.Fatalf("%+v %+v", p.Summary, p.Rows)
	}
	if _, err := os.Stat(filepath.Join(dir, backupName)); !os.IsNotExist(err) {
		t.Fatal("preview wrote a backup")
	}
	before := map[string]string{a: example1, b: example2, x: example3}
	for f, b := range before {
		assertContents(t, f, []byte(b))
	}
	if _, err := apply(p, []int{1, 1}, true); err == nil {
		t.Fatal("duplicate ids")
	}
	if _, err := apply(p, []int{1, 3}, false); err == nil {
		t.Fatal("review must be confirmed")
	}
	batch, err := apply(p, []int{1, 2, 3}, true)
	if err != nil {
		t.Fatal(err)
	}
	if batch.Files != 3 || batch.Fields != 5 {
		t.Fatal(batch)
	}
	assertContents(t, a, []byte(strings.Replace(example1, "4F4A54F0", "ED9CB852", 1)))
	assertContents(t, b, []byte(strings.Replace(example2, "39538886", "496a781d", 1)))
	assertContents(t, x, []byte(strings.NewReplacer("785b21f5", "28e05a59", "57612", "59094", "1014", "984").Replace(example3)))
	for _, f := range excluded {
		assertContents(t, filepath.Join(dir, f), []byte(example1))
	}
	if _, err := apply(p, p.readyIDs(), false); err == nil {
		t.Fatal("stale plan")
	}
	next := loadPlan(t, dir, c)
	if next.Summary.Current != 3 || len(next.Rows) != 3 {
		t.Fatalf("not idempotent %+v", next.Rows)
	}
	hist, err := listBatches(base)
	if err != nil || len(hist.Items) != 1 || hist.Items[0].State != "applied" {
		t.Fatalf("%+v %v", hist, err)
	}
	if _, err := restore(dir, batch.ID); err != nil {
		t.Fatal(err)
	}
	for f, b := range before {
		assertContents(t, f, []byte(b))
	}
	hist, err = listBatches(dir)
	if err != nil || hist.Items[0].State != "restored" {
		t.Fatal(hist, err)
	}
	if _, err := restore(dir, batch.ID); err == nil {
		t.Fatal("double undo")
	}
	if _, err := restore(dir, "../bad"); err == nil {
		t.Fatal("invalid id")
	}
}

func TestStaleConflictAndBackupTampering(t *testing.T) {
	c := builtin(t)
	dir := t.TempDir()
	a := file(t, dir, "a.ini", []byte(example1))
	b := file(t, dir, "b.ini", []byte(example2))
	p := loadPlan(t, dir, c)
	file(t, dir, "b.ini", []byte("user changed"))
	if _, err := apply(p, p.readyIDs(), false); err == nil {
		t.Fatal("stale plan")
	}
	assertContents(t, a, []byte(example1))
	assertContents(t, b, []byte("user changed"))
	file(t, dir, "b.ini", []byte(example2))
	batch, err := apply(p, p.readyIDs(), false)
	if err != nil {
		t.Fatal(err)
	}
	fixedA, fixedB := read(t, a), read(t, b)
	file(t, dir, "b.ini", []byte("later edit"))
	if _, err = restore(dir, batch.ID); err == nil {
		t.Fatal("overwrote later edit")
	}
	assertContents(t, a, fixedA)
	assertContents(t, b, []byte("later edit"))
	file(t, dir, "b.ini", fixedB)
	file(t, dir, backupName+"/"+batch.ID+"/000002.bak", []byte("tampered"))
	if _, err = restore(dir, batch.ID); err == nil {
		t.Fatal("corrupt file accepted")
	}
	assertContents(t, a, fixedA)
	assertContents(t, b, fixedB)
	orig := []byte(";unknown change\n" + example2)
	file(t, dir, backupName+"/"+batch.ID+"/000002.bak", orig)
	name := backupName + "/" + batch.ID + "/manifest.json"
	var m manifest
	if err := json.Unmarshal(read(t, filepath.Join(dir, name)), &m); err != nil {
		t.Fatal(err)
	}
	m.Entries[1].Before = digest(orig)
	m.Entries[1].Changes[0].Line++
	alter := func() {
		d, e := json.Marshal(m)
		if e != nil {
			t.Fatal(e)
		}
		file(t, dir, name, d)
	}
	alter()
	if _, err = restore(dir, batch.ID); err == nil {
		t.Fatal("malicious backup text accepted")
	}
	for _, unsafe := range []string{"../other.ini", "/outside.ini", "a/../../x.ini", `..\outside.ini`, `C:\x.ini`, "d3dx.ini", "b.ini:evil.ini", "DISABLED_old/b.ini", "x.ini/./z.ini", "a.ini"} {
		m.Entries[1].Path = unsafe
		alter()
		h, e := listBatches(dir)
		if e != nil || len(h.Items) != 0 || len(h.Notices) != 1 {
			t.Errorf("invalid path accepted %q %+v %v", unsafe, h, e)
		}
	}
	assertContents(t, a, fixedA)
	assertContents(t, b, fixedB)
}

func TestCrashResumeAndLock(t *testing.T) {
	c := builtin(t)
	dir := t.TempDir()
	a := file(t, dir, "a.ini", []byte(example1))
	b := file(t, dir, "b.ini", []byte(example2))
	p := loadPlan(t, dir, c)
	root, e := os.OpenRoot(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer root.Close()
	f, e := begin(root, true, backupName)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = apply(p, p.readyIDs(), false); e == nil {
		t.Fatal("concurrent write not refused")
	}
	f.Close()
	batch, e := apply(p, p.readyIDs(), false)
	if e != nil {
		t.Fatal(e)
	}
	// Simulate a loss of power after the first swap.
	if err := os.Remove(filepath.Join(dir, backupName+"/"+batch.ID, "APPLIED")); err != nil {
		t.Fatal(err)
	}
	file(t, dir, "b.ini", []byte(example2))
	h, e := listBatches(dir)
	if e != nil || len(h.Items) != 1 || h.Items[0].State != "pending" {
		t.Fatal(h, e)
	}
	if _, e = restore(dir, batch.ID); e != nil {
		t.Fatal(e)
	}
	assertContents(t, a, []byte(example1))
	assertContents(t, b, []byte(example2))
}

func TestRollback(t *testing.T) {
	steps := []swap{{"a", []byte("1"), []byte("2")}, {"b", []byte("3"), []byte("4")}}
	for fail := 1; fail <= 3; fail++ {
		state := map[string]string{"a": "1", "b": "3"}
		n := 0
		err := runSwaps(steps, func(s swap) error {
			n++
			if n == fail && fail <= len(steps) {
				return errors.New("bad write")
			}
			if state[s.rel] != string(s.old) {
				t.Fatal("wrong rollback direction")
			}
			state[s.rel] = string(s.new)
			return nil
		}, func() error { return errors.New("no space for marker") })
		if err == nil || state["a"] != "1" || state["b"] != "3" {
			t.Fatal("rollback failed", err, state)
		}
	}
}

func TestSkipLinksAndReadOnly(t *testing.T) {
	c := builtin(t)
	dir := t.TempDir()
	outside := file(t, t.TempDir(), "outside.ini", []byte(example1))
	a := file(t, dir, "a.ini", []byte(example1))
	if runtime.GOOS != "windows" {
		if err := os.Symlink(outside, filepath.Join(dir, "link.ini")); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Dir(outside), filepath.Join(dir, "folder")); err != nil {
			t.Fatal(err)
		}
	}
	p := loadPlan(t, dir, c)
	if p.Summary.Files != 1 {
		t.Fatal("followed link")
	}
	if err := os.Chmod(a, 0444); err != nil {
		t.Fatal(err)
	}
	if _, err := apply(p, p.readyIDs(), false); err == nil {
		t.Fatal("read only")
	}
	os.Chmod(a, 0644)
	if runtime.GOOS != "windows" {
		if err := os.Remove(a); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, a); err != nil {
			t.Fatal(err)
		}
		if _, err := apply(p, p.readyIDs(), false); err == nil {
			t.Fatal("followed swapped link")
		}
	}
	assertContents(t, outside, []byte(example1))
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || slices.Contains([]string{".ini", ".tmp"}, filepath.Ext(p)) && filepath.Base(p) != "a.ini" && filepath.Base(p) != "link.ini" {
			t.Fatal(p, err)
		}
		return nil
	})
}

func TestRollbackConflictRefusesThirdPartyOverwrite(t *testing.T) {
	steps := []swap{{"a", []byte("1"), []byte("2")}, {"b", []byte("3"), []byte("4")}}
	state := map[string]string{"a": "1", "b": "3"}
	err := runSwaps(steps, func(s swap) error {
		if state[s.rel] != string(s.old) {
			return errors.New("modified")
		}
		state[s.rel] = string(s.new)
		return nil
	}, func() error { state["b"] = "other"; return errors.New("marker failed") })
	if err == nil || !strings.Contains(err.Error(), "回退失败") || state["b"] != "other" || state["a"] != "1" {
		t.Fatalf("%v %v", err, state)
	}
}
