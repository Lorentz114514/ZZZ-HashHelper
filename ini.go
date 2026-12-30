package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

type doc struct {
	text     string
	bom      string
	order    binary.ByteOrder
	sections []*section
}
type span struct {
	start, end, line int
	text             string
}
type section struct {
	name               string
	line               int
	hash, first, count *span
	problem            string
}
type change struct {
	Field      string `json:"field"`
	From       string `json:"from"`
	To         string `json:"to"`
	Line       int    `json:"line"`
	start, end int
}

func edit(key string, at *span, value string) change {
	return change{key, at.text, value, at.line, at.start, at.end}
}

func decodeDoc(b []byte) (*doc, error) {
	d := &doc{}
	switch {
	case bytes.HasPrefix(b, []byte{0xff, 0xfe}):
		d.order = binary.LittleEndian
	case bytes.HasPrefix(b, []byte{0xfe, 0xff}):
		d.order = binary.BigEndian
	case bytes.HasPrefix(b, []byte{0xef, 0xbb, 0xbf}):
		d.bom = string(b[:3])
		b = b[3:]
	}
	if d.order != nil {
		d.bom = string(b[:2])
		b = b[2:]
		if len(b)%2 != 0 {
			return nil, errors.New("UTF-16 文件不完整")
		}
		units := make([]uint16, len(b)/2)
		for i := range units {
			units[i] = d.order.Uint16(b[2*i:])
		}
		d.text = string(utf16.Decode(units))
		if !slices.Equal(utf16.Encode([]rune(d.text)), units) {
			return nil, errors.New("UTF-16 文件含损坏字符")
		}
	} else {
		// Treat all ASCII-compatible encodings as bytes. Regex indices and
		// splice offsets stay byte-based, even with GBK or invalid UTF-8.
		d.text = string(b)
	}
	if strings.ContainsRune(d.text, 0) {
		return nil, errors.New("可能是二进制或无 BOM 的 UTF-16，已跳过")
	}
	return d, nil
}

func (d *doc) render(changes []change) ([]byte, error) {
	changes = slices.Clone(changes)
	slices.SortFunc(changes, func(a, b change) int { return a.start - b.start })
	var out strings.Builder
	pos := 0
	for _, c := range changes {
		if c.start < pos || c.end < c.start || c.end > len(d.text) || d.text[c.start:c.end] != c.From {
			return nil, errors.New("变更位置不一致或重复，请重新扫描")
		}
		out.WriteString(d.text[pos:c.start])
		out.WriteString(c.To)
		pos = c.end
	}
	out.WriteString(d.text[pos:])
	b := []byte(d.bom)
	if d.order == nil {
		return append(b, out.String()...), nil
	}
	for _, u := range utf16.Encode([]rune(out.String())) {
		b = append(b, 0, 0)
		d.order.PutUint16(b[len(b)-2:], u)
	}
	return b, nil
}

var (
	headerRE  = regexp.MustCompile(`^[ \t]*\[([^]\r\n]+)\][ \t]*(?:(?:;|#|//).*)?$`)
	fieldRE   = regexp.MustCompile(`(?i)^[ \t]*(hash|match_first_index|match_index_count)[ \t]*=`)
	valueRE   = regexp.MustCompile(`^[ \t]*([^ \t;#/]+)[ \t]*(?:(?:;|#|//).*)?$`)
	literalRE = regexp.MustCompile(`^(?:0[xX])?[a-fA-F0-9]{8}$`)
	intRE     = regexp.MustCompile(`^[0-9]+$`)
)

const overridePrefix = "textureoverride"

func number(s *span) int {
	if s == nil {
		return -1
	}
	n, err := strconv.ParseUint(s.text, 10, 31)
	if err != nil {
		return -1
	}
	return int(n)
}
func formatted(old, newHash string) string {
	prefix := ""
	if len(old) == 10 {
		prefix = old[:2]
		old = old[2:]
	}
	if old == strings.ToUpper(old) && old != strings.ToLower(old) {
		newHash = strings.ToUpper(newHash)
	}
	return prefix + newHash
}

// Do not round-trip a general INI parser. 3DMigoto sections support repeated
// commands, conditionals, includes and comments with special semantics.
func parseINI(b []byte) (*doc, error) {
	d, err := decodeDoc(b)
	if err != nil {
		return nil, err
	}
	var cur *section
	seen := map[string]*section{}
	offset, line := 0, 0
	for offset < len(d.text) {
		start := offset
		line++
		n := strings.IndexAny(d.text[start:], "\r\n")
		if n < 0 {
			n = len(d.text) - start
		}
		offset = start + n
		if offset < len(d.text) {
			offset++
			if d.text[offset-1] == '\r' && offset < len(d.text) && d.text[offset] == '\n' {
				offset++
			}
		}
		raw := d.text[start : start+n]
		trim := strings.TrimLeft(raw, " \t")
		if trim == "" || trim[0] == ';' || trim[0] == '#' || strings.HasPrefix(trim, "//") {
			continue
		}
		if trim[0] == '[' {
			cur = nil
			m := headerRE.FindStringSubmatch(raw)
			if m == nil {
				continue
			}
			name := strings.TrimSpace(m[1])
			key := strings.ToLower(name)
			if !strings.HasPrefix(key, overridePrefix) || len(name) > 1024 {
				continue
			}
			cur = &section{name: name, line: line}
			if other := seen[key]; other != nil {
				other.problem = "同名段重复"
				cur.problem = other.problem
			}
			seen[key] = cur
			d.sections = append(d.sections, cur)
			if len(d.sections) > 50000 {
				return nil, errors.New("配置段过多，请拆分文件后重试")
			}
			continue
		}
		if cur == nil {
			continue
		}
		field := fieldRE.FindStringSubmatchIndex(raw)
		if field == nil {
			continue
		}
		key := strings.ToLower(raw[field[2]:field[3]])
		val := valueRE.FindStringSubmatchIndex(raw[field[1]:])
		if val == nil {
			cur.problem = key + " 含有非字面量或不支持的格式"
			continue
		}
		left, right := field[1]+val[2], field[1]+val[3]
		token := &span{start + left, start + right, line, raw[left:right]}
		var dst **span
		switch key {
		case "hash":
			dst = &cur.hash
		case "match_first_index":
			dst = &cur.first
		case "match_index_count":
			dst = &cur.count
		}
		if *dst != nil {
			cur.problem = "同一段重复定义 " + key
			continue
		}
		*dst = token
		if key == "hash" {
			if !literalRE.MatchString(token.text) || canonical(token.text) == "00000000" {
				cur.problem = "只处理非零的 8 位资源哈希"
			}
		} else if !intRE.MatchString(token.text) || number(token) < 0 {
			cur.problem = "无法确认 " + key
		}
	}
	return d, nil
}

func (s *section) hashValue() string {
	if s.hash == nil || !literalRE.MatchString(s.hash.text) {
		return ""
	}
	return canonical(s.hash.text)
}
func (s *section) key() string {
	if !utf8.ValidString(s.name) || len(s.name) < len(overridePrefix) {
		return ""
	}
	return sectionKey(s.name[len(overridePrefix):])
}
func (s *section) position() string { return fmt.Sprintf("[%s] L%d", s.name, s.line) }
