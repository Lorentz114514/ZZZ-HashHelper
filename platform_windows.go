package main

import (
	"os"
	"syscall"
	"unsafe"
)

func isLink(st os.FileInfo) bool {
	if st.Mode()&os.ModeSymlink != 0 {
		return true
	}
	info, ok := st.Sys().(*syscall.Win32FileAttributeData)
	return ok && info.FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0
}

var kernel = syscall.NewLazyDLL("kernel32.dll")

func tryLock(f *os.File) error {
	var ov syscall.Overlapped
	// LOCKFILE_EXCLUSIVE_LOCK | LOCKFILE_FAIL_IMMEDIATELY. Closing the
	// handle releases the byte-range lock even after an interrupted run.
	ret, _, err := kernel.NewProc("LockFileEx").Call(f.Fd(), 3, 0, 1, 0, uintptr(unsafe.Pointer(&ov)))
	if ret == 0 {
		return err
	}
	return nil
}
