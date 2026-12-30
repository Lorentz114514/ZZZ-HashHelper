//go:build !windows

package main

import (
	"os"
	"syscall"
)

func isLink(st os.FileInfo) bool { return st.Mode()&os.ModeSymlink != 0 }
func tryLock(f *os.File) error   { return syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) }
