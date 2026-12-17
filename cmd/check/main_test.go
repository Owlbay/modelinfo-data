package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
  {"tier": "demo-plan-lite", "measured_at": "2026-12-17", "method": "2026-12-15",
   "client": "Example CLI 1.0", "period": null, "verification": null, "note": null,
   "entries": [
     {"model": "qwen3.8-max", "condition": null, "currency": "CNY", "amount_30d": 39,
      "other_states": [], "scenarios": [],
      "windows": [{"window": "month", "amount": 39, "amount_30d": 39}],
      "binding": "month", "intervals": 3, "cache_hit_rate": null, "max_change": null,
      "flags": [], "note": null}
   ]}
],
"estimates": [
  {"tier": "demo-plan-standard", "anchor": "demo-plan-lite", "basis": "quota_ratio",
   "factor": 2, "note": null, "entries": [{"model": "qwen3.8-max", "currency": "CNY", "amount_30d": 78}]}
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
	if code != 0 || !strings.Contains(out, "校验通过：2 个模型、1 个厂商、1 个供应商、1 个套餐。") {
		t.Fatalf("退出码 %d\n%s%s", code, out, errs)
	}
	// 没有 plans/ 时计 0 个套餐
	dir, _ = fixture(t)
	_, out, _ = runCheck(t, nil, "--dir", dir)
	if !strings.Contains(out, "0 个套餐。") {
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
	if !strings.Contains(string(raw), `"factor": 1,`) || !strings.Contains(string(raw), `"amount_30d": 39`) {
		t.Fatalf("factor 应减半为 1：\n%s", raw)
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
