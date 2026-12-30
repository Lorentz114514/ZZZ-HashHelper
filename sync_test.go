package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

// A local, deterministic GitHub response fixture. Nothing in the default
// test suite requires Internet access or uses an actual Mods directory.
func mockRepo(t *testing.T, lib *Library, mode string) (remote, *atomic.Int32) {
	t.Helper()
	head := strings.Repeat("a", 40)
	treeID := strings.Repeat("b", 40)
	payload := []byte(`[{"component_name":"Body","ib":"0f123456","object_classifications":["A"],"object_indexes":[0]}]`)
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.Header.Get("Authorization") != "" {
			t.Error("not a public read-only request")
		}
		send := func(v any) {
			if e := json.NewEncoder(w).Encode(v); e != nil {
				t.Error(e)
			}
		}
		switch r.URL.Path {
		case "/git/ref/heads/main":
			if mode == "rate" {
				w.WriteHeader(429)
				return
			}
			if mode == "invalid" {
				fmt.Fprint(w, "not json")
				return
			}
			send(map[string]any{"object": map[string]string{"sha": head, "type": "commit"}})
		case "/compare/" + lib.Head + "..." + head:
			state := "ahead"
			if mode == "rollback" {
				state = "behind"
			}
			send(map[string]any{"status": state, "merge_base_commit": map[string]string{"sha": lib.Head}})
		case "/git/commits/" + head:
			send(map[string]any{"sha": head, "committer": map[string]string{"date": "2026-11-25T14:30:00Z"}, "tree": map[string]string{"sha": treeID}})
		case "/git/trees/" + treeID:
			if r.URL.Query().Get("recursive") != "1" {
				t.Error("missed tree recursion")
			}
			tree := treeList{SHA: treeID, Truncated: mode == "truncated"}
			for k, h := range lib.Agents {
				if mode == "removed" && k != "Ellen" {
					continue
				}
				b := h[len(h)-1].Blob
				size := 500
				if k == "Anby" {
					b = blobID(payload)
					size = len(payload)
				}
				tree.Tree = append(tree.Tree, treeEntry{"PlayerCharacterData/" + k + "/hash.json", "blob", b, size})
			}
			tree.Tree = append(tree.Tree, treeEntry{"PlayerCharacterData/Anby/Body.dds", "blob", head, 9999999})
			if mode == "badpath" {
				tree.Tree = append(tree.Tree, treeEntry{"PlayerCharacterData/../hash.json", "blob", head, 333})
			}
			send(tree)
		case "/raw/" + head + "/PlayerCharacterData/Anby/hash.json":
			hits.Add(1)
			if mode == "corrupt" {
				w.Write(append(payload, '\n'))
				return
			}
			w.Write(payload)
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)
	return remote{server.URL, server.URL + "/raw", server.Client()}, &hits
}
func TestSyncCacheAndDelta(t *testing.T) {
	base, err := decodeLibrary(embedded)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	rem, count := mockRepo(t, base, "valid")
	db, r, err := syncDB(context.Background(), dir, rem)
	if err != nil {
		t.Fatal(err)
	}
	if count.Load() != 1 || r.Changed != 1 || db.catalog.Info.Profiles != 92 || db.catalog.Info.Versions != 194 {
		t.Fatal(r)
	}
	if n := len(db.library.Agents["Anby"]); n != len(base.Agents["Anby"])+1 {
		t.Fatal("lost history")
	}
	local, e := openDatabase(dir)
	if e != nil {
		t.Fatal(e)
	}
	if local.catalog.Info.Head != db.catalog.Info.Head || local.catalog.Info.Source != "同步缓存" {
		t.Fatal(local.catalog.Info)
	}
	if row := checkCatalogRow(t, local.catalog, "4816de84"); row.New != "0f123456" {
		t.Fatal(row)
	}
	if _, result, err := syncDB(context.Background(), dir, rem); err != nil || result.Changed != 0 || count.Load() != 1 {
		t.Fatal("redundant fetch", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, cacheFile))
	if err != nil {
		t.Fatal(err)
	}
	bad := bytes.Replace(raw, []byte("0f123456"), []byte("0f123457"), 1)
	if !json.Valid(bad) || bytes.Equal(raw, bad) {
		t.Fatal("fixture")
	}
	file(t, dir, cacheFile, bad)
	if check, e := openDatabase(dir); e != nil || check.catalog.Info.Head != base.Head || check.catalog.Info.Note == "" {
		t.Fatal("accepted a damaged ID")
	}
	db.library.Agents["Anby"][0].Parts[0].IB = "12345678"
	if containsHistory(db.library, base) {
		t.Fatal("history changed without changing revision IDs")
	}
	file(t, dir, cacheFile, []byte("broken"))
	fallback, e := openDatabase(dir)
	if e != nil || fallback.catalog.Info.Head != base.Head || fallback.catalog.Info.Note == "" {
		t.Fatal("no offline fallback")
	}
}
func TestSyncRejectsInvalidRemote(t *testing.T) {
	lib, err := decodeLibrary(embedded)
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"rate", "invalid", "rollback", "truncated", "removed", "badpath", "corrupt"} {
		t.Run(mode, func(t *testing.T) {
			r, hits := mockRepo(t, lib, mode)
			next, _, err := r.update(context.Background(), lib)
			if err == nil || next != nil {
				t.Fatal("invalid repository accepted")
			}
			if mode != "corrupt" && hits.Load() != 0 {
				t.Fatal("downloaded unexpected resource")
			}
			if mode == "corrupt" {
				dir := t.TempDir()
				name := file(t, dir, cacheFile, embedded)
				if _, _, err := syncDB(context.Background(), dir, r); err == nil {
					t.Fatal("corrupt update accepted")
				}
				assertContents(t, name, embedded)
				if st, err := os.Stat(filepath.Join(dir, cacheFile)); err != nil || st.Size() != int64(len(embedded)) {
					t.Fatal("data changed")
				}
			}
		})
	}
}
