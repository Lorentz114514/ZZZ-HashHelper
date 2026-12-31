//go:build !windows

package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLoopbackUI(t *testing.T) {
	base, e := openDatabase("")
	if e != nil {
		t.Fatal(e)
	}
	mods := t.TempDir()
	a := file(t, mods, "中文/test.ini", []byte(example2))
	app := newUI(base, mods, "127.0.0.1:31412")
	origin := "http://" + app.host
	request := func(method, url, token, from string, body any, code int) []byte {
		t.Helper()
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(method, url, bytes.NewReader(data))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", from)
		r.Header.Set("X-ZZZ-Session", token)
		w := httptest.NewRecorder()
		app.ServeHTTP(w, r)
		if w.Code != code {
			t.Fatalf("%s %d %s", url, w.Code, w.Body.String())
		}
		if w.Header().Get("Content-Security-Policy") == "" || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("missing security headers")
		}
		return w.Body.Bytes()
	}
	post := func(name string, body any, code int) []byte {
		t.Helper()
		return request(http.MethodPost, origin+"/api/"+name, app.token, origin, body, code)
	}
	for _, url := range []string{"/", "/style.css", "/app.js", "/mark.svg"} {
		b := request("GET", origin+url, "", "", nil, 200)
		if len(b) == 0 || bytes.Contains(b, []byte(app.token)) || bytes.Contains(b, []byte(mods)) {
			t.Fatal("exposed private session in static assets")
		}
	}
	request("GET", origin+"/api/info", "", "", nil, 404)
	request("GET", "http://localhost:31412/", "", "", nil, 403)
	request("POST", origin+"/api/info", "", origin, nil, 403)
	request("POST", origin+"/api/info", app.token, "http://invalid.example", nil, 403)
	post("info", nil, 200)
	post("ping", nil, 200)
	post("library", nil, 200)
	post("scan", map[string]any{"illegalKey": true}, 400)
	var p Plan
	if err := json.Unmarshal(post("scan", ScanRequest{Root: mods}, 200), &p); err != nil {
		t.Fatal(err)
	}
	if p.ID == "" || p.Root == "" || p.Summary.Ready != 1 {
		t.Fatal(p)
	}
	post("apply", applyRequest{Plan: "obsolete", IDs: []int{1}}, 400)
	post("apply", applyRequest{Plan: p.ID, IDs: []int{0}}, 400)
	post("apply", map[string]any{"plan": p.ID, "ids": []int{1}, "target": "anything"}, 400)
	assertContents(t, a, []byte(example2))
	var m Batch
	if err := json.Unmarshal(post("apply", applyRequest{Plan: p.ID, IDs: []int{1}}, 200), &m); err != nil {
		t.Fatal(err)
	}
	post("apply", applyRequest{Plan: p.ID, IDs: []int{1}}, 400)
	if !strings.Contains(string(read(t, a)), "496a781d") {
		t.Fatal("not written")
	}
	post("history", pathRequest{Root: mods}, 200)
	post("restore", pathRequest{Root: mods, ID: m.ID}, 200)
	assertContents(t, a, []byte(example2))
	if err := json.Unmarshal(post("demo", nil, 200), &p); err != nil || !p.Demo {
		t.Fatal("demo")
	}
	post("apply", applyRequest{Plan: p.ID, IDs: []int{1}}, 400)
	app.mu.Lock()
	post("info", nil, 409)
	app.mu.Unlock()
	post("bogus", nil, 400)
	dir := newManager(t)
	post("slots", map[string]string{"id": "fake"}, 400)
	var installInfo managerInfo
	if e := json.Unmarshal(post("d3dx", pathRequest{Root: dir}, 200), &installInfo); e != nil || installInfo.ID == "" {
		t.Fatal(e)
	}
	post("slots", map[string]string{"id": installInfo.ID, "root": "elsewhere"}, 400)
	post("slots", map[string]string{"id": installInfo.ID}, 200)
	post("slots", map[string]string{"id": installInfo.ID}, 400)
	post("exit", nil, 200)
	select {
	case <-app.close:
	default:
		t.Fatal("exit not signalled")
	}
}

func TestCLI(t *testing.T) {
	dir := t.TempDir()
	a := file(t, dir, "a.ini", []byte(example1))
	b := file(t, dir, "b.ini", []byte(example3))
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	call := func(args ...string) []byte {
		t.Helper()
		var buf bytes.Buffer
		if err := run(args, &buf); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	for _, cmd := range []string{"help", "info", "version", "demo"} {
		if len(call(cmd)) == 0 {
			t.Fatal(cmd)
		}
	}
	var p Plan
	if e := json.Unmarshal(call("scan", "-mods", dir, "-json"), &p); e != nil {
		t.Fatal(e)
	}
	if len(p.Rows) != 2 || p.Summary.Ready != 1 || p.Summary.Review != 1 {
		t.Fatal(p)
	}
	assertContents(t, a, []byte(example1))
	var result struct {
		Batch *Batch `json:"batch"`
	}
	if e := json.Unmarshal(call("scan", "-mods", dir, "-apply", "-json"), &result); e != nil || result.Batch == nil {
		t.Fatal(e, result)
	}
	if result.Batch.Files != 1 {
		t.Fatal("affected review items")
	}
	assertContents(t, b, []byte(example3))
	if !bytes.Contains(call("history", "-mods", dir, "-json"), []byte(result.Batch.ID)) {
		t.Fatal("no history")
	}
	call("restore", "-mods", dir, "-id", result.Batch.ID, "-json")
	assertContents(t, a, []byte(example1))
	call("scan", "-mods", dir, "-rules", "examples/rules.csv")
	call("scan", "-mods", "examples/LocalMods", "-old", "examples/old", "-new", "examples/new")
	bad := [][]string{{"scan"}, {"scan", "-mods", dir, "-old", dir}, {"scan", "-mods", dir, "-frame", dir, "-apply"}, {"scan", "-mods", dir, "-rules", "examples/rules.csv", "-apply"}, {"restore", "-mods", dir, "-id", "../x"}, {"info", "extra"}, {"bogus"}}
	for _, args := range bad {
		if e := run(args, new(bytes.Buffer)); e == nil {
			t.Errorf("should fail %v", args)
		}
	}
}
