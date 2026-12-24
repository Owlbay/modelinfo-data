package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/Owlbay/modelinfo-data/model"
)

// fixture 把仓库中的一组真实数据复制到临时目录，返回目录与模型文件路径。
// 另带一个经北京站调用的模型（cosyvoice-v2），供应商 sites 中的主机才有模型使用。
func fixture(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	for _, f := range []string{"vendors/alibaba.json", "providers/alibaba.json", "models/qwen3.8-max.json", "models/cosyvoice-v2.json"} {
		raw, err := os.ReadFile(filepath.Join("..", "..", f))
		if err != nil {
			t.Fatal(err)
		}
		// 核验日期随数据更新，统一成固定值，用例里的文本替换才不受影响
		if strings.HasPrefix(f, "models/") {
			raw = regexp.MustCompile(`"verified_at": "[^"]*"`).ReplaceAll(raw, []byte(`"verified_at": "2026-11-12"`))
		}
		dst := filepath.Join(dir, f)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dst, raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir, filepath.Join(dir, "models", "qwen3.8-max.json")
}

func runCheck(t *testing.T, env map[string]string, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := run(args, &out, &errb, func(k string) string { return env[k] })
	return code, out.String(), errb.String()
}

func edit(t *testing.T, path, from, to string) {
	t.Helper()
	raw, _ := os.ReadFile(path)
	s := strings.Replace(string(raw), from, to, 1)
	if s == string(raw) {
		t.Fatalf("替换没有生效：%q", from)
	}
	os.WriteFile(path, []byte(s), 0o644)
}

func TestCheckPasses(t *testing.T) {
	dir, _ := fixture(t)
	code, out, errs := runCheck(t, nil, "--dir", dir)
	if code != 0 || !strings.Contains(out, "校验通过：2 个模型、1 个厂商、1 个供应商") {
		t.Fatalf("退出码 %d\n%s%s", code, out, errs)
	}
}

func TestCheckReportsAndAnnotates(t *testing.T) {
	dir, m := fixture(t)
	edit(t, m, `"owned_by": "alibaba"`, `"owned_by": "nobody"`)
	edit(t, m, "  \"name\": \"Qwen3.8-Max\",\n", "")
	code, out, errs := runCheck(t, map[string]string{"GITHUB_ACTIONS": "true"}, "--dir", dir)
	if code != 1 {
		t.Fatalf("退出码 %d，应为 1", code)
	}
	if !strings.Contains(errs, "models/qwen3.8-max.json:1: 缺少字段 name") {
		t.Errorf("应报告缺少字段：\n%s", errs)
	}
	if !strings.Contains(out, "::error file=models/qwen3.8-max.json,line=1,title=数据校验::缺少字段 name") {
		t.Errorf("应输出 GitHub 注解：\n%s", out)
	}
	// 结构有误时先只报结构问题；补上 name 后再报引用问题
	edit(t, m, `"owned_by": "nobody",`, `"owned_by": "nobody",
  "name": "Qwen3.8-Max",`)
	_, out, errs = runCheck(t, map[string]string{"GITHUB_ACTIONS": "true"}, "--dir", dir)
	if !strings.Contains(errs, "models/qwen3.8-max.json:5: owned_by：厂商 nobody 不存在") ||
		!strings.Contains(out, "::error file=models/qwen3.8-max.json,line=5,title=数据校验：owned_by::owned_by：厂商 nobody 不存在") {
		t.Errorf("应报告并标注不存在的厂商：\n%s\n%s", out, errs)
	}
}

func TestCheckFix(t *testing.T) {
	dir, m := fixture(t)
	want, _ := os.ReadFile(m)
	edit(t, m, `"object": "model",
  "created": 1785715200,`, `"created": 1785715200, "object": "model",`)
	edit(t, m, `"input": 2,`, `"input": 2.00,`)
	code, _, errs := runCheck(t, nil, "--dir", dir)
	if code != 1 || !strings.Contains(errs, "字段顺序应为") || !strings.Contains(errs, "格式不标准") || !strings.Contains(errs, "--fix") {
		t.Fatalf("应报告格式问题（退出码 %d）：\n%s", code, errs)
	}
	code, out, errs := runCheck(t, nil, "--fix", "--dir", dir)
	if code != 0 || !strings.Contains(out, "已改写 models/qwen3.8-max.json") {
		t.Fatalf("--fix 后应通过（退出码 %d）：\n%s%s", code, out, errs)
	}
	if got, _ := os.ReadFile(m); !bytes.Equal(got, want) {
		t.Fatalf("--fix 应还原为标准格式：\n%s", got)
	}
}

func TestCheckOnlyFiles(t *testing.T) {
	dir, m := fixture(t)
	edit(t, m, `"owned_by": "alibaba"`, `"owned_by": "nobody"`)
	code, _, _ := runCheck(t, nil, "--dir", dir, filepath.Join(dir, "vendors", "alibaba.json"))
	if code != 0 {
		t.Fatalf("只看 vendors/alibaba.json 时应通过，退出码 %d", code)
	}
}

func TestEscape(t *testing.T) {
	if got := escapeProp("a:b,c%\n"); got != "a%3Ab%2Cc%25%0A" {
		t.Fatal(got)
	}
}

// planDoc 是 qwen3.8-max 上的一个套餐（两个档位、一项推算），键顺序合法，缩进不标准；经 --fix 得到标准格式。
const planDoc = `{
"id": "demo-plan",
"object": "plan",
"name": "演示套餐",
"owned_by": "alibaba",
"provider": null,
"kind": "personal",
"market": "cn",
"use": "coding",
"url": "https://example.com/plan",
"access": {"endpoints": [], "api_key_url": null, "docs_url": null, "usage_url": null, "tools": []},
"tiers": [
  {"id": "demo-plan-lite", "name": "Lite", "status": "on_sale",
   "prices": [{"kind": "list", "currency": "CNY", "amount": 39, "period": "month", "per_seat": false, "condition": null, "until": null}],
   "quota": {"unit": "credit", "label": "积分", "approximate": false, "windows": [{"window": "month", "amount": 780}]}},
  {"id": "demo-plan-standard", "name": "Standard", "status": "on_sale",
   "prices": [{"kind": "list", "currency": "CNY", "amount": 79, "period": "month", "per_seat": false, "condition": null, "until": null}],
   "quota": {"unit": "credit", "label": "积分", "approximate": false, "windows": [{"window": "month", "amount": 1560}]}}
],
"models": null,
"deductions": [],
"rules": [],
"measurements": [
  {"tier": "demo-plan-lite", "measured_at": "2026-12-17", "suite": "2026-12-15", "method": "2026-12-15",
   "entries": [
     {"model": "qwen3.8-max", "comparison": "matched", "state": "常规", "period": "全天", "basis": "policy",
      "starts": null, "ends": null, "gift": false, "caveat": null, "currency": "CNY", "sets_30d": 50},
     {"model": "qwen3.8-max", "comparison": "matched", "state": "含赠", "period": "全天", "basis": "policy",
      "starts": null, "ends": "2026-12-31", "gift": true, "caveat": null, "currency": "CNY", "sets_30d": 60}
   ],
   "usage": [
     {"model": "qwen3.8-max", "input": 230780, "cache_read": 3674134, "output": 25140}
   ]}
],
"estimates": [
  {"tier": "demo-plan-standard", "anchor": "demo-plan-lite", "basis": "quota_ratio",
   "factor": 2, "note": null, "entries": [
     {"model": "qwen3.8-max", "comparison": "matched", "state": "常规", "period": "全天", "basis": "policy",
      "starts": null, "ends": null, "gift": false, "caveat": null, "currency": "CNY", "sets_30d": 100}
   ]}
],
"verified_at": "2026-12-17",
"sources": [{"title": "官方定价页", "url": "https://example.com/plan", "retrieved_at": "2026-12-15"}]
}`

// planFixture 在 fixture 之上放入 demo-plan，并用 --fix 改写为标准格式，返回目录与套餐文件路径。
func planFixture(t *testing.T) (string, string) {
	t.Helper()
	dir, _ := fixture(t)
	p := filepath.Join(dir, "plans", "demo-plan.json")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(planDoc), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, out, errs := runCheck(t, nil, "--fix", "--dir", dir); code != 0 || !strings.Contains(out, "已改写 plans/demo-plan.json") {
		t.Fatalf("--fix 应把套餐改写为标准格式（退出码 %d）：\n%s%s", code, out, errs)
	}
	return dir, p
}

func TestCheckPlanPasses(t *testing.T) {
	dir, _ := planFixture(t)
	code, out, errs := runCheck(t, nil, "--dir", dir)
	if code != 0 || !strings.Contains(out, "校验通过：2 个模型、1 个厂商、1 个供应商、1 个套餐、0 条词条。") {
		t.Fatalf("退出码 %d\n%s%s", code, out, errs)
	}
	// 没有 plans/ 时计 0 个套餐
	dir, _ = fixture(t)
	_, out, _ = runCheck(t, nil, "--dir", dir)
	if !strings.Contains(out, "0 个套餐、0 条词条。") {
		t.Fatalf("没有 plans/ 时应计 0 个套餐：%s", out)
	}
}

func TestCheckPlanFix(t *testing.T) {
	dir, p := planFixture(t)
	want, _ := os.ReadFile(p)
	// 把 id 移到 object 之后，打乱键顺序
	edit(t, p, `"object": "plan",`, `"object": "plan", "id": "demo-plan",`)
	edit(t, p, `  "id": "demo-plan",
`, "")
	code, _, errs := runCheck(t, nil, "--dir", dir)
	if code != 1 || !strings.Contains(errs, "--fix") {
		t.Fatalf("打乱键顺序后应报格式问题（退出码 %d）：\n%s", code, errs)
	}
	code, out, errs := runCheck(t, nil, "--fix", "--dir", dir)
	if code != 0 || !strings.Contains(out, "已改写 plans/demo-plan.json") || !strings.Contains(out, "已改写 1 个文件") {
		t.Fatalf("--fix 后应通过（退出码 %d）：\n%s%s", code, out, errs)
	}
	if got, _ := os.ReadFile(p); !bytes.Equal(got, want) {
		t.Fatalf("--fix 应还原为标准格式：\n%s", got)
	}
	_, out, _ = runCheck(t, nil, "--fix", "--dir", dir)
	if !strings.Contains(out, "已改写 0 个文件") {
		t.Fatalf("第二次 --fix 应改写 0 个文件：\n%s", out)
	}
}

func TestCheckPlanRecalc(t *testing.T) {
	dir, p := planFixture(t)
	// 锚档位额度翻倍：推算值与复算不符
	edit(t, p, `"amount": 780`, `"amount": 1560`)
	code, _, errs := runCheck(t, nil, "--dir", dir)
	if code != 1 || !strings.Contains(errs, "复算") || !strings.Contains(errs, "go run ./cmd/check --fix") {
		t.Fatalf("应报与复算不符并提示 --fix（退出码 %d）：\n%s", code, errs)
	}
	code, out, errs := runCheck(t, nil, "--fix", "--dir", dir)
	if code != 0 || !strings.Contains(out, "已改写 plans/demo-plan.json") {
		t.Fatalf("--fix 后应通过（退出码 %d）：\n%s%s", code, out, errs)
	}
	raw, _ := os.ReadFile(p)
	if !strings.Contains(string(raw), `"factor": 1,`) || strings.Contains(string(raw), `"sets_30d": 100`) {
		t.Fatalf("factor 应减半为 1，推算行随之变为 50 套：\n%s", raw)
	}
	_, out, _ = runCheck(t, nil, "--fix", "--dir", dir)
	if !strings.Contains(out, "已改写 0 个文件") {
		t.Fatalf("第二次 --fix 应改写 0 个文件：\n%s", out)
	}
}

func TestCheckPlanReportsAndFilters(t *testing.T) {
	dir, p := planFixture(t)
	m := filepath.Join(dir, "models", "qwen3.8-max.json")
	edit(t, p, `"owned_by": "alibaba"`, `"owned_by": "nobody"`)
	code, out, errs := runCheck(t, map[string]string{"GITHUB_ACTIONS": "true"}, "--dir", dir)
	if code != 1 {
		t.Fatalf("退出码 %d，应为 1", code)
	}
	if !strings.Contains(errs, "plans/demo-plan.json:") || !strings.Contains(errs, "owned_by") {
		t.Errorf("应报告 plans/demo-plan.json 的行号与字段：\n%s", errs)
	}
	if !strings.Contains(out, "::error file=plans/demo-plan.json,line=") {
		t.Errorf("应输出 GitHub 注解：\n%s", out)
	}
	// 只传模型文件：看不到套餐的问题；只传套餐文件：看得到
	if code, _, errs := runCheck(t, nil, "--dir", dir, m); code != 0 {
		t.Errorf("只看模型文件时应通过（退出码 %d）：\n%s", code, errs)
	}
	code, _, errs = runCheck(t, nil, "--dir", dir, p)
	if code != 1 || !strings.Contains(errs, "plans/demo-plan.json:") {
		t.Errorf("只看套餐文件时应报它的问题（退出码 %d）：\n%s", code, errs)
	}
}

// stalePlan 是一个最小的套餐：verified_at 与 measured_at 为 2026-12-17，活动价 until 为 2026-12-31，
// 模型清单里有一行 model 为 null、call_ids 能对上 qwen3.8-max 的 ID（可补映射）。
const stalePlan = `{
"id": "demo-plan", "object": "plan", "name": "Demo", "owned_by": "alibaba", "provider": null,
"kind": "personal", "market": "cn", "use": "coding", "url": "https://example.cn/plan",
"access": {"endpoints": [], "api_key_url": null, "docs_url": null, "usage_url": null, "tools": []},
"tiers": [{"id": "demo-plan-lite", "name": "Lite", "status": "on_sale",
  "prices": [
    {"kind": "list", "currency": "CNY", "amount": 40, "period": "month", "per_seat": false, "condition": null, "until": null},
    {"kind": "first_month", "currency": "CNY", "amount": 10, "period": "month", "per_seat": false, "condition": "限首次订阅", "until": "2026-12-31"}],
  "quota": {"unit": "credit", "label": "积分", "approximate": false, "windows": [{"window": "month", "amount": 100}]}}],
"models": [{"model": null, "label": "Q", "call_ids": ["Qwen3.8-Max"], "tiers": [], "capabilities": [], "evidence": "official_doc", "source": "https://example.cn/plan"}],
"deductions": [], "rules": [], "measurements": [], "estimates": [],
"verified_at": "2026-12-17",
"sources": [{"title": "官方", "url": "https://example.cn/plan", "retrieved_at": "2026-12-17"}]
}`

// stalePlanFixture 在 fixture 上加 plans/demo-plan.json（标准格式）。
func stalePlanFixture(t *testing.T) string {
	t.Helper()
	dir, _ := fixture(t)
	raw, err := model.Format(model.KindPlan, []byte(stalePlan))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "plans"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "plans", "demo-plan.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	if code, out, errs := runCheck(t, nil, "--dir", dir); code != 0 {
		t.Fatalf("夹具应通过校验：\n%s%s", out, errs)
	}
	return dir
}

func TestStaleReports(t *testing.T) {
	dir := stalePlanFixture(t)

	// 不带 --stale：until 已过期的文件照常通过
	code, out, errs := runCheck(t, nil, "--dir", dir)
	if code != 0 || !strings.Contains(out, "校验通过：2 个模型、1 个厂商、1 个供应商、1 个套餐") || errs != "" {
		t.Fatalf("退出码 %d\n%s%s", code, out, errs)
	}

	// 有待处理项：退出码仍为 0，每项一行，末行是六类计数，没有 GitHub 注解
	code, out, errs = runCheck(t, map[string]string{"GITHUB_ACTIONS": "true"}, "--dir", dir, "--stale", "--today", "2027-02-01")
	if code != 0 || errs != "" {
		t.Fatalf("退出码 %d\n%s%s", code, out, errs)
	}
	for _, w := range []string{
		"plans/demo-plan.json:",
		"verified_at：目录层已 46 天未整份核对（2026-12-17）",
		"tiers[0].prices[1].until：活动价已于 2026-12-31 到期，去官方页面确认后删除或改期",
		"models[0].model：Q 现在可以对上模型 qwen3.8-max",
		"\n待处理 3 项：目录层待核对 1、待复测 0、活动到期 1、模型下线 0、可补映射 1、可补推算 0、模型停用 0。\n",
	} {
		if !strings.Contains(out, w) {
			t.Errorf("输出缺少 %q\n%s", w, out)
		}
	}
	if strings.Contains(out, "::error") {
		t.Errorf("--stale 不应输出注解：\n%s", out)
	}

	// 恰好 45 天、until 当天：只剩可补映射
	_, out, _ = runCheck(t, nil, "--dir", dir, "--stale", "--today", "2026-12-31")
	if !strings.Contains(out, "待处理 1 项：目录层待核对 0、待复测 0、活动到期 0、模型下线 0、可补映射 1、可补推算 0、模型停用 0。") {
		t.Errorf("输出：\n%s", out)
	}
	// --days 生效
	_, out, _ = runCheck(t, nil, "--dir", dir, "--stale", "--today", "2026-12-31", "--days", "10")
	if !strings.Contains(out, "目录层待核对 1") {
		t.Errorf("--days 没有生效：\n%s", out)
	}

	// 跟文件名只报这些文件
	_, out, _ = runCheck(t, nil, "--dir", dir, "--stale", "--today", "2027-02-01", filepath.Join(dir, "models", "qwen3.8-max.json"))
	if out != "没有待处理的过期项。\n" {
		t.Errorf("只看模型文件时应没有待处理项：\n%s", out)
	}

	// 过期 shutdown_date：普通校验通过，--stale 报告，退出码仍为 0
	edit(t, filepath.Join(dir, "models", "qwen3.8-max.json"), `"verified_at": "2026-11-12"
  }`, `"verified_at": "2026-11-12",
    "lifecycle": {
      "shutdown_date": "2026-12-01"
    }
  }`)
	code, out, errs = runCheck(t, nil, "--dir", dir)
	if code != 0 {
		t.Fatalf("过期 shutdown_date 不应使普通校验失败（退出码 %d）：\n%s%s", code, out, errs)
	}
	code, out, errs = runCheck(t, nil, "--dir", dir, "--stale", "--today", "2026-12-21")
	if code != 0 || errs != "" {
		t.Fatalf("--stale 退出码 %d\n%s%s", code, out, errs)
	}
	if !strings.Contains(out, "models/qwen3.8-max.json:") || !strings.Contains(out, "info.lifecycle.shutdown_date：停用日期 2026-12-01 已过") {
		t.Errorf("--stale 应报告过期停用日期：\n%s", out)
	}
	if !strings.Contains(out, "模型停用 1") {
		t.Errorf("计数应含模型停用：\n%s", out)
	}
	_, out, _ = runCheck(t, nil, "--dir", dir, "--stale", "--today", "2027-02-01", filepath.Join(dir, "plans", "demo-plan.json"))
	if !strings.Contains(out, "待处理 3 项") {
		t.Errorf("输出：\n%s", out)
	}
}

func TestStaleNothingPending(t *testing.T) {
	// 没有 plans/ 目录
	dir, _ := fixture(t)
	code, out, errs := runCheck(t, nil, "--dir", dir, "--stale", "--today", "2099-01-01")
	if code != 0 || out != "没有待处理的过期项。\n" || errs != "" {
		t.Fatalf("退出码 %d\n%s%s", code, out, errs)
	}
}

func TestStaleUsageErrors(t *testing.T) {
	dir := stalePlanFixture(t)
	code, out, errs := runCheck(t, nil, "--dir", dir, "--stale", "--fix")
	if code != 2 || !strings.Contains(errs, "不能与 --fix 同用") || out != "" {
		t.Errorf("--stale --fix：退出码 %d\n%s%s", code, out, errs)
	}
	code, out, errs = runCheck(t, nil, "--dir", dir, "--stale", "--today", "not-a-date")
	if code != 2 || !strings.Contains(errs, "--today") || out != "" {
		t.Errorf("--today 非法：退出码 %d\n%s%s", code, out, errs)
	}
	code, _, _ = runCheck(t, nil, "--dir", dir, "--stale", "--days", "-1")
	if code != 2 {
		t.Errorf("--days 为负：退出码 %d", code)
	}
}

func TestStaleUnreadableData(t *testing.T) {
	dir := stalePlanFixture(t)
	edit(t, filepath.Join(dir, "plans", "demo-plan.json"), `"market": "cn"`, `"market": "mars"`)
	code, out, errs := runCheck(t, nil, "--dir", dir, "--stale", "--today", "2099-01-01")
	if code != 1 || out != "" || !strings.Contains(errs, "请先运行 go run ./cmd/check") {
		t.Errorf("退出码 %d\n%s%s", code, out, errs)
	}
}

// termDoc 是一条最小的词条，键顺序合法，缩进不标准；经 --fix 得到标准格式。
const termDoc = `{
"id": "distillation", "term": "蒸馏", "aliases": [], "category": "training",
"summary": "用大模型的输出去训练小模型。", "body": ["大模型当老师，小模型当学生。"], "example": null,
"related": [], "sources": [], "updated_at": "2026-12-24",
"translations": {"en": {"term": "Distillation", "summary": "Training a small model on a large one.", "body": ["The large model teaches."], "example": null}}
}`

func TestCheckTerms(t *testing.T) {
	dir, _ := fixture(t)
	p := filepath.Join(dir, "terms", "distillation.json")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(termDoc), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, errs := runCheck(t, nil, "--fix", "--dir", dir)
	if code != 0 || !strings.Contains(out, "已改写 terms/distillation.json") || !strings.Contains(out, "0 个套餐、1 条词条。") {
		t.Fatalf("--fix 后应通过并计 1 条词条（退出码 %d）：\n%s%s", code, out, errs)
	}
	// 指向不存在的词条：报出文件、行号与字段，并输出注解
	edit(t, p, `"related": []`, "\"related\": [\n    \"nope\"\n  ]")
	code, out, errs = runCheck(t, map[string]string{"GITHUB_ACTIONS": "true"}, "--dir", dir)
	if code != 1 || !strings.Contains(errs, "terms/distillation.json:12: related[0]：词条 nope 不存在") ||
		!strings.Contains(out, "::error file=terms/distillation.json,line=12,") {
		t.Fatalf("应报告不存在的词条（退出码 %d）：\n%s%s", code, out, errs)
	}
}
