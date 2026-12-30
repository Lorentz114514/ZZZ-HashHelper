package main

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

// Optional smoke test for the real shell dialog in an interactive Windows
// test session. Only the dialog owned by this specific test process can be
// selected. No interaction with the user's other applications is needed.
func TestWindowsDirectoryDialog(t *testing.T) {
	if os.Getenv("ZZHASH_TEST_DIALOG") != "1" {
		t.Skip("set ZZHASH_TEST_DIALOG=1 to test the native folder picker")
	}
	user := syscall.NewLazyDLL("user32.dll")
	win := user.NewProc("FindWindowW")
	pidOf := user.NewProc("GetWindowThreadProcessId")
	item := user.NewProc("GetDlgItem")
	enabled := user.NewProc("IsWindowEnabled")
	shown := user.NewProc("IsWindowVisible")
	post := user.NewProc("PostMessageW")
	dir := filepath.Join(t.TempDir(), "模组目录 anby")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, id := range []uintptr{1, 2} {
		stop := make(chan struct{})
		go func() {
			title, _ := syscall.UTF16PtrFromString("ZZZ 哈希助手 · 选择文件夹")
			tick := time.NewTicker(150 * time.Millisecond)
			defer tick.Stop()
			for {
				select {
				case <-stop:
					return
				case <-tick.C:
					w, _, _ := win.Call(0, uintptr(unsafe.Pointer(title)))
					if w == 0 {
						continue
					}
					var pid uint32
					pidOf.Call(w, uintptr(unsafe.Pointer(&pid)))
					if pid != uint32(os.Getpid()) {
						continue
					}
					if ok, _, _ := shown.Call(w); ok == 0 {
						continue
					}
					b, _, _ := item.Call(w, id)
					if id == 1 {
						// The Wine common dialog requires an explicit choice in its
						// file-name field. A dot selects the initial folder.
						edit, _, _ := item.Call(w, 0x480)
						if edit != 0 {
							input, _ := syscall.UTF16PtrFromString(".")
							user.NewProc("SetWindowTextW").Call(edit, uintptr(unsafe.Pointer(input)))
						}
					}
					if b == 0 {
						continue
					}
					if ok, _, _ := enabled.Call(b); ok != 0 {
						post.Call(w, 0x111, id, b)
					} // WM_COMMAND
				}
			}
		}()
		path, err := chooseDir(dir)
		close(stop)
		if err != nil {
			t.Fatal(err)
		}
		if id == 1 {
			got, e := os.Stat(path)
			want, _ := os.Stat(dir)
			if e != nil || !os.SameFile(want, got) {
				t.Fatalf("selected %q, expected %q (%v)", path, dir, e)
			}
		} else if path != "" {
			t.Fatalf("cancel returned %q", path)
		}
	}
}
