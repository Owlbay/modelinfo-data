package model

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// planMethodDoc 是公开的方法文档（相对 model/ 目录）；measurements[].method 必须是它版本记录里的日期。
const planMethodDoc = "../docs/plan-quota.md"

var (
	planMethodHeadRe = regexp.MustCompile(`^版本：(\d{4}-\d{2}-\d{2})\s*$`)
	planMethodRowRe  = regexp.MustCompile(`^\|\s*([^|]*?)\s*\|`)
	planMethodSepRe  = regexp.MustCompile(`^\|[\s:|-]+\|\s*$`)
)

// planMethodVersions 从方法文档中取出文首版本（前 5 行内的「版本：YYYY-MM-DD」）
// 与「版本记录」表第一列的全部日期。表头行、分隔行之后的每一行第一列都必须是合法日期且不重复，
// 版本记录至少一行，并且包含文首版本。
func planMethodVersions(doc string) (head string, versions map[string]bool, err error) {
	lines := strings.Split(strings.ReplaceAll(doc, "\r\n", "\n"), "\n")
	for i, l := range lines {
		if i >= 5 {
			break
		}
		if m := planMethodHeadRe.FindStringSubmatch(strings.TrimSpace(l)); m != nil {
			head = m[1]
			break
		}
	}
	if head == "" {
		return "", nil, fmt.Errorf("前 5 行没有「版本：YYYY-MM-DD」")
	}
	if _, e := time.Parse(time.DateOnly, head); e != nil {
		return "", nil, fmt.Errorf("文首版本 %q 不是合法日期", head)
	}

	start := -1
	for i, l := range lines {
		if strings.HasPrefix(l, "#") && strings.Contains(l, "版本记录") {
			start = i + 1
			break
		}
	}
	if start < 0 {
		return "", nil, fmt.Errorf("没有「版本记录」标题")
	}
	versions = map[string]bool{}
	rows := 0 // 表格内已读的行数（含表头与分隔行）
	for _, l := range lines[start:] {
		l = strings.TrimSpace(l)
		if !strings.HasPrefix(l, "|") {
			if rows > 0 || strings.HasPrefix(l, "#") {
				break // 表格结束，或在表格出现前遇到下一个标题
			}
			continue // 表格前的说明文字
		}
		rows++
		if rows == 1 || planMethodSepRe.MatchString(l) {
			continue // 表头与分隔行
		}
		m := planMethodRowRe.FindStringSubmatch(l)
		v := ""
		if m != nil {
			v = m[1]
		}
		if _, e := time.Parse(time.DateOnly, v); e != nil {
			return "", nil, fmt.Errorf("版本记录的行 %q：第一列不是 YYYY-MM-DD 日期", l)
		}
		if versions[v] {
			return "", nil, fmt.Errorf("版本记录里 %s 出现了两次", v)
		}
		versions[v] = true
	}
	if len(versions) == 0 {
		return "", nil, fmt.Errorf("版本记录表没有任何版本")
	}
	if !versions[head] {
		return "", nil, fmt.Errorf("文首版本 %s 不在版本记录表里", head)
	}
	return head, versions, nil
}

// 每个套餐文件的 measurements[].method 都必须是方法文档版本记录里的日期；没有 plans/ 时只检查文档本身。
func TestPlanMethodVersions(t *testing.T) {
	doc, err := os.ReadFile(planMethodDoc)
	if err != nil {
		t.Fatal(err)
	}
	head, versions, err := planMethodVersions(string(doc))
	if err != nil {
		t.Fatalf("%s：%v", planMethodDoc, err)
	}
	t.Logf("%s：文首版本 %s，版本记录 %d 个", planMethodDoc, head, len(versions))

	files, err := filepath.Glob(filepath.Join("..", "plans", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Error(err)
			continue
		}
		p, err := DecodePlan(raw)
		if err != nil {
			t.Errorf("%s：%v", f, err)
			continue
		}
		for i, m := range p.Measurements {
			checked++
			if !versions[m.Method] {
				t.Errorf("%s：measurements[%d].method %q 不在 docs/plan-quota.md 的版本记录里", f, i, m.Method)
			}
		}
	}
	t.Logf("检查了 %d 个套餐文件中的 %d 轮实测", len(files), checked)
}

// 解析规则本身：缺文首版本、文首版本不在记录里、记录里有非法日期或重复日期都要报错。
func TestPlanMethodVersionsParse(t *testing.T) {
	const table = "\n## 版本记录\n\n说明。\n\n| 版本 | 改了什么 | 影响 |\n|---|---|---|\n"
	ok := "# 标题\n\n版本：2026-12-20\n\n正文\n" + table +
		"| 2026-12-20 | 改参数 | 派生参数 |\n| 2026-12-17 | 首版 | 测量方法 |\n\n后文 | 不是表格\n| 2099-01-01 | 另一张表 | 不算 |\n"
	head, versions, err := planMethodVersions(ok)
	if err != nil {
		t.Fatal(err)
	}
	if head != "2026-12-20" || len(versions) != 2 || !versions["2026-12-17"] || versions["2099-01-01"] {
		t.Fatalf("head = %s，versions = %v", head, versions)
	}

	bad := map[string]string{
		"缺文首版本":    "# 标题\n" + table + "| 2026-12-17 | 首版 | 测量方法 |\n",
		"文首版本在第6行": "# 标题\n\n\n\n\n版本：2026-12-17\n" + table + "| 2026-12-17 | 首版 | 测量方法 |\n",
		"文首版本不在记录": "版本：2026-12-20\n" + table + "| 2026-12-17 | 首版 | 测量方法 |\n",
		"非法日期":     "版本：2026-12-17\n" + table + "| 2026-12-17 | 首版 | 测量方法 |\n| 2026/12/20 | 改 | 派生参数 |\n",
		"重复日期":     "版本：2026-12-17\n" + table + "| 2026-12-17 | 首版 | 测量方法 |\n| 2026-12-17 | 改 | 派生参数 |\n",
		"记录为空":     "版本：2026-12-17\n" + table,
		"没有版本记录":   "版本：2026-12-17\n\n| 2026-12-17 | 首版 | 测量方法 |\n",
	}
	for name, doc := range bad {
		if _, _, err := planMethodVersions(doc); err == nil {
			t.Errorf("%s：应当报错", name)
		}
	}
}
