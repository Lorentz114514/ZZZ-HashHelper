package main

import (
	"context"
	"crypto/sha1" // GitHub's Git object identifier, not used as a signature.
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	repoPath  = "leotorrez/ZZ-Model-Importer-Assets"
	cacheFile = "catalog-v1.json"
)

type database struct {
	catalog  *Catalog
	library  *Library
	cacheDir string
}

func configDir() string {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		return ""
	}
	return filepath.Join(dir, "ZZZHashHelper")
}
func openDatabase(dir string) (*database, error) {
	base, err := decodeLibrary(embedded)
	if err != nil {
		return nil, err
	}
	source, note := "内置资料", ""
	if dir != "" {
		b, err := readRegular(filepath.Join(dir, cacheFile), maxCatalog)
		if err == nil {
			var other *Library
			other, err = decodeCache(b)
			if err == nil {
				if other.Date < base.Date || !containsHistory(other, base) {
					err = errors.New("本地库未包含当前程序的完整历史")
				} else {
					base = other
					source = "同步缓存"
				}
			}
		}
		if err != nil && !os.IsNotExist(err) {
			note = "已回到内置资料。缓存不可用 · " + err.Error()
		}
	}
	cat := buildCatalog(base, source)
	cat.Info.Note = note
	return &database{cat, base, dir}, nil
}

// Keep the checksum and payload in a single atomically replaced file. This
// detects accidental corruption even when the modified JSON is syntactically
// valid. Authenticity of a download is provided by HTTPS, not this checksum.
type diskCache struct {
	SHA256  string
	Library json.RawMessage
}

func encodeCache(lib *Library) ([]byte, error) {
	b, err := json.Marshal(lib)
	if err != nil {
		return nil, err
	}
	return json.Marshal(diskCache{digest(b), b})
}

func decodeCache(raw []byte) (*Library, error) {
	var cache diskCache
	if json.Unmarshal(raw, &cache) != nil || cache.SHA256 != digest(cache.Library) {
		return nil, errors.New("本地资料校验失败，请重新同步")
	}
	return decodeLibrary(cache.Library)
}

func containsHistory(other, base *Library) bool {
	for name, h := range base.Agents {
		ext := other.Agents[name]
		if len(ext) < len(h) || !reflect.DeepEqual(ext[:len(h)], h) {
			return false
		}
	}
	return true
}

type remote struct {
	api, raw string
	client   *http.Client
}

func github() remote {
	return remote{"https://api.github.com/repos/" + repoPath, "https://raw.githubusercontent.com/" + repoPath,
		&http.Client{Timeout: 25 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}
func (s remote) fetch(ctx context.Context, where string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, where, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "ZZZ-HashHelper/"+version)
	res, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("无法连接 GitHub · %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		if res.StatusCode == 429 || res.StatusCode == 403 {
			return nil, fmt.Errorf("GitHub 拒绝访问或请求过多（%d），请稍后再试", res.StatusCode)
		}
		return nil, fmt.Errorf("GitHub 响应 %d", res.StatusCode)
	}
	return readLimit(res.Body, limit)
}
func (s remote) apiJSON(ctx context.Context, suffix string, dest any) error {
	b, err := s.fetch(ctx, s.api+suffix, 24<<20)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, dest); err != nil {
		return fmt.Errorf("无法识别 GitHub 返回的数据 · %w", err)
	}
	return nil
}

type treeEntry struct {
	Path, Type, SHA string
	Size            int
}
type treeList struct {
	SHA       string
	Truncated bool
	Tree      []treeEntry
}

var profilePath = regexp.MustCompile(`^PlayerCharacterData/([A-Za-z0-9][A-Za-z0-9_. -]{0,99})/hash\.json$`)

func blobID(b []byte) string {
	h := sha1.New()
	fmt.Fprintf(h, "blob %d\x00", len(b))
	h.Write(b)
	return fmt.Sprintf("%x", h.Sum(nil))
}

// All remote addresses are built from constants, checked object IDs and
// restricted repository paths. No path, identifier or hash from Mods is sent.
func (s remote) update(ctx context.Context, old *Library) (*Library, int, error) {
	var ref struct{ Object struct{ SHA, Type string } }
	if err := s.apiJSON(ctx, "/git/ref/heads/main", &ref); err != nil {
		return nil, 0, err
	}
	head := ref.Object.SHA
	if !oidRE.MatchString(head) || ref.Object.Type != "commit" {
		return nil, 0, errors.New("GitHub 主线版本无效")
	}
	if head == old.Head {
		return old, 0, nil
	}
	var cmp struct {
		Status    string
		MergeBase struct{ SHA string } `json:"merge_base_commit"`
	}
	if err := s.apiJSON(ctx, "/compare/"+old.Head+"..."+head+"?per_page=1", &cmp); err != nil {
		return nil, 0, err
	}
	if cmp.Status != "ahead" || cmp.MergeBase.SHA != old.Head {
		return nil, 0, errors.New("远端提交并非当前版本的后续提交，保留原库")
	}
	var commit struct {
		SHA       string
		Committer struct{ Date time.Time }
		Tree      struct{ SHA string }
	}
	if err := s.apiJSON(ctx, "/git/commits/"+head, &commit); err != nil {
		return nil, 0, err
	}
	date := commit.Committer.Date.UTC().Format("2006-01-02")
	if commit.SHA != head || !oidRE.MatchString(commit.Tree.SHA) || commit.Committer.Date.IsZero() || date < old.Date {
		return nil, 0, errors.New("远端提交信息无效，保留原库")
	}
	var tree treeList
	if err := s.apiJSON(ctx, "/git/trees/"+commit.Tree.SHA+"?recursive=1", &tree); err != nil {
		return nil, 0, err
	}
	if tree.Truncated || tree.SHA != commit.Tree.SHA {
		return nil, 0, errors.New("下载的角色文件列表不完整")
	}
	files := map[string]treeEntry{}
	seen := map[string]bool{}
	var names []string
	for _, item := range tree.Tree {
		if !strings.HasPrefix(item.Path, "PlayerCharacterData/") || !strings.HasSuffix(strings.ToLower(item.Path), "/hash.json") {
			continue
		}
		m := profilePath.FindStringSubmatch(item.Path)
		if m == nil || item.Type != "blob" || item.Size <= 0 || item.Size > maxProfile || !oidRE.MatchString(item.SHA) || seen[strings.ToLower(m[1])] {
			return nil, 0, errors.New("远端角色清单结构异常")
		}
		seen[strings.ToLower(m[1])] = true
		files[m[1]] = item
		names = append(names, m[1])
	}
	if len(files) == 0 || len(files) > maxProfiles {
		return nil, 0, errors.New("远端未找到有效的角色资料")
	}
	next := &Library{Schema: 1, Head: head, Date: date, Agents: map[string][]Edition{}}
	removed, active := 0, 0
	for name, h := range old.Agents {
		next.Agents[name] = slices.Clone(h)
		if h[len(h)-1].Deleted {
			continue
		}
		active++
		if _, ok := files[name]; !ok {
			removed++
			next.Agents[name] = append(next.Agents[name], Edition{Date: date, Rev: head, Deleted: true})
		}
	}
	if removed*10 > active {
		return nil, 0, errors.New("远端一次移除了超过一成的角色资料，请检查来源，保留原库")
	}
	changed, total := removed, 0
	slices.Sort(names)
	for _, name := range names {
		node := files[name]
		h := next.Agents[name]
		if len(h) > 0 && h[len(h)-1].Blob == node.SHA {
			continue
		}
		where := s.raw + "/" + head + "/PlayerCharacterData/" + url.PathEscape(name) + "/hash.json"
		b, err := s.fetch(ctx, where, maxProfile)
		if err != nil {
			return nil, 0, fmt.Errorf("%s · %w", name, err)
		}
		if len(b) != node.Size || blobID(b) != node.SHA {
			return nil, 0, fmt.Errorf("%s 的下载内容与清单不一致", name)
		}
		total += len(b)
		if total > maxCatalog {
			return nil, 0, errors.New("更新资料超过大小上限")
		}
		parts, err := parseParts(b)
		if err != nil {
			return nil, 0, fmt.Errorf("%s · %w", name, err)
		}
		next.Agents[name] = append(h, Edition{Rev: head, Date: date, Blob: node.SHA, Parts: parts})
		changed++
	}
	return next, changed, nil
}

type SyncResult struct {
	Info    Info   `json:"info"`
	Changed int    `json:"changed"`
	Message string `json:"message"`
}

func syncDB(ctx context.Context, cacheDir string, server remote) (*database, SyncResult, error) {
	var result SyncResult
	if cacheDir == "" {
		return nil, result, errors.New("找不到用户配置目录")
	}
	if err := os.MkdirAll(cacheDir, 0700); err != nil {
		return nil, result, err
	}
	if !hasDir(cacheDir) {
		return nil, result, errors.New("缓存目录无效")
	}
	root, err := os.OpenRoot(cacheDir)
	if err != nil {
		return nil, result, err
	}
	defer root.Close()
	lock, err := root.OpenFile("update.lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, result, err
	}
	defer lock.Close()
	if err := tryLock(lock); err != nil {
		return nil, result, errors.New("另一个窗口正在更新资料")
	}
	db, err := openDatabase(cacheDir)
	if err != nil {
		return nil, result, err
	}
	lib, n, err := server.update(ctx, db.library)
	if err != nil {
		return nil, result, err
	}
	if lib.Head != db.library.Head {
		b, err := encodeCache(lib)
		if err != nil {
			return nil, result, err
		}
		checked, err := decodeCache(b)
		if err != nil {
			return nil, result, err
		}
		if len(b) > maxCatalog {
			return nil, result, errors.New("同步资料超过缓存上限，保留原库")
		}
		if err := putFile(root, cacheFile, b, 0600, true); err != nil {
			return nil, result, err
		}
		db = &database{buildCatalog(checked, "同步缓存"), checked, cacheDir}
	}
	result.Info = db.catalog.Info
	result.Changed = n
	if n == 0 {
		result.Message = "与公开仓库一致，未发现新的角色记录。"
	} else {
		result.Message = fmt.Sprintf("已同步 %d 份变化的角色或服装资料，请重新扫描 Mod。", n)
	}
	return db, result, nil
}
