package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const (
	tabScan = 101 + iota
	tabLibrary
	tabHistory
	tabPlugin
	pathBox
	browse
	detect
	mode
	scanNow
	demo
	filter
	query
	export
	chooseReady
	chooseNone
	perform
	syncNow
	install
	table
	pathTitle
	summary
	detail
	activity
)
const (
	dark   = 0x182126
	lime   = 0xd3fa55
	ink    = 0x19252c
	muted  = 0x50616b
	paper  = 0xf4f6f7
	wmDone = 0x8001
)

var titles = map[int]string{
	tabScan: "Mod 修复", tabLibrary: "角色库", tabHistory: "备份恢复", tabPlugin: "自动角色位",
	export: "导出报告", browse: "浏览", detect: "自动定位", scanNow: "扫描 Mod", demo: "只读示例", chooseReady: "选中可修复",
	chooseNone: "清空", perform: "备份并修复", syncNow: "同步哈希资料", install: "安装插件",
}
var states = map[string]string{ready: "可修复", review: "需确认", blocked: "已拦截", current: "已匹配", unknown: "未收录", "applied": "已写入", "pending": "待恢复", "restored": "已恢复"}
var filters = []string{"", ready, review, blocked, current, unknown}
var modes = []string{"library", "local", "reference", "frame", "manual"}

type nativeView struct {
	h                        uintptr
	controls                 map[int]uintptr
	fonts                    [3]uintptr
	dpi, width, height, tab  int
	db                       *database
	root, manager            string
	plan                     *Plan
	history                  History
	plugin                   *managerInfo
	library                  []Resource
	rows                     []int
	checked                  map[int]bool
	choices                  []string
	busy, rendering, setting bool
	done                     chan func()
}

func (a *nativeView) px(v int) int { return (v*a.dpi + 48) / 96 }
func (a *nativeView) box(x, y, w, h int) rect {
	return rect{int32(a.px(x)), int32(a.px(y)), int32(a.px(x + w)), int32(a.px(y + h))}
}
func (a *nativeView) set(id int, s string) { caption(a.controls[id], s) }
func (a *nativeView) text(id int) string   { return strings.TrimSpace(content(a.controls[id])) }
func (a *nativeView) place(id, x, y, w, h int) {
	c := a.controls[id]
	win("MoveWindow", c, uintptr(a.px(x)), uintptr(a.px(y)), uintptr(a.px(w)), uintptr(a.px(h)), 1)
	win("ShowWindow", c, 5)
}
func (a *nativeView) font(size, weight int) uintptr {
	return callGDI("CreateFontW", uintptr(-a.px(size)), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(u16("Microsoft YaHei UI"))))
}
func (a *nativeView) setup() {
	a.fonts = [3]uintptr{a.font(15, 400), a.font(15, 600), a.font(21, 700)}
	add := func(id int, class string, style, extra uintptr) {
		c := nativeControl(a.h, id, class, titles[id], style, extra)
		a.controls[id] = c
		send(c, 0x30, a.fonts[0], 1)
	}
	for i := tabScan; i <= activity; i++ {
		switch i {
		case pathBox, query:
			add(i, "EDIT", 0x80|0x800000, 0)
			send(a.controls[i], 0xd3, 3, 8|(8<<16))
		case mode, filter:
			add(i, "COMBOBOX", 3|0x200000, 0)
		case table:
			add(i, "SysListView32", 0x1|0x4|0x8|0x8000|0x200000, 0)
		case pathTitle, summary, detail, activity:
			add(i, "STATIC", 13, 0)
		default:
			add(i, "BUTTON", 11, 0)
		}
	}
	for _, item := range []string{"内置 / 同步资料", "本地新旧对照", "新版参考 Mod", "帧分析目录", "手动 CSV 对照表"} {
		addChoice(a.controls[mode], item)
	}
	for i, key := range filters {
		label := states[key]
		if i == 0 {
			label = "全部状态"
		}
		addChoice(a.controls[filter], label)
	}
	for _, i := range []int{mode, filter} {
		send(a.controls[i], 0x14e, 0, 0)
		send(a.controls[i], 0x153, ^uintptr(0), uintptr(a.px(27)))
	}
	send(a.controls[query], 0x1501, 0, uintptr(unsafe.Pointer(u16("搜索角色、哈希或文件名"))))
	send(a.controls[pathBox], 0x1501, 0, uintptr(unsafe.Pointer(u16("拖入管理器或 Mods 目录，或点击自动定位"))))
	send(a.controls[table], 0x1036, 0, 0x10000|0x20)
	images, _, _ := comctl.NewProc("ImageList_Create").Call(1, uintptr(a.px(30)), 0x20, 1, 1)
	send(a.controls[table], 0x1003, 1, images)
	for col := 0; col < 6; col++ {
		addColumn(a.controls[table], col, 120, "")
	}
	shell.NewProc("DragAcceptFiles").Call(a.h, 1)
}

func (a *nativeView) layout() {
	if a.controls[table] == 0 {
		return
	}
	w, h := a.width, a.height
	for id, c := range a.controls {
		if id > tabPlugin {
			win("ShowWindow", c, 0)
		}
	}
	for i := 0; i < 4; i++ {
		a.place(tabScan+i, 216+i*125, 14, 118, 39)
	}
	a.place(syncNow, w-172, 14, 148, 39)
	a.place(pathTitle, 26, 79, w-52, 27)
	a.place(pathBox, 26, 111, w-412, 33)
	a.place(browse, w-378, 110, 80, 35)
	a.place(detect, w-290, 110, 112, 35)
	if a.tab == tabPlugin {
		a.place(install, w-170, 110, 144, 35)
	} else {
		a.place(scanNow, w-170, 110, 144, 35)
	}
	if a.tab == tabScan {
		a.place(mode, 26, 159, 181, 200)
		a.place(filter, 218, 159, 124, 210)
		a.place(query, 354, 159, w-624, 33)
		a.place(export, w-257, 158, 108, 35)
		a.place(demo, w-139, 158, 113, 35)
	} else if a.tab == tabLibrary {
		a.place(query, 26, 159, w-52, 33)
	}
	top := 204
	if a.tab == tabHistory || a.tab == tabPlugin {
		top = 155
	}
	if a.tab == tabLibrary {
		top = 120
		a.place(query, 26, 81, w-52, 33)
		for _, i := range []int{pathTitle, pathBox, browse, detect, scanNow} {
			win("ShowWindow", a.controls[i], 0)
		}
	}
	a.place(summary, 26, top, w-52, 33)
	a.place(table, 26, top+37, w-52, h-top-195)
	a.place(detail, 26, h-150, w-52, 76)
	off := 26
	if a.tab == tabScan || a.tab == tabHistory || a.tab == tabPlugin {
		a.place(perform, w-192, h-58, 166, 40)
		off = 204
	}
	if a.tab == tabScan {
		a.place(chooseReady, w-414, h-58, 130, 40)
		a.place(chooseNone, w-276, h-58, 74, 40)
		off = 427
	}
	a.place(activity, 26, h-60, w-off-26, 42)
	a.columns()
	win("RedrawWindow", a.h, 0, 0, 0x85)
}

func (a *nativeView) columns() {
	heads := []string{"状态", "角色", "部件 / 类型", "当前值", "目标值", "文件"}
	widths := []int{114, 124, 184, 110, 110}
	switch {
	case len(a.choices) > 0:
		heads = []string{"用户", "工作目录"}
		widths = []int{228}
	case a.tab == tabLibrary:
		heads = []string{"角色", "资料名", "部件 / 类型", "当前哈希", "收录日期", "历史哈希"}
		widths = []int{136, 153, 185, 115, 118}
	case a.tab == tabPlugin:
		heads = []string{"自动角色位", "默认分类", "实装版本", "来源"}
		widths = []int{185, 200, 126}
	case a.tab == tabHistory:
		heads = []string{"备份时间", "状态", "文件数", "修改数", "备份编号"}
		widths = []int{200, 119, 96, 96}
	}
	left := a.width - 83
	for i := 0; i < 6; i++ {
		size, title := 0, ""
		if i < len(heads) {
			title = heads[i]
			size = max(left, 100)
			if i < len(widths) {
				size = widths[i]
				left -= size
			}
		}
		col := listColumn{mask: 6, width: int32(a.px(size)), title: u16(title)}
		send(a.controls[table], 0x1060, uintptr(i), uintptr(unsafe.Pointer(&col)))
	}
}
func (a *nativeView) paint(d *drawItem) {
	id := int(d.id)
	text := content(d.hwnd)
	r := d.bounds
	bg, fg, font, flags := uintptr(0xe2e8eb), uintptr(ink), a.fonts[1], uintptr(0x25)
	switch {
	case id >= pathTitle:
		bg, flags = paper, 0x24
		if id == activity || id == detail {
			font, fg, flags = a.fonts[0], muted, 0x10
		}
		if id == summary {
			fg = 0x14664e
		}
	case id <= tabPlugin:
		bg, fg = dark, 0xd4dade
		if id == a.tab {
			bg, fg = lime, ink
		}
	case id == syncNow:
		bg, fg = 0x334146, 0xffffff
	case id == perform || id == install || id == scanNow:
		bg, fg = 0x12634e, 0xffffff
	}
	if d.state&1 != 0 {
		bg, fg = 0x377c69, 0xffffff
	}
	if d.state&4 != 0 {
		bg, fg = 0xe2e7e9, 0x849099
	}
	solid(d.dc, r, bg)
	paintText(d.dc, font, r, text, fg, flags)
	if d.state&16 != 0 {
		win("DrawFocusRect", d.dc, uintptr(unsafe.Pointer(&r)))
	}
}
func (a *nativeView) background() {
	var ps struct {
		dc           uintptr
		erase        int32
		paint        rect
		restore, inc int32
		reserved     [32]byte
	}
	dc := win("BeginPaint", a.h, uintptr(unsafe.Pointer(&ps)))
	solid(dc, a.box(0, 0, a.width+2, a.height+2), paper)
	solid(dc, a.box(0, 0, a.width+2, 67), dark)
	solid(dc, a.box(0, a.height-70, a.width+2, 1), 0xd4dcde)
	solid(dc, a.box(26, 19, 29, 29), lime)
	paintText(dc, a.fonts[2], a.box(26, 18, 29, 31), "Z", ink, 0x25)
	paintText(dc, a.fonts[2], a.box(65, 10, 150, 46), "ZZZ 哈希助手", 0xffffff, 0x24)
	win("EndPaint", a.h, uintptr(unsafe.Pointer(&ps)))
}
func (a *nativeView) fail(err error) {
	a.set(activity, "操作未完成，请查看提示。")
	alert(a.h, "ZZZ 哈希助手", err.Error(), 0x30)
}
func (a *nativeView) async(label string, action func() func()) {
	if a.busy {
		return
	}
	a.busy = true
	a.set(activity, label)
	for id, h := range a.controls {
		if id < pathTitle {
			win("EnableWindow", h, 0)
		}
	}
	go func() {
		a.done <- action()
		win("PostMessageW", a.h, wmDone, 0, 0)
	}()
}

// LPARAM may contain small integers. Interpret it as a pointer only for
// notifications whose Win32 contract carries a structure address.
func (a *nativeView) proc(h, msg, wp, lp uintptr) uintptr {
	switch msg {
	case 0x5:
		if wp != 1 && a.dpi > 0 {
			a.width = int(uint16(uintptr(lp))) * 96 / a.dpi
			a.height = int(uint16(uintptr(lp)>>16)) * 96 / a.dpi
			a.layout()
		}
		return 0
	case 0x24:
		if a.dpi > 0 {
			m := *(**[10]int32)(unsafe.Pointer(&lp))
			m[6] = int32(a.px(940))
			m[7] = int32(a.px(550))
			return 0
		}
	case 0x14:
		return 1
	case 0xf:
		a.background()
		return 0
	case 0x2b:
		a.paint(*(**drawItem)(unsafe.Pointer(&lp)))
		return 1
	case 0x111:
		if !a.busy && !a.setting {
			a.command(int(wp&0xffff), int(wp>>16))
		}
		return 0
	case 0x4e:
		if int(wp) == table && !a.rendering && !a.busy {
			n := *(**struct {
				hwnd, id           uintptr
				code               int32
				_                  uint32 // NMHDR tail padding on Win64
				item, sub          int32
				next, prev, change uint32
			})(unsafe.Pointer(&lp))
			if n.code == -101 && n.item >= 0 && int(n.item) < len(a.rows) {
				if (n.next^n.prev)&0xf000 != 0 {
					a.toggle(int(n.item))
				}
				if n.next&2 != 0 {
					a.describe(int(n.item))
				}
			}
			if n.code == -3 && a.tab == tabLibrary {
				idx := selected(a.controls[table])
				if idx >= 0 && idx < len(a.rows) {
					value := a.library[a.rows[idx]].Hash
					if copyHash(a.h, value) {
						a.set(activity, "已复制 "+value)
					}
				}
			}
			if n.code == -3 && len(a.choices) > 0 {
				a.pickWork()
			}
		}
	case 0x233:
		path := dropped(wp)
		if !a.busy && path != "" {
			a.navigate(tabScan)
			a.locate(path, true)
		}
		return 0
	case wmDone:
		var fn func()
		select {
		case fn = <-a.done:
		default:
			return 0
		}
		a.busy = false
		for id, h := range a.controls {
			if id < pathTitle {
				win("EnableWindow", h, 1)
			}
		}
		fn()
		return 0
	case 0x10:
		if a.busy {
			a.set(activity, "请等待当前操作结束后关闭。")
			return 0
		}
	case 2:
		win("PostQuitMessage", 0)
		return 0
	}
	return win("DefWindowProcW", h, msg, wp, uintptr(lp))
}

func serveUI(db *database, root string, _ bool, _ io.Writer) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	d := 96
	dpi := user32.NewProc("GetDpiForSystem")
	if dpi.Find() == nil {
		v, _, _ := dpi.Call()
		if v > 0 {
			d = int(v)
		}
	}
	a := &nativeView{dpi: d, db: db, controls: map[int]uintptr{}, done: make(chan func(), 1), width: 1080, height: 685}
	class := u16("ZZZHashHelperDesktop")
	init := [2]uint32{8, 0x4001}
	comctl.NewProc("InitCommonControlsEx").Call(uintptr(unsafe.Pointer(&init)))
	wc := windowClass{style: 3, proc: syscall.NewCallback(a.proc), instance: module, name: class,
		cursor: win("LoadCursorW", 0, 32512), icon: win("LoadIconW", module, uintptr(unsafe.Pointer(u16("APP"))))}
	if win("RegisterClassW", uintptr(unsafe.Pointer(&wc))) == 0 {
		return errors.New("不能注册 Windows 桌面窗口")
	}
	defer win("UnregisterClassW", uintptr(unsafe.Pointer(class)), module)
	sw, sh := int(win("GetSystemMetrics", 0)), int(win("GetSystemMetrics", 1))
	w, h := min(a.px(1120), sw), min(a.px(745), sh-40)
	a.h = win("CreateWindowExW", 0, uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(u16("ZZZ 哈希助手   /   v"+version))), 0x02cf0000, uintptr((sw-w)/2), uintptr((sh-h)/3), uintptr(w), uintptr(h), 0, 0, module, 0)
	if a.h == 0 {
		return errors.New("Windows 窗口创建失败")
	}
	a.setup()
	defer func() {
		for _, f := range a.fonts {
			callGDI("DeleteObject", f)
		}
	}()
	a.navigate(tabScan)
	win("ShowWindow", a.h, 5)
	win("UpdateWindow", a.h)
	a.locate(root, true)
	var m message
	for int32(win("GetMessageW", uintptr(unsafe.Pointer(&m)), 0, 0, 0)) > 0 {
		if m.id == 0x100 && m.wp == 13 && m.hwnd == a.controls[pathBox] && !a.busy {
			a.command(scanNow, 0)
			continue
		}
		if m.id == 0x100 && m.wp == 9 && win("IsDialogMessageW", a.h, uintptr(unsafe.Pointer(&m))) != 0 {
			continue
		}
		win("TranslateMessage", uintptr(unsafe.Pointer(&m)))
		win("DispatchMessageW", uintptr(unsafe.Pointer(&m)))
	}
	return nil
}

func (a *nativeView) navigate(id int) {
	if a.tab == id {
		return
	}
	a.setting = true
	a.tab = id
	a.choices = nil
	a.set(query, "")
	a.set(pathBox, a.root)
	a.set(pathTitle, "Mod 目录     /     可直接选择 ZZZMOD、work\\Mods 或单个 Mod 文件夹")
	a.set(scanNow, "扫描 Mod")
	a.set(perform, titles[perform])
	a.set(activity, "本地运行   ·   资料日期 "+a.db.catalog.Info.Date)
	a.set(detail, "")
	a.set(summary, "选择目录后扫描，核对差异再写入。")
	switch id {
	case tabHistory:
		a.set(perform, "恢复所选批次")
		a.set(scanNow, "查看备份")
		a.set(pathTitle, "备份恢复     /     请选择上次修复时扫描的目录")
	case tabPlugin:
		a.set(perform, "返回 Mod 修复")
		a.set(pathTitle, "numlinka   /   d3dxSkinManage 安装目录")
		a.set(pathBox, a.manager)
		a.set(detail, "安装后重新打开 D3dx，新实装角色会显示在「对象」栏。右键分类可查看实装名单。\r\n插件每 12 小时检查 BWIKI，分类参考 Enka。离线保留内置与上次名单，不上传本地文件。")
	case tabLibrary:
		a.library = resources(a.db.library)
		a.set(detail, "双击一行复制当前哈希。可搜索中英文名、部件或哈希。实装名单与哈希资料单独更新，新角色可能暂时没有模型资料。")
	}
	a.setting = false
	a.layout()
	a.render()
	if id == tabScan && a.plan != nil && len(a.plan.Notices) > 0 {
		a.set(detail, a.plan.Notices[0])
	}
	if id == tabPlugin {
		a.inspect()
	}
	if id == tabHistory && a.root != "" {
		a.loadBackup()
	}
}

func (a *nativeView) inspect() {
	a.plugin = nil
	a.set(install, "检测管理器")
	a.set(summary, "请选择 d3dxSkinManage.exe 所在文件夹，再检测安装状态。")
	if a.text(pathBox) == "" {
		return
	}
	m, err := inspectManager(a.text(pathBox))
	if err != nil {
		a.set(summary, err.Error())
		return
	}
	a.manager = m.Root
	a.setting = true
	a.set(pathBox, m.Root)
	a.setting = false
	a.plugin = m
	a.set(install, map[string]string{"ready": "安装插件", "upgrade": "升级插件", "installed": "重新检测", "conflict": "重新检测"}[m.Status])
	a.set(summary, map[string]string{"ready": "已识别管理器，安装前请退出 D3dx。", "upgrade": "检测到 v1.1.0，升级时会先备份旧插件。", "installed": "已安装自动角色位，请重启 D3dx 后登录绝区零。", "conflict": "同名插件内容不同，已保留原件。请先把旧插件移出 plugins。"}[m.Status])
	a.set(activity, "用户  /  "+strings.Join(m.Users, "、"))
}

func (a *nativeView) locate(input string, scan bool) {
	var dirs []string
	input = strings.Trim(strings.TrimSpace(input), "\"")
	if a.tab == tabScan {
		a.plan = nil
		a.set(activity, "等待扫描")
		a.set(perform, titles[perform])
	}
	if a.tab == tabHistory {
		a.history = History{}
		a.set(perform, "恢复所选批次")
	}
	if a.tab == tabPlugin {
		a.plugin = nil
		a.set(install, "检测管理器")
		a.set(perform, "返回 Mod 修复")
	}
	a.choices = nil
	a.render()
	if input == "" {
		seeds := localInstalls()
		if base := managerGuess(""); base != "" {
			seeds = append([]string{base}, seeds...)
		}
		dirs = autoWork(seeds)
		if d := uniqueWork(dirs); d != "" {
			dirs = []string{d}
		}
		if len(dirs) == 0 {
			input = detectMods()
		}
	} else {
		var err error
		if dir, e := cleanInput(input); e == nil && named(dir, managerEXE) {
			input = filepath.Dir(dir)
		}
		if hasDir(input) && a.tab != tabPlugin {
			dirs, err = choicesFor(filepath.Clean(input))
		}
		if err != nil {
			if base := findManager(input); base != "" {
				a.manager = base
			}
			a.set(summary, err.Error())
			a.set(detail, "可以重新选择管理器根目录，或在 D3dx 启用 Mod 后点「自动定位」。")
			return
		}
	}
	a.choices = nil
	if len(dirs) > 1 {
		a.choices = dirs
		a.set(summary, "找到多个用户。双击下方对应的工作目录继续。")
		a.set(perform, "使用选中目录")
		a.render()
		return
	}
	if len(dirs) == 1 {
		input = dirs[0]
	}
	if input == "" {
		a.set(summary, "未自动定位。请拖入 ZZZMOD 或 Mods 文件夹，或点「浏览」。")
		return
	}
	if base := findManager(input); base != "" {
		a.manager = base
	}
	a.setting = true
	a.set(pathBox, input)
	a.setting = false
	if a.tab == tabPlugin {
		a.render()
		a.inspect()
		return
	}
	a.root = input
	if a.tab == tabHistory {
		a.loadBackup()
		return
	}
	if scan {
		a.scan()
	}
}

func (a *nativeView) pickWork() {
	i := selected(a.controls[table])
	if i < 0 || i >= len(a.choices) {
		return
	}
	p := a.choices[i]
	a.choices = nil
	a.set(perform, map[int]string{tabScan: "备份并修复", tabHistory: "恢复所选批次", tabPlugin: "返回 Mod 修复"}[a.tab])
	a.locate(p, true)
}

func (a *nativeView) loadBackup() {
	a.history = History{}
	h, err := listBatches(a.root)
	if err != nil {
		a.render()
		a.set(detail, err.Error())
		return
	}
	a.history = h
	a.render()
	a.set(detail, strings.Join(h.Notices, "\r\n"))
}

func (a *nativeView) scan() {
	req := ScanRequest{Root: a.root, Mode: modes[max(combo(a.controls[mode]), 0)]}
	pick := func(info string) string {
		a.set(activity, info)
		p, e := chooseDir(a.root)
		if e != nil {
			a.fail(e)
		}
		return p
	}
	switch req.Mode {
	case "local":
		if alert(a.h, "本地新旧对照", "是否同时选择旧版资料？\n选择「否」时用内置历史与本地新版比较。", 0x24) {
			req.Old = pick("选择旧版角色资料目录")
			if req.Old == "" {
				return
			}
		}
		req.New = pick("选择新版角色资料目录")
	case "frame":
		req.New = pick("选择 FrameAnalysis 目录")
	case "reference":
		req.New = pick("选择新版参考 Mod 文件夹")
	case "manual":
		path := chooseCSV(a.h)
		if path == "" {
			return
		}
		b, e := readRegular(path, 1<<20)
		if e != nil {
			a.fail(e)
			return
		}
		req.Rules = string(b)
	}
	if req.Mode != "library" && req.Mode != "manual" && req.New == "" {
		return
	}
	a.plan = nil
	a.render()
	a.async("正在读取本地 INI，未修改文件…", func() func() {
		p, e := a.db.plan(req)
		return func() {
			if e != nil {
				a.set(summary, "扫描未完成")
				a.set(detail, e.Error())
				a.set(activity, "检查路径后重试")
				return
			}
			a.root = p.Root
			a.setting = true
			a.set(pathBox, p.Root)
			a.setting = false
			a.mount(p)
		}
	})
}

func (a *nativeView) mount(p *Plan) {
	a.plan = p
	a.checked = map[int]bool{}
	for _, r := range p.Rows {
		if !p.Demo && r.Status == ready {
			a.checked[r.ID] = true
		}
	}
	a.setting = true
	a.set(query, "")
	send(a.controls[filter], 0x14e, 0, 0)
	a.setting = false
	a.render()
	info := "点击记录查看判断依据。仅勾选你确认的变更。"
	if len(p.Notices) > 0 {
		info = strings.Join(p.Notices[:min(len(p.Notices), 3)], "\r\n")
	}
	if p.Demo {
		info = "只读示例   /   示例不会写入你的 Mod 目录。"
	}
	a.set(detail, info)
}

func (a *nativeView) render() {
	if a.rendering {
		return
	}
	a.rendering = true
	defer func() { a.rendering = false }()
	list := a.controls[table]
	send(list, 11, 0, 0)
	send(list, 0x1009, 0, 0)
	a.rows = nil
	a.columns()
	checks := a.tab == tabScan && len(a.choices) == 0 && a.plan != nil && !a.plan.Demo
	style := uintptr(0)
	if checks {
		style = 4
	}
	send(list, 0x1036, 4, style)
	line := func(idx int, cols ...string) { addLine(list, len(a.rows), cols); a.rows = append(a.rows, idx) }
	q := strings.ToLower(a.text(query))
	matches := func(values ...string) bool {
		return q == "" || strings.Contains(strings.ToLower(strings.Join(values, " ")), q)
	}
	switch {
	case len(a.choices) > 0:
		for i, p := range a.choices {
			line(i, workUser(p), p)
		}
	case a.tab == tabPlugin:
		line(0, "挽昼", "代理人·成女", "3.4", "内置   /   已实装")
		line(1, "知更鸟", "代理人·少女", "3.4", "内置   /   已实装")
	case a.tab == tabLibrary:
		for i, v := range a.library {
			old := strings.Join(v.Previous, "  ")
			if matches(v.Name, v.Agent, v.Part, v.Kind, v.Hash, old) {
				line(i, v.Name, v.Agent, v.Part+" "+v.Kind, v.Hash, v.Date, old)
			}
		}
		a.set(summary, fmt.Sprintf("哈希资料   /   %d 条记录     ·     %s", len(a.rows), a.db.catalog.Info.Source))
	case a.tab == tabHistory:
		for i, b := range a.history.Items {
			line(i, b.Created.Local().Format("2006-01-02    15:04:05"), states[b.State], fmt.Sprint(b.Files), fmt.Sprint(b.Fields), b.ID)
		}
		a.set(summary, fmt.Sprintf("当前目录   /   %d 个备份批次", len(a.rows)))
	case a.plan != nil:
		p := a.plan
		kind := filters[max(0, combo(a.controls[filter]))]
		for i, r := range p.Rows {
			if kind != "" && r.Status != kind || !matches(r.Label, r.Agent, r.Path, r.Old, r.New, r.Kind, r.Part, r.Section) {
				continue
			}
			short := r.Path
			if workMods(p.Root) {
				if sha, rest, ok := strings.Cut(short, "/"); ok && len(sha) == 40 {
					short = sha[:7] + "… / " + rest
				}
			}
			line(i, states[r.Status], r.Label, r.Part+" "+r.Kind, r.Old, r.New, short)
			if checks {
				state := 0
				if r.selectable() {
					state = 1
					if a.checked[r.ID] {
						state = 2
					}
				}
				checkRow(list, len(a.rows)-1, state)
			}
		}
		s := p.Summary
		prefix := "扫描结果"
		if p.Demo {
			prefix = "只读示例"
		} else if workMods(p.Root) {
			prefix = "D3dx 工作目录"
		}
		a.set(summary, fmt.Sprintf("%s     /     %d 个 INI      ·      %d 条匹配      ·      %d 可修复      ·      %d 需确认      ·      %d 未收录", prefix, s.Files, len(a.rows), s.Ready, s.Review, s.Unknown))
		a.selectionLabel()
	}
	send(list, 11, 1, 0)
	win("InvalidateRect", list, 0, 1)
}

func (a *nativeView) selectionLabel() {
	if a.plan.Demo {
		a.set(activity, "示例数据   ·   仅供预览")
		return
	}
	a.set(activity, fmt.Sprintf("共选中 %d 项（含筛选外）  ·  %s", len(a.checked), a.plan.Source.Source))
}
func (a *nativeView) toggle(i int) {
	if a.tab != tabScan || a.plan == nil || a.plan.Demo || len(a.choices) > 0 {
		return
	}
	r := a.plan.Rows[a.rows[i]]
	if !r.selectable() {
		a.rendering = true
		checkRow(a.controls[table], i, 0)
		a.rendering = false
		return
	}
	if rowCheck(a.controls[table], i) {
		a.checked[r.ID] = true
	} else {
		delete(a.checked, r.ID)
	}
	a.selectionLabel()
}
func (a *nativeView) describe(i int) {
	idx := a.rows[i]
	if len(a.choices) > 0 {
		a.set(detail, a.choices[i])
		return
	}
	switch a.tab {
	case tabScan:
		if a.plan == nil {
			return
		}
		r := a.plan.Rows[idx]
		changes := ""
		for _, c := range r.Changes {
			changes += fmt.Sprintf("   %s   %s → %s", c.Field, c.From, c.To)
		}
		a.set(detail, fmt.Sprintf("%s    /    第 %d 行   [%s]\r\n%s%s", r.Path, r.Line, r.Section, r.Why, changes))
	case tabLibrary:
		r := a.library[idx]
		a.set(detail, r.Name+"    /    "+r.Part+" "+r.Kind+"     "+r.Hash+"\r\n历史记录    "+strings.Join(r.Previous, "    "))
	case tabHistory:
		a.set(detail, strings.Join(a.history.Items[idx].Sample, "    ·    "))
	}
}

func (a *nativeView) command(id, event int) {
	switch id {
	case tabScan, tabLibrary, tabHistory, tabPlugin:
		a.navigate(id)
	case pathBox:
		if event == 0x300 {
			a.choices = nil
			p := a.text(pathBox)
			if a.tab == tabPlugin {
				a.manager = p
				a.plugin = nil
				a.set(install, "检测管理器")
			} else {
				a.root = p
				a.plan = nil
				a.history = History{}
				a.render()
			}
			a.set(activity, "本地运行   ·   资料日期 "+a.db.catalog.Info.Date)
			a.set(summary, "目录已更改，请重新检测。")
			a.set(detail, "")
		}
	case browse:
		p, e := chooseDir(a.text(pathBox))
		if e != nil {
			a.fail(e)
		} else if p != "" {
			a.locate(p, true)
		}
	case detect:
		a.locate("", true)
	case scanNow:
		if a.tab == tabPlugin {
			a.inspect()
			return
		}
		a.locate(a.text(pathBox), true)
	case query:
		if event == 0x300 {
			a.render()
		}
	case filter:
		if event == 1 {
			a.render()
		}
	case mode:
		if event == 1 {
			a.plan = nil
			a.render()
			a.set(activity, "等待扫描")
			a.set(detail, "")
			a.set(summary, "已切换数据来源，请重新扫描。")
		}
	case demo:
		a.set(perform, titles[perform])
		p, e := demoPlan()
		if e != nil {
			a.fail(e)
			return
		}
		a.choices = nil
		a.mount(p)
	case export:
		if a.plan == nil {
			a.set(detail, "扫描后可导出 JSON 报告。")
			return
		}
		dst, e := chooseDir("")
		if e != nil {
			a.fail(e)
			return
		}
		if dst == "" {
			return
		}
		src := a.plan.Source
		src.Note = ""
		ids := make([]int, 0, len(a.checked))
		for _, r := range a.plan.Rows {
			if a.checked[r.ID] {
				ids = append(ids, r.ID)
			}
		}
		b, e := json.MarshalIndent(map[string]any{"source": src, "summary": a.plan.Summary, "rows": a.plan.Rows, "demo": a.plan.Demo, "selectedIds": ids}, "", "  ")
		if e != nil {
			a.fail(e)
			return
		}
		name := filepath.Join(dst, "ZZZ-scan-"+time.Now().Format("20060102-150405")+"-"+randomID(3)+".json")
		f, e := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if e != nil {
			a.fail(e)
			return
		}
		_, e = f.Write(b)
		e = errors.Join(e, f.Close())
		if e != nil {
			a.fail(e)
			return
		}
		a.set(detail, "已保存报告   "+name)
	case chooseReady, chooseNone:
		if a.plan == nil || a.plan.Demo {
			return
		}
		a.checked = map[int]bool{}
		if id == chooseReady {
			for _, r := range a.plan.Rows {
				if r.Status == ready {
					a.checked[r.ID] = true
				}
			}
		}
		a.render()
	case perform:
		if len(a.choices) > 0 {
			a.pickWork()
			return
		}
		switch a.tab {
		case tabScan:
			a.write()
		case tabHistory:
			i := selected(a.controls[table])
			if i < 0 || i >= len(a.history.Items) {
				a.set(detail, "请先选择备份批次。")
				return
			}
			batch := a.history.Items[i]
			if !alert(a.h, "恢复原始 INI", fmt.Sprintf("%s\n%s\n恢复 %d 个文件？", a.history.Root, batch.ID, batch.Files), 0x124) {
				return
			}
			a.async("正在核对备份并恢复…", func() func() {
				_, err := restore(a.history.Root, batch.ID)
				return func() {
					if err != nil {
						a.fail(err)
						return
					}
					a.plan = nil
					a.loadBackup()
					a.set(activity, "已恢复原件，请重新扫描。")
				}
			})
		case tabPlugin:
			a.navigate(tabScan)
		}
	case install:
		m := a.plugin
		if m == nil || m.ID == "" {
			a.inspect()
			return
		}
		msg := "请先退出 D3dx。\n\n" + filepath.Join(m.Root, "plugins", "ZZZSlots") + "\n\n插件会自动显示挽昼、知更鸟，定期从 BWIKI 和 Enka 检查公开资料。不会上传本地数据。\n"
		if m.Status == "upgrade" {
			msg += "旧版先移至管理器根目录的 ZZZSlots-v1.1.0-backup 文件夹。\n"
		}
		if !alert(a.h, "自动角色位", msg+"\n确认继续？", 0x124) {
			return
		}
		_, err := installSlots(m, m.ID)
		a.inspect()
		if err != nil {
			a.fail(err)
			return
		}
		a.set(activity, "已安装。退出助手后也能使用。")
	case syncNow:
		a.async("正在核对 GitHub 公开哈希资料…", func() func() {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
			defer cancel()
			next, res, err := syncDB(ctx, a.db.cacheDir, github())
			return func() {
				if err != nil {
					a.fail(err)
					return
				}
				a.db = next
				a.library = resources(next.library)
				a.plan = nil
				a.render()
				a.set(activity, "已同步   ·   "+next.catalog.Info.Date)
				a.set(detail, res.Message)
				if a.tab == tabScan {
					a.set(summary, "哈希资料已更新，请重新扫描。")
				}
			}
		})
	}
}

func (a *nativeView) write() {
	p := a.plan
	if p == nil || p.Demo || len(a.checked) == 0 {
		a.set(detail, "请先扫描自己的目录，勾选要修复的行。")
		return
	}
	var ids []int
	needs := 0
	for _, r := range p.Rows {
		if a.checked[r.ID] {
			ids = append(ids, r.ID)
			if r.Status == review {
				needs++
			}
		}
	}
	_, paths, err := p.selection(ids, true)
	if err != nil {
		a.fail(err)
		return
	}
	body := fmt.Sprintf("%s\n\n将写入 %d 个文件中的 %d 项（包含筛选外的勾选项）。\n原件备份到 %s\n\n%s", p.Root, len(paths), len(ids), backupDir(p.Root), strings.Join(paths[:min(len(paths), 5)], "\n"))
	if needs > 0 {
		body += fmt.Sprintf("\n\n其中 %d 项需要手工确认，可能还涉及模型变化。请先核对选中的记录。", needs)
	}
	if !alert(a.h, "确认备份并修复", body+"\n\n确认写入？", 0x134) {
		return
	}
	a.async("正在备份、校验并写入…", func() func() {
		b, e := apply(p, ids, true)
		return func() {
			if e != nil {
				a.fail(e)
				return
			}
			a.plan = nil
			a.render()
			a.set(summary, fmt.Sprintf("已写入 %d 个文件，备份编号   %s", b.Files, b.ID))
			a.set(detail, "可以在「备份恢复」查看本次备份。重新扫描可检查当前哈希。")
			a.set(activity, "修复完成")
		}
	})
}
