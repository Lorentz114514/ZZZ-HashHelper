package main

import (
	"strings"
	"testing"
)

func frameFiles(t *testing.T, dir string, files ...string) {
	t.Helper()
	for _, name := range files {
		file(t, dir, name+".txt", nil)
	}
}
func TestFrameObservation(t *testing.T) {
	db, e := openDatabase("")
	if e != nil {
		t.Fatal(e)
	}
	dir, mods := t.TempDir(), t.TempDir()
	frameFiles(t, dir,
		"4.000015-ib=5c0240db-vs=e8425f64cfb887cd",
		"4.000015-vb0=91ffb01c-vs=e8425f64cfb887cd",
		"4.000015-vb1=faded001-vs=e8425f64cfb887cd-ps=adcd112233445566",
		"4.000015-vb2=313933a0@1abcd2-vs=e8425f64cfb887cd",
		"ctx-0xabc/ib-000016=5c0240db", "ctx-0xabc/vb1-000016=faded001", "ctx-0xabc/vb2-000016=313933a0")
	file(t, dir, "4.000015-vb1=faded001-vs=e8425f64cfb887cd-ps=adcd112233445566.buf", nil)
	a := file(t, mods, "test.ini", []byte(example2))
	req := ScanRequest{Root: mods, Mode: "frame", New: dir}
	p, e := db.plan(req)
	if e != nil {
		t.Fatal(e)
	}
	row := p.Rows[0]
	if row.Status != review || row.Agent != "Anby" || row.Kind != "Texcoord" || row.New != "faded001" || !strings.Contains(row.Source, "2 组") || len(p.readyIDs()) != 0 {
		t.Fatalf("%+v", row)
	}
	batch, e := apply(p, []int{1}, true)
	if e != nil {
		t.Fatal(e)
	}
	assertContents(t, a, []byte(strings.ReplaceAll(example2, "39538886", "faded001")))
	next, e := db.plan(req)
	if e != nil || next.Summary.Current != 1 {
		t.Fatal(next, e)
	}
	if _, e := restore(mods, batch.ID); e != nil {
		t.Fatal(e)
	}
	assertContents(t, a, []byte(example2))
	if db.catalog.Frame != nil {
		t.Fatal("frame affected global catalog")
	}
}

func TestFrameRejectsWeakOrConflictingClues(t *testing.T) {
	c := builtin(t)
	for _, tt := range []struct {
		name   string
		files  []string
		status string
	}{
		{"weak", []string{"000010-ib=5c0240db", "000010-vb1=abcd1111"}, unknown},
		{"split frame", []string{"2.000010-ib=5c0240db", "2.000010-vb1=abcd1111", "3.000010-vb2=313933a0"}, unknown},
		{"split context", []string{"000010-ib=5c0240db", "000010-vb1=abcd1111", "ctx-0x1/000010-vb2=313933a0"}, unknown},
		{"contaminated", []string{"000010-ib=5c0240db", "000010-vb1=!M!=aabbccdd", "000010-vb2=313933a0"}, unknown},
		{"rewritten", []string{"000010-ib=5c0240db", "000010-vb1=abcdef01(abcdef00)", "000010-vb2=313933a0"}, unknown},
		{"inconsistent slots", []string{"000010-ib=5c0240db", "000010-vb1=abcd1111", "000010-vb2=ed9cb852", "000010-vb0=91ffb01c"}, unknown},
		{"two versions", []string{"000010-ib=5c0240db", "000010-vb1=abcd1111", "000010-vb2=313933a0", "000011-ib=5c0240db", "000011-vb1=bbbb2222", "000011-vb2=313933a0"}, blocked},
		{"different shader", []string{"000010-ib=5c0240db-vs=eeeeeeeeeeeeeeee", "000010-vb1=abcd1111", "000010-vb2=313933a0-vs=1111111111111111"}, unknown},
		{"old still drawn", []string{"000010-ib=5c0240db", "000010-vb1=abcd1111", "000010-vb2=313933a0", "000011-vb1=39538886"}, blocked},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			frameFiles(t, dir, tt.files...)
			fc, err := frameCatalog(c, dir)
			if err != nil {
				t.Fatal(err)
			}
			d, _ := parseINI([]byte(example2))
			row := fc.match(d.sections[0], nil, nil)
			if row.Status != tt.status || row.selectable() || len(row.Changes) > 0 {
				t.Fatal(row)
			}
		})
	}
	if _, err := frameCatalog(c, t.TempDir()); err == nil {
		t.Fatal("no frames")
	}
}
