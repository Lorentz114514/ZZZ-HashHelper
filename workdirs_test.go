package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestWorkLocationsAndBackups(t *testing.T) {
	dir := t.TempDir()
	file(t, dir, managerEXE, nil)
	archive := file(t, dir, "resources/mods/"+strings.Repeat("C", 40), []byte(example1))
	user := filepath.Join(dir, "home", "绝区零(双击进入)")
	actual := filepath.Join(user, "work", "Mods")
	live := file(t, actual, strings.Repeat("A", 40)+"/example.ini", []byte(example2))
	disabled := file(t, actual, "disabled-"+strings.Repeat("D", 40)+"/skip.ini", []byte(example1))
	file(t, actual, "旧修复器.exe", nil)
	temp := file(t, dir, "mod_temp/cache.ini", []byte(example1))
	tools := file(t, user, "work/XXMI/Mods/修复工具.exe", nil)
	if _, e := modsPath(filepath.Dir(temp)); e == nil {
		t.Fatal("scanned temp")
	}
	for _, p := range []string{dir, user, filepath.Dir(user), filepath.Dir(actual), filepath.Dir(archive), filepath.Dir(tools), actual} {
		got, err := modsPath(p)
		if err != nil || !strings.EqualFold(got, actual) {
			t.Fatalf("%q -> %q %v", p, got, err)
		}
	}
	target := filepath.Dir(archive)
	p := loadPlan(t, target, builtin(t))
	if p.Summary.Ready != 1 || p.Summary.Files != 1 {
		t.Fatal(p.Summary)
	}
	b, e := apply(p, p.readyIDs(), false)
	if e != nil {
		t.Fatal(e)
	}
	if !hasDir(filepath.Join(actual, workBackup, b.ID)) {
		t.Fatal("missing work backup")
	}
	assertContents(t, archive, []byte(example1))
	assertContents(t, disabled, []byte(example1))
	assertContents(t, temp, []byte(example1))
	if h, e := listBatches(target); e != nil || len(h.Items) != 1 {
		t.Fatal(h, e)
	}
	if _, e := restore(target, b.ID); e != nil {
		t.Fatal(e)
	}
	assertContents(t, live, []byte(example2))
	if err := os.Rename(filepath.Join(actual, workBackup), filepath.Join(actual, backupName)); err != nil {
		t.Fatal(err)
	}
	if h, e := listBatches(dir); e != nil || len(h.Items) != 1 || h.Items[0].State != "restored" {
		t.Fatal(h, e)
	}
	file(t, filepath.Dir(tools), "independent.ini", []byte(example1))
	if got, e := modsPath(filepath.Dir(tools)); e != nil || !strings.EqualFold(got, filepath.Dir(tools)) {
		t.Fatal(got, e)
	}
}

func TestMultiProfile(t *testing.T) {
	dir := newManager(t)
	file(t, dir, "home/other/work/Mods/a.ini", []byte(example1))
	dirs := autoWork([]string{dir, dir})
	if len(dirs) != 2 || workUser(uniqueWork(dirs)) != "绝区零" {
		t.Fatal(dirs)
	}
	file(t, dir, "home/ZZZ2/work/Mods/a.ini", []byte(example1))
	if uniqueWork(autoWork([]string{dir})) != "" {
		t.Fatal("guessed between ZZZ profiles")
	}
	if _, err := modsPath(dir); err == nil {
		t.Fatal("silently scanned all profiles")
	}
	dirs, err := choicesFor(filepath.Join(dir, "home"))
	if err != nil || !slices.Equal(dirs, workChoices(dir)) {
		t.Fatal(err, dirs)
	}
}

func TestUpgradePreservesFolder(t *testing.T) {
	root := newManager(t)
	saved := originalPlugin
	defer func() { originalPlugin = saved }()
	originalPlugin = map[string]string{}
	for _, n := range []string{"main.py", "description.txt", "agents.json"} {
		originalPlugin[n] = digest([]byte("old " + n))
		file(t, root, slotPlugin+"/"+n, []byte("old "+n))
	}
	file(t, root, slotPlugin+"/extra.txt", []byte("mine"))
	prev, e := inspectManager(root)
	if e != nil || prev.Status != "upgrade" {
		t.Fatal(prev, e)
	}
	file(t, root, slotPlugin+"/main.py", []byte("custom"))
	if _, e := installSlots(prev, prev.ID); e == nil {
		t.Fatal("changed plugin replaced")
	}
	file(t, root, slotPlugin+"/main.py", []byte("old main.py"))
	prev, _ = inspectManager(root)
	updated, e := installSlots(prev, prev.ID)
	if e != nil || updated.Status != "installed" {
		t.Fatal(updated, e)
	}
	backups, e := filepath.Glob(filepath.Join(root, "ZZZSlots-v1.1.0-backup-*"))
	if e != nil || len(backups) != 1 {
		t.Fatal(backups, e)
	}
	assertContents(t, filepath.Join(backups[0], "extra.txt"), []byte("mine"))
	assertContents(t, filepath.Join(backups[0], "main.py"), []byte("old main.py"))
}
