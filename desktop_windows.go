package main

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"syscall"
	"unsafe"
)

var (
	shell = syscall.NewLazyDLL("shell32.dll")
	ole   = syscall.NewLazyDLL("ole32.dll")
)

func configureConsole() {
	title, _ := syscall.UTF16PtrFromString("ZZZ 哈希助手 · 请保留此窗口")
	kernel.NewProc("SetConsoleTitleW").Call(uintptr(unsafe.Pointer(title)))
}
func openBrowser(address string) error {
	u, err := syscall.UTF16PtrFromString(address)
	if err != nil {
		return err
	}
	open := shell.NewProc("ShellExecuteW")
	if e := open.Find(); e != nil {
		return fmt.Errorf("无法调用系统浏览器 · %w", e)
	}
	result, _, _ := open.Call(0, 0, uintptr(unsafe.Pointer(u)), 0, 0, 1)
	if result <= 32 {
		return fmt.Errorf("无法启动默认浏览器 (%d)", result)
	}
	return nil
}
func canPick() bool {
	for _, method := range []*syscall.LazyProc{ole.NewProc("CoInitializeEx"), ole.NewProc("CoUninitialize"), ole.NewProc("CoCreateInstance"), ole.NewProc("CoTaskMemFree"), shell.NewProc("SHCreateItemFromParsingName")} {
		if method.Find() != nil {
			return false
		}
	}
	return true
}

// IFileOpenDialog is part of the Windows shell. No external dialog program,
// browser extension, shell command line, or PowerShell script is required.
type shellObject struct{ table *[28]uintptr }

//go:uintptrescapes
func (obj *shellObject) method(index int, args ...uintptr) uint32 {
	values := append([]uintptr{uintptr(unsafe.Pointer(obj))}, args...)
	ret, _, _ := syscall.SyscallN(obj.table[index], values...)
	runtime.KeepAlive(obj)
	return uint32(ret)
}
func failed(hr uint32) bool { return int32(hr) < 0 }

func chooseDir(previous string) (string, error) {
	if !canPick() {
		return "", errors.New("系统目录选择器不可用，请直接粘贴路径")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr, _, _ := ole.NewProc("CoInitializeEx").Call(0, 2|4) // STA, disable OLE1 DDE
	if failed(uint32(hr)) {
		return "", errors.New("无法初始化系统目录选择器，可直接粘贴路径")
	}
	defer ole.NewProc("CoUninitialize").Call()
	clsid := syscall.GUID{Data1: 0xdc1c5a9c, Data2: 0xe88a, Data3: 0x4dde, Data4: [8]byte{0xa5, 0xa1, 0x60, 0xf8, 0x2a, 0x20, 0xae, 0xf7}}
	iidDialog := syscall.GUID{Data1: 0xd57c7288, Data2: 0xd4ad, Data3: 0x4768, Data4: [8]byte{0xbe, 0x02, 0x9d, 0x96, 0x95, 0x32, 0xd9, 0x60}}
	iidItem := syscall.GUID{Data1: 0x43826d1e, Data2: 0xe718, Data3: 0x42ee, Data4: [8]byte{0xbc, 0x55, 0xa1, 0xe2, 0x61, 0xc3, 0x7b, 0xfe}}
	var dialog *shellObject
	hr, _, _ = ole.NewProc("CoCreateInstance").Call(uintptr(unsafe.Pointer(&clsid)), 0, 1, uintptr(unsafe.Pointer(&iidDialog)), uintptr(unsafe.Pointer(&dialog)))
	if failed(uint32(hr)) || dialog == nil {
		return "", errors.New("无法启用 Windows 文件夹选择器，可直接粘贴路径")
	}
	defer dialog.method(2)
	var flags uint32
	if failed(dialog.method(10, uintptr(unsafe.Pointer(&flags)))) || failed(dialog.method(9, uintptr(flags|0x20|0x40|0x800|0x2000000))) {
		return "", errors.New("系统文件夹选项不可用，请直接粘贴路径")
	}
	title, _ := syscall.UTF16PtrFromString("ZZZ 哈希助手 · 选择文件夹")
	dialog.method(17, uintptr(unsafe.Pointer(title)))
	runtime.KeepAlive(title)
	if dir, err := cleanInput(previous); err == nil {
		if st, e := os.Stat(dir); e == nil && st.IsDir() {
			text, _ := syscall.UTF16PtrFromString(dir)
			var item *shellObject
			hr, _, _ = shell.NewProc("SHCreateItemFromParsingName").Call(uintptr(unsafe.Pointer(text)), 0, uintptr(unsafe.Pointer(&iidItem)), uintptr(unsafe.Pointer(&item)))
			if !failed(uint32(hr)) && item != nil {
				dialog.method(12, uintptr(unsafe.Pointer(item)))
				item.method(2)
			}
		}
	}
	code := dialog.method(3, 0)
	if code == 0x800704c7 {
		return "", nil
	} // ERROR_CANCELLED
	if failed(code) {
		return "", fmt.Errorf("目录选择失败 (0x%x)，请直接粘贴路径", code)
	}
	var result *shellObject
	if failed(dialog.method(20, uintptr(unsafe.Pointer(&result)))) || result == nil {
		return "", errors.New("未能获取所选目录")
	}
	defer result.method(2)
	var ptr *uint16
	if failed(result.method(5, 0x80058000, uintptr(unsafe.Pointer(&ptr)))) || ptr == nil {
		return "", errors.New("请选本地文件夹")
	}
	defer ole.NewProc("CoTaskMemFree").Call(uintptr(unsafe.Pointer(ptr)))
	var units []uint16
	for i := 0; i < 32768; i++ {
		v := *(*uint16)(unsafe.Add(unsafe.Pointer(ptr), 2*i))
		if v == 0 {
			return syscall.UTF16ToString(units), nil
		}
		units = append(units, v)
	}
	return "", errors.New("系统路径过长")
}
