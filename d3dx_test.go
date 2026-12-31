package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func newManager(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	file(t, dir, managerEXE, []byte("not executed"))
	file(t, dir, "home/绝区零/classification/代理人·成女", []byte("席德\r\n仪玄"))
	file(t, dir, "home/绝区零/work/Mods/Mod/a.ini", []byte(example2))
	file(t, dir, "home/other/classification/角色", []byte("Example"))
	return dir
}
func TestInstallSlots(t *testing.T) {
	dir := newManager(t)
	for _, input := range []string{dir, filepath.Join(dir, "home"), filepath.Join(dir, managerEXE), filepath.Join(dir, "home/绝区零/work/Mods/Mod")} {
		p, e := inspectManager(input)
		if e != nil || p.Root != dir || !slices.Equal(p.Users, []string{"other", "绝区零"}) || p.Status != "ready" || p.ID == "" {
			t.Fatal(input, p, e)
		}
	}
	start, _ := inspectManager(dir)
	if _, e := installSlots(start, "wrong"); e == nil {
		t.Fatal("accepted wrong ID")
	}
	if _, e := os.Stat(filepath.Join(dir, "plugins")); !os.IsNotExist(e) {
		t.Fatal("preview wrote files")
	}
	x, e := installSlots(start, start.ID)
	if e != nil || x.Status != "installed" || x.ID != "" {
		t.Fatal(e, x)
	}
	if _, e := installSlots(start, start.ID); e == nil {
		t.Fatal("duplicate install")
	}
	for _, name := range pluginParts {
		want, e := slotFile(name)
		if e != nil {
			t.Fatal(e)
		}
		assertContents(t, filepath.Join(dir, slotPlugin, name), want)
	}
	assertContents(t, filepath.Join(dir, "home/绝区零/classification/代理人·成女"), []byte("席德\r\n仪玄"))
	assertContents(t, filepath.Join(dir, "home/绝区零/work/Mods/Mod/a.ini"), []byte(example2))
	f := file(t, dir, slotPlugin+"/main.py", []byte("custom"))
	if info, e := inspectManager(dir); e != nil || info.Status != "conflict" {
		t.Fatal(info, e)
	}
	if _, e := installSlots(start, start.ID); e == nil {
		t.Fatal("overwrote other version")
	}
	assertContents(t, f, []byte("custom"))
}
func TestRejectUnknownManager(t *testing.T) {
	dir := t.TempDir()
	if _, err := inspectManager(dir); err == nil {
		t.Fatal("accepted blank dir")
	}
	file(t, dir, managerEXE, nil)
	file(t, dir, "home/dummy/wrong", nil)
	if _, err := inspectManager(dir); err == nil {
		t.Fatal("no supported profile")
	}
	dir = newManager(t)
	file(t, dir, "plugins", nil)
	if _, err := inspectManager(dir); err == nil {
		t.Fatal("not a directory")
	}
}

func TestSlotLinkRefused(t *testing.T) {
	dir := newManager(t)
	start, err := inspectManager(dir)
	if err != nil {
		t.Fatal(err)
	}
	other := t.TempDir()
	link := filepath.Join(dir, "plugins")
	if err := os.Symlink(other, link); err != nil {
		t.Skip("directory symlinks unavailable", err)
	}
	if _, e := os.Lstat(link); os.IsNotExist(e) {
		t.Skip("symlink creation reported success but no link exists (Wine)")
	} else if e != nil {
		t.Fatal(e)
	}
	if _, err := installSlots(start, start.ID); err == nil {
		t.Fatal("followed plugins link")
	}
	items, err := os.ReadDir(other)
	if err != nil || len(items) > 0 {
		t.Fatal("outside root", err)
	}
}

func TestSlotMetadata(t *testing.T) {
	raw, e := slotFile("agents.json")
	if e != nil {
		t.Fatal(e)
	}
	var v struct {
		Agents  []struct{ ID, Name, Date string }
		Outfits []string
	}
	if e := json.Unmarshal(raw, &v); e != nil {
		t.Fatal(e)
	}
	lib, e := decodeLibrary(embedded)
	if e != nil {
		t.Fatal(e)
	}
	seen := map[string]bool{}
	for _, row := range v.Agents {
		if seen[row.ID] || row.Name != zhNames[row.ID] || !dateRE.MatchString(row.Date) || strings.Contains(row.Name, " · ") {
			t.Fatal(row)
		}
		seen[row.ID] = true
	}
	for name := range lib.Agents {
		if !seen[name] && !slices.Contains(v.Outfits, name) {
			t.Fatalf("missing %s", name)
		}
	}
	code, _ := slotFile("main.py")
	if !bytes.Contains(code, []byte("__version__ = \""+version+"\"")) {
		t.Fatal("plugin version out of sync")
	}
}
