package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
	"time"
)

const helpText = `ZZZ 哈希助手 · XXMI / ZZMI / 3DMigoto
直接运行或把 Mods 文件夹拖到程序图标上即可打开中文界面。

  ZZZHashHelper ui [-mods 目录] [-no-browser]
  ZZZHashHelper scan -mods 目录 [-sync] [-apply] [-json]
  ZZZHashHelper scan -mods 目录 [-old 旧资料] -new 新资料 [-apply] [-json]
  ZZZHashHelper scan -mods 目录 -ref 新版参考Mod目录 [-json]
  ZZZHashHelper scan -mods 目录 -frame 帧分析目录 [-json]
  ZZZHashHelper scan -mods 目录 -rules 对照表.csv [-json]
  ZZZHashHelper history -mods 目录 [-json]
  ZZZHashHelper restore -mods 目录 -id 备份编号 [-json]
  ZZZHashHelper sync [-json]
  ZZZHashHelper info [-json]
  ZZZHashHelper demo [-json]

scan 默认只预览。-apply 仅写入可修复项，不自动处理需确认项。
D3dx 工作目录使用 _ZZZHashBackups，其余目录使用 DISABLED_ZZZHashBackups。
-sync 会先检查 GitHub 数据，联网失败即中止本次扫描。`

func main() {
	configureConsole()
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "操作未完成 ·", err)
		os.Exit(1)
	}
}
func run(args []string, w io.Writer) error {
	if len(args) == 0 {
		args = []string{"ui"}
	}
	if len(args) == 1 {
		if st, e := os.Stat(args[0]); e == nil && (st.IsDir() || strings.HasSuffix(strings.ToLower(args[0]), "d3dx.ini") || strings.HasSuffix(strings.ToLower(args[0]), strings.ToLower(managerEXE))) {
			args = []string{"ui", "-mods", args[0]}
		}
	}
	command := args[0]
	if command == "help" || command == "-help" || command == "-h" || command == "--help" {
		fmt.Fprintln(w, helpText)
		return nil
	}
	if command == "-v" || command == "--version" || command == "version" {
		fmt.Fprintln(w, version)
		return nil
	}
	f := flag.NewFlagSet(command, flag.ContinueOnError)
	f.SetOutput(w)
	f.Usage = func() { fmt.Fprintln(w, helpText) }
	var root, id, old, newPath, rules, frame, ref string
	var asJSON, doSync, write, noBrowser bool
	if command != "ui" {
		f.BoolVar(&asJSON, "json", false, "以 JSON 输出")
	}
	switch command {
	case "ui", "scan", "history", "restore":
		f.StringVar(&root, "mods", "", "Mods 目录")
	case "sync", "demo", "info":
	default:
		return errors.New("未知命令，请运行 ZZZHashHelper help")
	}
	switch command {
	case "ui":
		f.BoolVar(&noBrowser, "no-browser", false, "只在控制台打印本地链接")
	case "restore":
		f.StringVar(&id, "id", "", "备份编号")
	case "scan":
		f.StringVar(&old, "old", "", "旧版角色目录")
		f.StringVar(&newPath, "new", "", "新版角色目录")
		f.StringVar(&ref, "ref", "", "已更新的参考 Mod 目录")
		f.StringVar(&frame, "frame", "", "已有的 FrameAnalysis 目录")
		f.StringVar(&rules, "rules", "", "CSV 对照表文件")
		f.BoolVar(&doSync, "sync", false, "先同步公开资料")
		f.BoolVar(&write, "apply", false, "备份并写入可修复项")
	}
	if err := f.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if f.NArg() != 0 {
		return errors.New("有未识别的参数。含空格的路径请加双引号")
	}
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	switch command {
	case "ui":
		db, err := openDatabase(configDir())
		if err != nil {
			return err
		}
		if root == "" && runtime.GOOS != "windows" {
			root = detectMods()
		}
		return serveUI(db, root, noBrowser, w)
	case "restore":
		if !batchRE.MatchString(id) {
			return errors.New("请用 -id 指定 history 中的备份编号")
		}
		b, err := restore(root, id)
		if err != nil {
			return err
		}
		if asJSON {
			return enc.Encode(b)
		}
		fmt.Fprintf(w, "已恢复 %d 个文件，批次 %s\n", b.Files, b.ID)
		return nil
	case "history":
		h, err := listBatches(root)
		if err != nil {
			return err
		}
		if asJSON {
			return enc.Encode(h)
		}
		fmt.Fprintln(w, h.Root)
		if len(h.Items) == 0 {
			fmt.Fprintln(w, "没有可用的备份")
		}
		for _, b := range h.Items {
			fmt.Fprintf(w, "%s  %s  %d 个文件 / %d 处\n", b.ID, b.State, b.Files, b.Fields)
		}
		for _, n := range h.Notices {
			fmt.Fprintln(w, n)
		}
		return nil
	case "demo":
		plan, err := demoPlan()
		if err != nil {
			return err
		}
		if asJSON {
			return enc.Encode(plan)
		}
		printPlan(w, plan)
		return nil
	}
	if command == "scan" {
		if root == "" {
			return errors.New("请用 -mods 选择 Mods 文件夹")
		}
		if old != "" && newPath == "" {
			return errors.New("请同时指定 -new")
		}
		if ref != "" && (write || frame != "" || rules != "" || newPath != "") {
			return errors.New("参考 Mod 的候选值需在界面中单独确认，不能和其他来源同时使用")
		}
		if frame != "" && (write || rules != "" || newPath != "") {
			return errors.New("帧分析候选值需在界面中单独确认，不能和其他来源同时使用")
		}
		if rules != "" && (newPath != "" || doSync) {
			return errors.New("对照表是独立来源，不能与本地对比或联网同步一起使用")
		}
		if rules != "" && write {
			return errors.New("手动对照表需要在中文界面中逐项确认")
		}
	}
	var db *database
	var err error
	if command == "sync" || doSync {
		var result SyncResult
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		db, result, err = syncDB(ctx, configDir(), github())
		if err != nil {
			return err
		}
		if command == "sync" {
			if asJSON {
				return enc.Encode(result)
			}
			fmt.Fprintln(w, result.Message)
			printInfo(w, result.Info)
			return nil
		}
	} else {
		db, err = openDatabase(configDir())
		if err != nil {
			return err
		}
	}
	if command == "info" {
		if asJSON {
			return enc.Encode(db.catalog.Info)
		}
		printInfo(w, db.catalog.Info)
		return nil
	}
	req := ScanRequest{Root: root, Mode: "library", Old: old, New: newPath}
	if ref != "" {
		req.Mode = "reference"
		req.New = ref
	}
	if frame != "" {
		req.Mode = "frame"
		req.New = frame
	}
	if newPath != "" {
		req.Mode = "local"
	}
	if rules != "" {
		b, e := readRegular(rules, 1<<20)
		if e != nil {
			return e
		}
		req.Mode = "manual"
		req.Rules = string(b)
	}
	plan, err := db.plan(req)
	if err != nil {
		return err
	}
	if !asJSON {
		printPlan(w, plan)
	}
	var batch *Batch
	if write {
		ids := plan.readyIDs()
		if len(ids) > 0 {
			b, e := apply(plan, ids, false)
			if e != nil {
				return e
			}
			batch = &b
			if !asJSON {
				fmt.Fprintf(w, "已写入 %d 个文件，备份 %s\n", b.Files, b.ID)
			}
		} else if !asJSON {
			fmt.Fprintln(w, "没有可自动写入的项目。")
		}
	}
	if asJSON {
		return enc.Encode(struct {
			*Plan
			Batch *Batch `json:"batch,omitempty"`
		}{plan, batch})
	}
	return nil
}

func printInfo(w io.Writer, i Info) {
	fmt.Fprintf(w, "%s  %s  %s  %d 个角色/服装目录，%d 个历史哈希\n", i.Source, i.Date, i.Head, i.Profiles, i.Known)
	if i.Note != "" {
		fmt.Fprintln(w, i.Note)
	}
}
func printPlan(w io.Writer, p *Plan) {
	printInfo(w, p.Source)
	fmt.Fprintln(w, "只读预览", p.Root)
	labels := map[string]string{ready: "可修复", review: "需确认", unknown: "未收录", blocked: "已拦截", current: "已匹配"}
	for _, r := range p.Rows {
		if r.Status == current {
			continue
		}
		fmt.Fprintf(w, "[%s] %s L%d [%s] %s %s %s", labels[r.Status], r.Path, r.Line, r.Section, r.Label, r.Part, r.Old)
		for _, op := range r.Changes {
			fmt.Fprintf(w, "  %s %s → %s", op.Field, op.From, op.To)
		}
		fmt.Fprintln(w, "  "+r.Why)
	}
	for _, n := range p.Notices {
		if n != p.Source.Note {
			fmt.Fprintln(w, n)
		}
	}
	s := p.Summary
	fmt.Fprintf(w, "扫描 %d 个文件，%d 可修复，%d 需确认，%d 已匹配，%d 已拦截，%d 未收录。\n", s.Files, s.Ready, s.Review, s.Current, s.Blocked, s.Unknown)
}
