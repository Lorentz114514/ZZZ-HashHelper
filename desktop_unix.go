//go:build !windows

package main

import (
	"errors"
	"os/exec"
	"runtime"
	"strings"
)

func configureConsole() {}
func openBrowser(address string) error {
	tool := "xdg-open"
	if runtime.GOOS == "darwin" {
		tool = "open"
	}
	cmd := exec.Command(tool, address)
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}
func canPick() bool {
	for _, tool := range []string{"zenity", "kdialog"} {
		if _, err := exec.LookPath(tool); err == nil {
			return true
		}
	}
	return false
}
func chooseDir(previous string) (string, error) {
	var cmd *exec.Cmd
	if path, err := exec.LookPath("zenity"); err == nil {
		cmd = exec.Command(path, "--file-selection", "--directory", "--title=ZZZ 哈希助手 · 选择文件夹")
	} else if path, e := exec.LookPath("kdialog"); e == nil {
		cmd = exec.Command(path, "--getexistingdirectory")
	} else {
		return "", errors.New("系统没有图形选择器，请粘贴目录路径")
	}
	b, err := cmd.Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 1 {
			return "", nil
		}
		return "", errors.New("系统目录选择器不可用，请粘贴目录路径")
	}
	return strings.TrimSpace(string(b)), nil
}
