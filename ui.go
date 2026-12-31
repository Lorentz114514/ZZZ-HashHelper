//go:build !windows

package main

import (
	"context"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

//go:embed web
var assets embed.FS

type localUI struct {
	db                *database
	root, host, token string
	mu                sync.Mutex
	plan              *Plan
	manager           *managerInfo
	last              atomic.Int64
	active            atomic.Int32
	close             chan struct{}
	quit              sync.Once
}

func newUI(db *database, root, host string) *localUI {
	s := &localUI{db: db, root: root, host: host, token: randomID(32), close: make(chan struct{})}
	s.last.Store(time.Now().Unix())
	return s
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func fail(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
func body[T any](r *http.Request) (T, error) {
	var value T
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if d.Decode(&value) != nil || !errors.Is(d.Decode(new(any)), io.EOF) {
		return value, errors.New("请求无法解析或内容超过上限")
	}
	return value, nil
}

func (s *localUI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; img-src 'self'; style-src 'self'; script-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'; object-src 'none'")
	if r.Host != s.host {
		http.Error(w, "请使用程序显示的本机地址", http.StatusForbidden)
		return
	}
	if r.Method == http.MethodGet {
		var file, typ string
		switch r.URL.Path {
		case "/":
			file = "index.html"
			typ = "text/html; charset=utf-8"
		case "/app.js":
			file = "app.js"
			typ = "text/javascript; charset=utf-8"
		case "/style.css":
			file = "style.css"
			typ = "text/css; charset=utf-8"
		case "/mark.svg":
			file = "mark.svg"
			typ = "image/svg+xml"
		default:
			http.NotFound(w, r)
			return
		}
		b, err := assets.ReadFile("web/" + file)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", typ)
		_, _ = w.Write(b)
		return
	}
	typ, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if r.Method != http.MethodPost || !strings.HasPrefix(r.URL.Path, "/api/") || typ != "application/json" ||
		r.Header.Get("Origin") != "http://"+s.host || subtle.ConstantTimeCompare([]byte(s.token), []byte(r.Header.Get("X-ZZZ-Session"))) != 1 {
		fail(w, 403, "本地会话无效，请通过程序打开界面")
		return
	}
	s.last.Store(time.Now().Unix())
	if r.URL.Path == "/api/ping" {
		writeJSON(w, 200, true)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	s.active.Add(1)
	defer func() { s.last.Store(time.Now().Unix()); s.active.Add(-1) }()
	if !s.mu.TryLock() {
		fail(w, 409, "有任务正在执行，请稍后再试")
		return
	}
	defer s.mu.Unlock()
	result, err := s.api(r)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, result)
}

type applyRequest struct {
	Plan     string `json:"plan"`
	IDs      []int  `json:"ids"`
	Reviewed bool   `json:"reviewed"`
}
type pathRequest struct {
	Root string `json:"root"`
	ID   string `json:"id,omitempty"`
}

func (s *localUI) api(r *http.Request) (any, error) {
	switch r.URL.Path {
	case "/api/info":
		root := s.root
		dir := managerGuess(root)
		managerFirst := dir != "" && (strings.EqualFold(root, dir) || strings.HasSuffix(strings.ToLower(root), strings.ToLower(managerEXE)))
		if managerFirst {
			root = ""
		}
		return map[string]any{"version": version, "root": root, "manager": dir, "managerFirst": managerFirst, "info": s.db.catalog.Info, "backupName": backupName, "picker": canPick()}, nil
	case "/api/d3dx":
		s.manager = nil
		v, err := body[pathRequest](r)
		if err != nil {
			return nil, err
		}
		result, err := inspectManager(v.Root)
		if err == nil {
			s.manager = result
		}
		return result, err
	case "/api/slots":
		v, err := body[struct {
			ID string `json:"id"`
		}](r)
		if err != nil {
			return nil, err
		}
		preview := s.manager
		s.manager = nil
		return installSlots(preview, v.ID)
	case "/api/pick":
		v, err := body[pathRequest](r)
		if err != nil {
			return nil, err
		}
		return chooseDir(v.Root)
	case "/api/library":
		return resources(s.db.library), nil
	case "/api/sync":
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
		defer cancel()
		db, result, err := syncDB(ctx, s.db.cacheDir, github())
		if err != nil {
			return nil, fmt.Errorf("同步失败，现有资料未更改。可用离线资料扫描 · %w", err)
		}
		if s.db.library.Head != db.library.Head {
			s.plan = nil
		}
		s.db = db
		return result, nil
	case "/api/demo":
		s.plan = nil
		return demoPlan()
	case "/api/scan":
		s.plan = nil
		input, err := body[ScanRequest](r)
		if err != nil {
			return nil, err
		}
		p, err := s.db.plan(input)
		if err == nil {
			s.plan = p
			s.root = p.Root
		}
		return p, err
	case "/api/apply":
		input, err := body[applyRequest](r)
		if err != nil {
			return nil, err
		}
		if s.plan == nil || input.Plan != s.plan.ID {
			return nil, errors.New("预览已失效，请重新扫描")
		}
		b, err := apply(s.plan, input.IDs, input.Reviewed)
		if err == nil {
			s.plan = nil
		}
		return b, err
	case "/api/history":
		v, err := body[pathRequest](r)
		if err != nil {
			return nil, err
		}
		return listBatches(v.Root)
	case "/api/restore":
		v, err := body[pathRequest](r)
		if err != nil {
			return nil, err
		}
		b, err := restore(v.Root, v.ID)
		if err == nil {
			s.plan = nil
		}
		return b, err
	case "/api/exit":
		s.quit.Do(func() { close(s.close) })
		return true, nil
	}
	return nil, errors.New("未知功能")
}

func serveUI(db *database, root string, noBrowser bool, w io.Writer) error {
	// This is an on-device file editor, not a hosted service. Never use a
	// public interface, static port, cookies or external web assets.
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("无法启动本机界面 · %w", err)
	}
	app := newUI(db, root, ln.Addr().String())
	srv := &http.Server{Handler: app, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 20 * time.Second, IdleTimeout: 45 * time.Second, MaxHeaderBytes: 16 << 10}
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ln) }()
	address := "http://" + app.host + "/#" + app.token
	fmt.Fprintln(w, "ZZZ 哈希助手  v"+version)
	fmt.Fprintln(w, "请保持此窗口开启。若浏览器没有自动打开，请在本机访问以下临时地址。")
	fmt.Fprintln(w, address)
	fmt.Fprintln(w, "仅限本机，请勿分享地址。可在页面选择「退出」以关闭工具。")
	if !noBrowser {
		if err := openBrowser(address); err != nil {
			fmt.Fprintln(w, "请复制上方地址到浏览器。", err)
		}
	}
	tick := time.NewTicker(15 * time.Second)
	defer tick.Stop()
	for {
		select {
		case err := <-done:
			if errors.Is(err, http.ErrServerClosed) {
				return nil
			}
			return err
		case <-tick.C:
			if noBrowser || app.active.Load() != 0 || time.Now().Unix()-app.last.Load() < 240 {
				continue
			}
		case <-app.close:
		}
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		err := srv.Shutdown(ctx)
		cancel()
		return err
	}
}
