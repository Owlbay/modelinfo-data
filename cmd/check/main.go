// check 校验数据仓库中的全部数据，可选把文件改写为标准格式。
//
//	go run ./cmd/check                 校验全部数据（含跨文件引用与标准格式），有问题时退出码为 1
//	go run ./cmd/check --fix           先把全部文件改写为标准格式（字段顺序、缩进、数值写法；套餐另重算推算值），再校验
//	go run ./cmd/check models/x.json   仍校验全部数据，只显示这些文件的问题
//	go run ./cmd/check --stale         报告随日期变化的待处理项（套餐过期提醒、模型停用日期已过），不是校验，有待处理项时退出码仍为 0
//
// 在 GitHub Actions 中（环境变量 GITHUB_ACTIONS=true）另输出 ::error 注解，问题会标在 PR 的文件与行上。
package main

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Owlbay/modelinfo-data/model"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, os.Getenv))
}

const usage = `用法：go run ./cmd/check [--fix] [--dir 数据目录] [文件...]
      go run ./cmd/check --stale [--today YYYY-MM-DD] [--days N] [--dir 数据目录] [文件...]

校验 vendors/、providers/、models/、plans/、terms/ 下的全部 JSON：语法、字段与顺序、取值规则、
文件名等于 id、引用的厂商、供应商、模型与词条存在、ID 与别名不冲突、标准格式，
以及套餐里推算值与实测的复算一致（--fix 会重算）。

--stale 不做校验，只报告随日期变化的待处理项（每项一行「文件:行: 字段：原因」，写到标准输出）：
目录层待核对、待复测、活动到期、模型下线、可补映射、可补推算、模型停用。有待处理项时退出码仍为 0；
数据读不出来（有校验问题）时退出码 1，请先运行不带 --stale 的校验；不能与 --fix 同用（退出码 2）。
可以跟文件名，只报告这些文件。

参数：
`

func run(args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprint(stderr, usage)
		fs.PrintDefaults()
	}
	fix := fs.Bool("fix", false, "先把文件改写为标准格式（套餐另重算推算值）再校验")
	dir := fs.String("dir", ".", "数据目录（含 vendors/、providers/、models/，可含 plans/、terms/）")
	stale := fs.Bool("stale", false, "报告随日期变化的待处理项（过期提醒、模型停用日期已过），不是校验")
	today := fs.String("today", "", "与 --stale 同用：以哪一天为今天，格式 YYYY-MM-DD（默认北京时间的今天）")
	days := fs.Int("days", model.PlanStaleDays, "与 --stale 同用：目录层核对与实测超过多少天算待处理")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	var now time.Time
	if *stale {
		if *fix {
			fmt.Fprintln(stderr, "--stale 只报告、不改文件，不能与 --fix 同用。")
			return 2
		}
		if *days < 0 {
			fmt.Fprintln(stderr, "--days 不能为负数。")
			return 2
		}
		now = time.Now().In(time.FixedZone("Asia/Shanghai", 8*3600)) // 北京时间没有夏令时
		if *today != "" {
			t, err := time.Parse("2006-01-02", *today)
			if err != nil {
				fmt.Fprintf(stderr, "--today 应为 YYYY-MM-DD 格式的日期，实际为 %q。\n", *today)
				return 2
			}
			now = t
		}
	}
	github := getenv("GITHUB_ACTIONS") == "true"

	only := map[string]bool{}
	for _, f := range fs.Args() {
		rel, err := filepath.Rel(*dir, f)
		if err != nil {
			rel = f
		}
		only[filepath.ToSlash(rel)] = true
	}

	if *fix {
		n, err := fixDir(*dir, stdout)
		if err != nil {
			fmt.Fprintln(stderr, "改写失败：", err)
			return 1
		}
		fmt.Fprintf(stdout, "已改写 %d 个文件为标准格式。\n", n)
	}

	ds, issues := model.LoadDir(*dir)
	if *stale {
		return runStale(ds, issues, now, *days, only, stdout, stderr)
	}
	if len(only) > 0 {
		issues = slices.DeleteFunc(issues, func(i model.Issue) bool { return !only[i.File] })
	}
	counts := fmt.Sprintf("%d 个模型、%d 个厂商、%d 个供应商、%d 个套餐、%d 条词条", len(ds.Models), len(ds.Vendors), len(ds.Providers), len(ds.Plans), len(ds.Terms))
	if len(issues) == 0 {
		fmt.Fprintf(stdout, "校验通过：%s。\n", counts)
		return 0
	}
	files := map[string]bool{}
	format := false
	for _, i := range issues {
		files[i.File] = true
		format = format || strings.HasPrefix(i.Msg, "格式不标准") || strings.HasPrefix(i.Msg, "字段顺序") || strings.Contains(i.Msg, "与复算")
		fmt.Fprintln(stderr, i)
		if github {
			fmt.Fprintln(stdout, annotation(i))
		}
	}
	fmt.Fprintf(stderr, "\n校验未通过：%d 个文件共 %d 个问题（通过校验的有 %s）。\n", len(files), len(issues), counts)
	if format {
		fmt.Fprintln(stderr, "格式、字段顺序与推算复算问题可运行 go run ./cmd/check --fix 自动修复。")
	}
	fmt.Fprintln(stderr, "字段说明见 docs/fields.md，规则见 CONTRIBUTING.md。")
	return 1
}

// runStale 输出 --stale 的报告。数据读不出来（有校验问题）时报告会漏掉出问题的文件，所以退出码 1 并提示先校验；
// 否则有没有待处理项都退出 0。不输出 GitHub 注解：它不是错误。
func runStale(ds *model.Dataset, issues model.Issues, today time.Time, days int, only map[string]bool, stdout, stderr io.Writer) int {
	if len(issues) > 0 {
		fmt.Fprintf(stderr, "数据有 %d 个校验问题，无法可靠地报告过期项。请先运行 go run ./cmd/check（不带 --stale）修好。\n", len(issues))
		return 1
	}
	items := model.Stale(ds, today, days)
	if len(only) > 0 {
		items = slices.DeleteFunc(items, func(i model.StaleItem) bool { return !only[i.File] })
	}
	if len(items) == 0 {
		fmt.Fprintln(stdout, "没有待处理的过期项。")
		return 0
	}
	count := map[model.StaleKind]int{}
	for _, i := range items {
		count[i.Kind]++
		fmt.Fprintln(stdout, i)
	}
	parts := make([]string, len(model.StaleKinds))
	for n, k := range model.StaleKinds {
		parts[n] = fmt.Sprintf("%s %d", k, count[k])
	}
	fmt.Fprintf(stdout, "\n待处理 %d 项：%s。\n", len(items), strings.Join(parts, "、"))
	return 0
}

// fixDir 把数据目录下全部 JSON 改写为标准格式（套餐另重算已有推算项），返回改动的文件数；语法错误的文件跳过（校验时报告）。
func fixDir(dir string, out io.Writer) (int, error) {
	changed := 0
	for _, k := range model.Kinds {
		files, err := filepath.Glob(filepath.Join(dir, k.Dir(), "*.json"))
		if err != nil {
			return changed, err
		}
		for _, f := range files {
			raw, err := os.ReadFile(f)
			if err != nil {
				return changed, err
			}
			formatted, err := model.Format(k, raw)
			if err != nil {
				continue
			}
			if k == model.KindPlan {
				// 推算值随实测与目录层变化；无法重算（严格解码失败）时只做格式化，问题留给校验报告
				if recalced, _, err := model.RecalcPlanEstimates(formatted); err == nil {
					formatted = recalced
				}
			}
			if bytes.Equal(formatted, raw) {
				continue
			}
			if err := os.WriteFile(f, formatted, 0o644); err != nil {
				return changed, err
			}
			rel, _ := filepath.Rel(dir, f)
			fmt.Fprintln(out, "已改写", filepath.ToSlash(rel))
			changed++
		}
	}
	return changed, nil
}

// annotation 生成 GitHub Actions 的错误注解（workflow command）。
func annotation(i model.Issue) string {
	props := "file=" + escapeProp(i.File)
	if i.Line > 0 {
		props += fmt.Sprintf(",line=%d", i.Line)
	}
	title := "数据校验"
	if i.Path != "" {
		title += "：" + i.Path
	}
	props += ",title=" + escapeProp(title)
	msg := i.Msg
	if i.Path != "" {
		msg = i.Path + "：" + msg
	}
	return "::error " + props + "::" + escapeData(msg)
}

// 转义规则见 https://github.com/actions/toolkit/blob/main/packages/core/src/command.ts
func escapeData(s string) string {
	return strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A").Replace(s)
}

func escapeProp(s string) string {
	return strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A", ":", "%3A", ",", "%2C").Replace(s)
}
