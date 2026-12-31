package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

const maxManifest = 40 << 20

var batchRE = regexp.MustCompile(`^[0-9]{8}-[0-9]{6}-[a-f0-9]{12}$`)
var sumRE = regexp.MustCompile(`^[a-f0-9]{64}$`)

type Batch struct {
	ID      string    `json:"id"`
	Created time.Time `json:"created"`
	State   string    `json:"state"`
	Files   int       `json:"files"`
	Fields  int       `json:"fields"`
	Source  string    `json:"source"`
	Sample  []string  `json:"sample,omitempty"`
}
type entry struct {
	Path    string   `json:"path"`
	Before  string   `json:"before"`
	After   string   `json:"after"`
	Changes []change `json:"changes"`
}
type manifest struct {
	Schema int `json:"schema"`
	Batch
	Entries []entry `json:"entries"`
}

type swap struct {
	rel      string
	old, new []byte
}

// The temporary file is in the same directory as the destination. A failed
// rename must leave the original intact. No path comes from a browser edit.
func putFile(root *os.Root, rel string, data []byte, mode fs.FileMode, replace bool) error {
	if !fs.ValidPath(rel) || !filepath.IsLocal(rel) || strings.ContainsAny(rel, "\\:") {
		return errors.New("无效写入路径")
	}
	parent := path.Dir(rel)
	if st, err := checked(root, parent); err != nil {
		return err
	} else if !st.IsDir() {
		return errors.New("目标目录无效")
	}
	name := filepath.FromSlash(rel)
	tmp := filepath.Join(filepath.Dir(name), ".zhh-"+randomID(10)+".tmp")
	f, err := root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	moved := false
	defer func() {
		if !moved {
			_ = root.Remove(tmp)
		}
	}()
	if _, err = f.Write(data); err == nil {
		err = f.Chmod(mode.Perm())
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if !replace {
		if _, er := root.Lstat(name); !os.IsNotExist(er) {
			if er != nil {
				return er
			}
			return fmt.Errorf("已存在 %s", rel)
		}
	}
	if err = root.Rename(tmp, name); err != nil {
		return err
	}
	moved = true
	return nil
}
func replaceOne(root *os.Root, s swap) error {
	if !validINI(s.rel) {
		return errors.New("目标 INI 名称不安全")
	}
	now, st, err := readAt(root, s.rel, maxINI)
	if err != nil {
		return err
	}
	if !slices.Equal(now, s.old) {
		return fmt.Errorf("%s 在操作期间已变化，拒绝覆盖", s.rel)
	}
	if st.Mode().Perm()&0200 == 0 {
		return fmt.Errorf("%s 为只读文件", s.rel)
	}
	return putFile(root, s.rel, s.new, st.Mode(), true)
}

// All files are validated before the first swap. If a later write or final
// marker fails, undo only our own completed swaps in reverse order. Keep the
// manifest even on failure so an interrupted transaction is recoverable.
func runSwaps(steps []swap, write func(swap) error, finish func() error) error {
	n := 0
	var err error
	for _, s := range steps {
		if err = write(s); err != nil {
			break
		}
		n++
	}
	if err == nil {
		err = finish()
	}
	if err == nil {
		return nil
	}
	var rollback error
	for i := n - 1; i >= 0; i-- {
		s := steps[i]
		if e := write(swap{s.rel, s.new, s.old}); e != nil {
			rollback = errors.Join(rollback, e)
		}
	}
	if rollback != nil {
		return fmt.Errorf("操作未完成，请使用备份恢复。原错误 %w，回退失败 %v", err, rollback)
	}
	return fmt.Errorf("操作未完成，本次已写入的修改已回退 · %w", err)
}

func backupDir(dir string) string {
	if workMods(dir) {
		return workBackup
	}
	return backupName
}

func batchDir(root *os.Root, id string) string {
	name := backupDir(root.Name())
	if name == workBackup && batchRE.MatchString(id) {
		// v1.1 wrote to the generic directory. Keep those batches recoverable.
		if _, e := checked(root, workBackup+"/"+id); os.IsNotExist(e) {
			if st, e := checked(root, backupName+"/"+id); e == nil && st.IsDir() {
				return backupName
			}
		}
	}
	return name
}

func begin(root *os.Root, create bool, name string) (*os.File, error) {
	if create {
		if err := root.Mkdir(name, 0700); err != nil && !os.IsExist(err) {
			return nil, err
		}
	}
	if st, err := checked(root, name); err != nil {
		return nil, err
	} else if !st.IsDir() {
		return nil, errors.New("备份路径不是目录")
	}
	lock := name + "/session.lock"
	if st, err := checked(root, lock); err != nil && !os.IsNotExist(err) {
		return nil, err
	} else if err == nil && !st.Mode().IsRegular() {
		return nil, errors.New("无效的备份锁文件")
	}
	f, err := root.OpenFile(filepath.FromSlash(lock), os.O_RDWR|os.O_CREATE, 0600)
	if err != nil {
		return nil, err
	}
	if err := tryLock(f); err != nil {
		f.Close()
		return nil, fmt.Errorf("另一个窗口正在写入，或无法锁定备份目录 · %w", err)
	}
	return f, nil
}
func folder(root *os.Root, id string) string { return batchDir(root, id) + "/" + id }
func backupFile(root *os.Root, id string, i int) string {
	return fmt.Sprintf("%s/%06d.bak", folder(root, id), i+1)
}
func markBatch(root *os.Root, id, marker string) error {
	return putFile(root, folder(root, id)+"/"+marker, []byte(time.Now().UTC().Format(time.RFC3339)+"\n"), 0600, false)
}

func apply(p *Plan, ids []int, reviewed bool) (Batch, error) {
	var zero Batch
	edits, paths, err := p.selection(ids, reviewed)
	if err != nil {
		return zero, err
	}
	root, err := os.OpenRoot(p.Root)
	if err != nil {
		return zero, err
	}
	defer root.Close()
	if st, err := root.Stat("."); err != nil || !os.SameFile(st, p.rootInfo) {
		return zero, errors.New("目录已发生变化，请重新扫描")
	}
	lock, err := begin(root, true, backupDir(root.Name()))
	if err != nil {
		return zero, err
	}
	defer lock.Close()

	now := time.Now()
	id := now.UTC().Format("20060102-150405") + "-" + randomID(6)
	m := manifest{Schema: 1, Batch: Batch{ID: id, Created: now, Files: len(paths), Source: p.Source.Source + " " + p.Source.Date}}
	var steps []swap
	for _, rel := range paths {
		raw, st, err := readAt(root, rel, maxINI)
		if err != nil {
			return zero, err
		}
		if digest(raw) != p.files[rel] {
			return zero, fmt.Errorf("%s 自扫描后已更改，请重新扫描", rel)
		}
		if st.Mode().Perm()&0200 == 0 {
			return zero, fmt.Errorf("%s 为只读文件", rel)
		}
		doc, err := decodeDoc(raw)
		if err != nil {
			return zero, err
		}
		buf, err := doc.render(edits[rel])
		if err != nil {
			return zero, err
		}
		if len(buf) > maxINI || slices.Equal(raw, buf) {
			return zero, fmt.Errorf("%s 结果超出上限或没有变化", rel)
		}
		m.Entries = append(m.Entries, entry{rel, digest(raw), digest(buf), edits[rel]})
		m.Fields += len(edits[rel])
		steps = append(steps, swap{rel, raw, buf})
		if len(m.Sample) < 4 {
			m.Sample = append(m.Sample, rel)
		}
	}
	b, err := json.Marshal(m)
	if err != nil {
		return zero, err
	}
	if len(b) > maxManifest {
		return zero, errors.New("备份清单过大，请分批修复")
	}
	if err := root.Mkdir(filepath.FromSlash(folder(root, id)), 0700); err != nil {
		return zero, err
	}
	for i, s := range steps {
		file := backupFile(root, id, i)
		if err := putFile(root, file, s.old, 0600, false); err != nil {
			return zero, fmt.Errorf("无法备份 %s · %w", s.rel, err)
		}
		actual, _, e := readAt(root, file, maxINI)
		if e != nil || digest(actual) != m.Entries[i].Before {
			return zero, fmt.Errorf("备份校验失败 %s，未写入 Mod", s.rel)
		}
	}
	if err := putFile(root, folder(root, id)+"/manifest.json", b, 0600, false); err != nil {
		return zero, err
	}
	if _, err := loadManifest(root, id); err != nil {
		return zero, fmt.Errorf("备份清单校验失败，未写入 Mod · %w", err)
	}
	err = runSwaps(steps, func(s swap) error { return replaceOne(root, s) }, func() error { return markBatch(root, id, "APPLIED") })
	if err != nil {
		return zero, fmt.Errorf("备份 %s · %w", id, err)
	}
	m.State = "applied"
	return m.Batch, nil
}

func loadManifest(root *os.Root, id string) (*manifest, error) {
	if !batchRE.MatchString(id) {
		return nil, errors.New("无效的备份编号")
	}
	b, _, err := readAt(root, folder(root, id)+"/manifest.json", maxManifest)
	if err != nil {
		return nil, err
	}
	var m manifest
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	if m.Schema != 1 || m.ID != id || m.Files != len(m.Entries) || m.Files < 1 || m.Files > maxFiles || m.Created.IsZero() {
		return nil, errors.New("备份清单格式错误")
	}
	members := map[string]bool{}
	n := 0
	for _, e := range m.Entries {
		key := strings.ToLower(e.Path)
		if members[key] || !validINI(e.Path) || !sumRE.MatchString(e.Before) || !sumRE.MatchString(e.After) || e.Before == e.After || len(e.Changes) == 0 {
			return nil, errors.New("备份文件名或校验值无效")
		}
		members[key] = true
		n += len(e.Changes)
	}
	if n != m.Fields || n > 3*maxRows {
		return nil, errors.New("备份字段数量不一致")
	}
	m.State = "pending"
	for _, marker := range []string{"APPLIED", "RESTORED"} {
		if st, e := checked(root, folder(root, id)+"/"+marker); e == nil && st.Mode().IsRegular() {
			m.State = strings.ToLower(marker)
		} else if e != nil && !os.IsNotExist(e) {
			return nil, e
		}
	}
	return &m, nil
}

// A backup is allowed to reverse edits to recognized numeric fields only.
// Reconstruct the post-image and check that no other text was changed.
func verifyBackup(data []byte, e entry) error {
	if digest(data) != e.Before {
		return errors.New("备份原件校验失败")
	}
	d, err := parseINI(data)
	if err != nil {
		return err
	}
	type token struct {
		key string
		at  *span
	}
	fields := map[int]token{}
	for _, s := range d.sections {
		if s.problem != "" || s.hash == nil {
			continue
		}
		for name, a := range map[string]*span{"hash": s.hash, "match_first_index": s.first, "match_index_count": s.count} {
			if a != nil {
				fields[a.line] = token{name, a}
			}
		}
	}
	var ops []change
	for _, op := range e.Changes {
		t, ok := fields[op.Line]
		if !ok || t.key != op.Field || t.at.text != op.From || op.From == op.To {
			return errors.New("备份与字段记录不一致")
		}
		if op.Field == "hash" {
			if !literalRE.MatchString(op.To) {
				return errors.New("无效的哈希修改记录")
			}
		} else if !intRE.MatchString(op.To) || len(op.To) > 10 {
			return errors.New("无效的索引修改记录")
		}
		ops = append(ops, edit(op.Field, t.at, op.To))
	}
	replay, err := d.render(ops)
	if err != nil || digest(replay) != e.After {
		return errors.New("重放校验失败，拒绝覆盖")
	}
	return nil
}

func restore(dir, id string) (Batch, error) {
	var zero Batch
	base, err := modsPath(dir)
	if err != nil {
		return zero, err
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		return zero, err
	}
	defer root.Close()
	lock, err := begin(root, false, batchDir(root, id))
	if err != nil {
		return zero, err
	}
	defer lock.Close()
	m, err := loadManifest(root, id)
	if err != nil {
		return zero, err
	}
	if m.State == "restored" {
		return zero, errors.New("此批次已经恢复")
	}
	var steps []swap
	total := 0
	for i, e := range m.Entries {
		orig, _, err := readAt(root, backupFile(root, id, i), maxINI)
		if err != nil {
			return zero, err
		}
		if err := verifyBackup(orig, e); err != nil {
			return zero, fmt.Errorf("%s · %w", e.Path, err)
		}
		total += len(orig)
		if total > maxTotal {
			return zero, errors.New("备份超过大小上限")
		}
		live, st, err := readAt(root, e.Path, maxINI)
		if err != nil {
			return zero, err
		}
		sum := digest(live)
		if sum == e.Before {
			continue
		}
		if sum != e.After {
			return zero, fmt.Errorf("%s 在修复后又被修改。为保留新改动，整批未恢复", e.Path)
		}
		if st.Mode().Perm()&0200 == 0 {
			return zero, fmt.Errorf("%s 为只读文件", e.Path)
		}
		steps = append(steps, swap{e.Path, live, orig})
	}
	err = runSwaps(steps, func(s swap) error { return replaceOne(root, s) }, func() error { return markBatch(root, id, "RESTORED") })
	if err != nil {
		return zero, err
	}
	m.State = "restored"
	return m.Batch, nil
}

type History struct {
	Root    string   `json:"root"`
	Items   []Batch  `json:"items"`
	Notices []string `json:"notices"`
}

func listBatches(dir string) (History, error) {
	result := History{Items: []Batch{}, Notices: []string{}}
	base, err := modsPath(dir)
	if err != nil {
		return result, err
	}
	result.Root = base
	root, err := os.OpenRoot(base)
	if err != nil {
		return result, err
	}
	defer root.Close()
	names := []string{backupDir(base)}
	if names[0] != backupName {
		names = append(names, backupName)
	}
	for _, name := range names {
		if _, err := checked(root, name); os.IsNotExist(err) {
			continue
		} else if err != nil {
			return result, err
		}
		dirs, err := fs.ReadDir(root.FS(), name)
		if err != nil {
			return result, err
		}
		for _, d := range dirs {
			if !d.IsDir() || !batchRE.MatchString(d.Name()) || batchDir(root, d.Name()) != name {
				continue
			}
			m, err := loadManifest(root, d.Name())
			if err != nil {
				if len(result.Notices) < 30 {
					result.Notices = append(result.Notices, d.Name()+" 清单不可用 · "+err.Error())
				}
				continue
			}
			result.Items = append(result.Items, m.Batch)
		}
	}
	slices.SortFunc(result.Items, func(a, b Batch) int { return b.Created.Compare(a.Created) })
	return result, nil
}
