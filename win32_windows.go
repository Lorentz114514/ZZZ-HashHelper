package main

import (
	"syscall"
	"unsafe"
)

// Thin bindings for the native Unicode controls. All UI calls run on the
// window's message thread. No library other than Windows itself is needed.
var (
	user32       = syscall.NewLazyDLL("user32.dll")
	gdi          = syscall.NewLazyDLL("gdi32.dll")
	comctl       = syscall.NewLazyDLL("comctl32.dll")
	module, _, _ = kernel.NewProc("GetModuleHandleW").Call(0)
	sendMessage  = user32.NewProc("SendMessageW")
)

type rect struct{ left, top, right, bottom int32 }
type message struct {
	hwnd    uintptr
	id      uint32
	wp, lp  uintptr
	time    uint32
	x, y    int32
	private uint32
}
type windowClass struct {
	style                              uint32
	proc                               uintptr
	extraClass, extraWindow            int32
	instance, icon, cursor, background uintptr
	menu, name                         *uint16
}
type drawItem struct {
	kind, id, item, action, state uint32
	hwnd, dc                      uintptr
	bounds                        rect
	data                          uintptr
}
type listColumn struct {
	mask, format, width                     int32
	title                                   *uint16
	max, sub, image, order, min, def, ideal int32
}
type listItem struct {
	mask, index, sub, state, stateMask int32
	text                               *uint16
	max, image                         int32
	param                              uintptr
	indent, group, columns             int32
	columnsPtr, formatPtr              uintptr
	groupIndex                         int32
}

func u16(s string) *uint16 { v, _ := syscall.UTF16PtrFromString(s); return v }

//go:uintptrescapes
func win(name string, args ...uintptr) uintptr {
	r, _, _ := user32.NewProc(name).Call(args...)
	return r
}

//go:uintptrescapes
func callGDI(name string, args ...uintptr) uintptr {
	r, _, _ := gdi.NewProc(name).Call(args...)
	return r
}

//go:uintptrescapes
func send(h, msg, w, l uintptr) uintptr { r, _, _ := sendMessage.Call(h, msg, w, l); return r }
func caption(h uintptr, t string)       { win("SetWindowTextW", h, uintptr(unsafe.Pointer(u16(t)))) }
func content(h uintptr) string {
	buf := make([]uint16, win("GetWindowTextLengthW", h)+1)
	win("GetWindowTextW", h, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return syscall.UTF16ToString(buf)
}
func alert(h uintptr, title, text string, flags uintptr) bool {
	return win("MessageBoxW", h, uintptr(unsafe.Pointer(u16(text))), uintptr(unsafe.Pointer(u16(title))), flags) == 6
}
func rgb(v uintptr) uintptr { return (v&255)<<16 | v&0xff00 | v>>16 }
func solid(dc uintptr, r rect, color uintptr) {
	b := callGDI("CreateSolidBrush", rgb(color))
	win("FillRect", dc, uintptr(unsafe.Pointer(&r)), b)
	callGDI("DeleteObject", b)
}
func paintText(dc, font uintptr, r rect, s string, color, flags uintptr) {
	old := callGDI("SelectObject", dc, font)
	callGDI("SetBkMode", dc, 1)
	callGDI("SetTextColor", dc, rgb(color))
	win("DrawTextW", dc, uintptr(unsafe.Pointer(u16(s))), ^uintptr(0), uintptr(unsafe.Pointer(&r)), flags|0x800|0x8000)
	callGDI("SelectObject", dc, old)
}
func nativeControl(parent uintptr, id int, class, title string, style, extra uintptr) uintptr {
	return win("CreateWindowExW", extra, uintptr(unsafe.Pointer(u16(class))), uintptr(unsafe.Pointer(u16(title))),
		0x40000000|0x10000|style, 0, 0, 100, 40, parent, uintptr(id), module, 0)
}
func addChoice(h uintptr, title string) { send(h, 0x143, 0, uintptr(unsafe.Pointer(u16(title)))) }
func combo(h uintptr) int               { return int(int32(send(h, 0x147, 0, 0))) }
func selected(h uintptr) int            { return int(int32(send(h, 0x100c, ^uintptr(0), 2))) }
func rowCheck(h uintptr, i int) bool    { return send(h, 0x102c, uintptr(i), 0xf000)>>12 == 2 }
func checkRow(h uintptr, i, state int) {
	it := listItem{state: int32(state << 12), stateMask: 0xf000}
	send(h, 0x102b, uintptr(i), uintptr(unsafe.Pointer(&it)))
}
func addColumn(h uintptr, col, width int, title string) {
	v := listColumn{mask: 6, width: int32(width), title: u16(title)}
	send(h, 0x1061, uintptr(col), uintptr(unsafe.Pointer(&v)))
}
func addLine(h uintptr, i int, cells []string) {
	for j, c := range cells {
		v := listItem{mask: 1, index: int32(i), sub: int32(j), text: u16(c)}
		if j == 0 {
			send(h, 0x104d, 0, uintptr(unsafe.Pointer(&v)))
		} else {
			send(h, 0x1074, uintptr(i), uintptr(unsafe.Pointer(&v)))
		}
	}
}

func localInstalls() []string {
	var paths []string
	drives, _, _ := kernel.NewProc("GetLogicalDrives").Call()
	for i := 2; i < 26; i++ {
		if drives&(1<<i) == 0 {
			continue
		}
		root := string(rune('A'+i)) + ":\\"
		kind, _, _ := kernel.NewProc("GetDriveTypeW").Call(uintptr(unsafe.Pointer(u16(root))))
		if kind == 3 {
			paths = append(paths, root+"ZZZMOD", root+"d3dxSkinManage")
		}
	}
	return paths
}

func dropped(w uintptr) string {
	defer shell.NewProc("DragFinish").Call(w)
	buf := make([]uint16, 32768)
	n, _, _ := shell.NewProc("DragQueryFileW").Call(w, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

func chooseCSV(h uintptr) string {
	var dialog struct {
		size                           uint32
		owner, instance                uintptr
		filter, custom                 *uint16
		maxCustom, index               uint32
		file                           *uint16
		max                            uint32
		title                          *uint16
		maxTitle                       uint32
		dir, caption                   *uint16
		flags                          uint32
		off, ext                       uint16
		def                            *uint16
		data, hook, template, reserved uintptr
		n, extended                    uint32
	}
	buf := make([]uint16, 32768)
	filter := []uint16{'C', 'S', 'V', 0, '*', '.', 'c', 's', 'v', 0, 0}
	dialog.size = uint32(unsafe.Sizeof(dialog))
	dialog.owner = h
	dialog.filter = &filter[0]
	dialog.file = &buf[0]
	dialog.max = uint32(len(buf))
	dialog.flags = 0x180c
	ok, _, _ := syscall.NewLazyDLL("comdlg32.dll").NewProc("GetOpenFileNameW").Call(uintptr(unsafe.Pointer(&dialog)))
	if ok == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

// Copy only the eight ASCII hex characters from the selected catalog row.
func copyHash(h uintptr, value string) bool {
	if len(value) != 8 || win("OpenClipboard", h) == 0 {
		return false
	}
	defer win("CloseClipboard")
	mem, _, _ := kernel.NewProc("GlobalAlloc").Call(2, 18)
	if mem == 0 {
		return false
	}
	addr, _, _ := kernel.NewProc("GlobalLock").Call(mem)
	if addr != 0 {
		kernel.NewProc("lstrcpyW").Call(addr, uintptr(unsafe.Pointer(u16(value))))
		kernel.NewProc("GlobalUnlock").Call(mem)
		if win("EmptyClipboard") != 0 && win("SetClipboardData", 13, mem) != 0 {
			return true
		}
	}
	kernel.NewProc("GlobalFree").Call(mem)
	return false
}
