package main

import (
	"bytes"
	"encoding/binary"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"
)

func encodeUTF16(s string, order binary.ByteOrder) []byte {
	out := new(bytes.Buffer)
	binary.Write(out, order, utf16.Encode([]rune("\ufeff"+s)))
	return out.Bytes()
}
func TestPreserveNonTargetBytes(t *testing.T) {
	cat := builtin(t)
	raw := "; 中文 ✓ 🎨\r\n[TexTureOverRideEllenBodyBlend] ; title\r#hash = 4f4a54f0\nHash\t=\t0X4F4A54F0\t// keep 4f4a54f0\r\n$hash=4f4a54f0\r[ResourceA]\rhash=4f4a54f0"
	expected := strings.Replace(raw, "0X4F4A54F0", "0XED9CB852", 1)
	for _, tt := range []struct {
		name   string
		encode func(string) []byte
	}{
		{"utf8", func(s string) []byte { return []byte(s) }},
		{"bom", func(s string) []byte { return []byte("\ufeff" + s) }},
		{"legacy gbk bytes", func(s string) []byte { return []byte(strings.Replace(s, "中文 ✓ 🎨", "\xd6\xd0\xce\xc4", 1)) }},
		{"utf16le", func(s string) []byte { return encodeUTF16(s, binary.LittleEndian) }},
		{"utf16be", func(s string) []byte { return encodeUTF16(s, binary.BigEndian) }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			name := file(t, dir, "中文/a.ini", tt.encode(raw))
			p := loadPlan(t, dir, cat)
			if len(p.Rows) != 1 || p.Rows[0].Line != 4 || p.Summary.Ready != 1 {
				t.Fatalf("%+v", p.Rows)
			}
			batch, err := apply(p, []int{1}, false)
			if err != nil {
				t.Fatal(err)
			}
			assertContents(t, name, tt.encode(expected))
			if _, err := restore(dir, batch.ID); err != nil {
				t.Fatal(err)
			}
			assertContents(t, name, tt.encode(raw))
		})
	}
}
func TestInvalidAndIgnoredSections(t *testing.T) {
	c := builtin(t)
	cases := []struct {
		s      string
		n      int
		status string
	}{
		{"hash=39538886\n[ResourceBlob]\nhash=39538886\n[ShaderOverrideX]\nhash=39538886", 0, ""},
		{"[TextureOverrideA]\n ;hash=39538886\n#hash=39538886\n//hash=39538886\nmyhash=39538886\nxhash = 39538886", 0, ""},
		{"[TextureOverrideA]\ninvalid\n[Oops\nhash=39538886", 0, ""},
		{"[TextureOverrideA]\nhash=39538886\nhash=39538886", 1, blocked},
		{"[TextureOverrideA]\nhash=39538886\n[textureoverridea]\nhash=39538886", 2, blocked},
		{"[TextureOverrideA]\nhash=39538886FF", 1, blocked},
		{"[TextureOverrideA]\nhash=39538886 + 1", 1, blocked},
		{"[TextureOverrideA]\nhash=$value", 1, blocked},
		{"[TextureOverrideA]\nhash=00000000", 1, blocked},
		{"[TextureOverrideA]\nhash=39538886\nmatch_index_count=1.5", 1, blocked},
		{"[TextureOverrideA]\nhash=39538886\nmatch_first_index=-1", 1, blocked},
		{"[TextureOverrideA]\nhash=39538886\nmatch_first_index=3\nmatch_first_index=4", 1, blocked},
		{"[TextureOverrideA]\nhash=39538886\nmatch_index_count=9999999999999999999999", 1, blocked},
		{"[TextureOverrideEllenBodyBlend]\nhash=39538886", 1, blocked},
		{"[TextureOverrideAnbyHairTexcoord]\nhash=ab00a777", 1, unknown},
		{"[TextureOverrideAnbyHairTexcoord]\nhash=39538886\n[TextureOverrideOther]\nhash=496a781d", 2, blocked},
	}
	for _, tt := range cases {
		p := newPlan(c, nil)
		if err := p.addDoc(c, nil, "a.ini", []byte(tt.s)); err != nil {
			t.Fatal(err)
		}
		if len(p.Rows) != tt.n || tt.n > 0 && p.Rows[0].Status != tt.status || len(p.readyIDs()) != 0 {
			t.Errorf("%q: %+v", tt.s, p.Rows)
		}
	}
	for _, b := range [][]byte{{0}, {0xff, 0xfe, 0xdc}, {0xfe, 0xff, 0xd8, 0}} {
		if _, err := parseINI(b); err == nil {
			t.Fatalf("unsafe input %x", b)
		}
	}
}

func TestConflictsAndNameOnly(t *testing.T) {
	c := builtin(t)
	dir := t.TempDir()
	file(t, dir, "old/a.ini", []byte(example2))
	file(t, dir, "other/b.ini", []byte(strings.ReplaceAll(example2, "39538886", "496a781d")))
	p := loadPlan(t, dir, c)
	if p.Summary.Ready != 0 || p.Summary.Review != 1 || !strings.Contains(p.Rows[0].Why, "other/b.ini") {
		t.Fatal(p.Rows)
	}
	d := newPlan(c, nil)
	raw := "[TextureOverrideAnbyHairTexcoord]\nhash=fafafafa\n[TextureOverrideAnbyHairIB]\nhash=5c0240db"
	if err := d.addDoc(c, nil, "a.ini", []byte(raw)); err != nil {
		t.Fatal(err)
	}
	if d.Rows[0].Status != review || d.Rows[0].New != "496a781d" {
		t.Fatal(d.Rows)
	}
	if err := d.addDoc(c, nil, "b.ini", []byte(strings.ReplaceAll(raw, "5c0240db", "4816de84"))); err != nil {
		t.Fatal(err)
	}
	if d.Rows[2].Status != unknown {
		t.Fatal("body is not evidence about hair")
	}
	if d.Rows[3].Status != blocked {
		t.Fatal("a current body hash was reported as a correct hair hash")
	}
}
func TestManualRules(t *testing.T) {
	invalid := []string{"", "1,2", "deadbeef,deadbeef", "deadbeef,00000000", "00000000,12345678",
		"aaaabbbb,bbbbcccc\nbbbbcccc,aaaabbbb", "aaaabbbb,bbbbcccc\naaaabbbb,ccccaaaa",
		"deadbeef,abcde000,../../../x", "deadbeef,12341234,4,5,6", "deadbeef,</a>"}
	for _, s := range invalid {
		if _, err := parseManual(s); err == nil {
			t.Fatalf("invalid %s", s)
		}
	}
	manual, err := parseManual("\ufeffold,new,agent,part\n# foo\n0X39538886, 496a781D, Anby,Hair\n")
	if err != nil {
		t.Fatal(err)
	}
	c := builtin(t)
	dir := t.TempDir()
	f := file(t, dir, "sample.ini", []byte(example2))
	p, err := scan(dir, c, manual)
	if err != nil {
		t.Fatal(err)
	}
	if p.Summary.Review != 1 || !slices.Equal(p.readyIDs(), []int{}) {
		t.Fatalf("%+v", p.Rows)
	}
	if _, err := apply(p, []int{1}, false); err == nil {
		t.Fatal("automatic manual rule")
	}
	if _, err := apply(p, []int{1}, true); err != nil {
		t.Fatal(err)
	}
	assertContents(t, f, []byte(strings.ReplaceAll(example2, "39538886", "496a781d")))
}

func FuzzDecodeAndRender(f *testing.F) {
	for _, input := range [][]byte{[]byte(example1), []byte(example2), []byte(example3), encodeUTF16(example1, binary.BigEndian), []byte("x\xff\r\n#\xff")} {
		f.Add(input)
	}
	f.Fuzz(func(t *testing.T, raw []byte) {
		if len(raw) > 128<<10 {
			t.Skip()
		}
		d, e := parseINI(raw)
		if e != nil {
			return
		}
		if b, e := d.render(nil); e != nil || !bytes.Equal(raw, b) {
			t.Fatal("unmodified document changed")
		}
		for _, s := range d.sections {
			if s.problem != "" || s.hash == nil {
				continue
			}
			if len(s.hashValue()) != 8 {
				t.Fatalf("non-literal hash escaped validation")
			}
			v := s.hash
			if d.text[v.start:v.end] != v.text {
				t.Fatal("span mismatch")
			}
		}
	})
}
