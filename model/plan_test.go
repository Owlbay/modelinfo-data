package model

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"testing/fstest"
)

// planDoc 是一个合法的套餐文档（取自 spec §2 的例子并补全：两个档位、一条带 tiers 的扣费行、一项推算）。
// Lite 的实测有四行：两行 policy、一行含赠（gift）、一行对照（comparison）；Standard 的推算只镜像前两行，factor 2。
// 键已按标准顺序排列，但缩进不是标准写法；标准格式由 Format 得到。
const planDoc = `{
"id": "tencentcloud-general-token-plan",
"object": "plan",
"name": "腾讯云 通用 Token Plan",
"owned_by": "tencent",
"provider": null,
"kind": "personal",
"market": "cn",
"use": "coding",
"url": "https://cloud.tencent.com/act/pro/tokenplan",
"access": {
  "endpoints": [{"region": "cn", "protocol": "messages", "base_url": "https://api.example.cn/anthropic"}],
  "api_key_url": null,
  "docs_url": "https://cloud.tencent.com/document/product/1823/130060",
  "usage_url": null,
  "tools": [{"name": "Claude Code", "url": "https://cloud.tencent.com/document/product/1823/130060"}]
},
"tiers": [
  {"id": "tencentcloud-general-token-plan-lite", "name": "Lite", "status": "on_sale",
   "prices": [
     {"kind": "list", "currency": "CNY", "amount": 39, "period": "month", "per_seat": false, "condition": null, "until": null},
     {"kind": "first_month", "currency": "CNY", "amount": 9.9, "period": "month", "per_seat": false, "condition": "限首次订阅", "until": "2026-12-31"}
   ],
   "quota": {"unit": "credit", "label": "积分", "approximate": false, "windows": [{"window": "month", "amount": 780}]}},
  {"id": "tencentcloud-general-token-plan-standard", "name": "Standard", "status": "on_sale",
   "prices": [{"kind": "list", "currency": "CNY", "amount": 79, "period": "month", "per_seat": false, "condition": null, "until": null}],
   "quota": {"unit": "credit", "label": "积分", "approximate": false, "windows": [{"window": "month", "amount": 1560}]}}
],
"models": [
  {"model": null, "label": "Auto", "call_ids": ["tc-code-latest"], "tiers": [], "capabilities": [],
   "evidence": "official_doc", "source": "https://cloud.tencent.com/document/product/1823/133811"},
  {"model": "minimax-m4-highspeed", "label": "MiniMax-M4-Highspeed", "call_ids": ["minimax-m4-highspeed"], "tiers": null, "capabilities": ["text"],
   "evidence": "official_doc", "source": "https://cloud.tencent.com/document/product/1823/133811"},
  {"model": "deepseek-flash", "label": "deepseek-flash", "call_ids": [], "tiers": ["tencentcloud-general-token-plan-lite"], "capabilities": [],
   "evidence": "measured", "source": null}
],
"deductions": [
  {"model": "minimax-m4-highspeed", "label": "MiniMax-M4-Highspeed", "per": "1M_tokens", "tiers": [], "role": "standard",
   "condition": "刊例价", "until": null, "input": 200, "output": 800, "cache_read": 12, "cache_write": null, "amount": null},
  {"model": null, "label": "Auto", "per": "1M_tokens", "tiers": ["tencentcloud-general-token-plan-lite"], "role": "standard",
   "condition": null, "until": null, "input": 22.285, "output": 22.285, "cache_read": 22.285, "cache_write": null, "amount": null}
],
"rules": ["每月 1 日重置积分"],
"measurements": [
  {"tier": "tencentcloud-general-token-plan-lite", "measured_at": "2026-12-17", "suite": "2026-12-15", "method": "2026-12-15",
   "entries": [
     {"model": "deepseek-flash", "comparison": "matched", "state": "限时三折", "period": "高峰", "basis": "policy",
      "starts": "2026-12-15", "ends": "2026-12-31T12:00", "gift": false, "caveat": null, "currency": "CNY", "sets_30d": 179.76, "amount_30d": 130.16},
     {"model": "deepseek-flash", "comparison": "matched", "state": "常规", "period": "高峰", "basis": "policy",
      "starts": null, "ends": null, "gift": false, "caveat": null, "currency": "CNY", "sets_30d": 53.93, "amount_30d": 39.05},
     {"model": "deepseek-flash", "comparison": "matched", "state": "含赠", "period": "全天", "basis": "policy",
      "starts": "2026-12-15", "ends": "2026-12-31", "gift": true, "caveat": null, "currency": "CNY", "sets_30d": 80.9, "amount_30d": 58.58},
     {"model": "deepseek-flash", "comparison": "matched", "state": "无活动", "period": "全天", "basis": "comparison",
      "starts": null, "ends": null, "gift": false, "caveat": null, "currency": "CNY", "sets_30d": 53.93, "amount_30d": 39.05}
   ]}
],
"estimates": [
  {"tier": "tencentcloud-general-token-plan-standard", "anchor": "tencentcloud-general-token-plan-lite", "basis": "quota_ratio",
   "factor": 2, "note": null, "entries": [
     {"model": "deepseek-flash", "comparison": "matched", "state": "限时三折", "period": "高峰", "basis": "policy",
      "starts": "2026-12-15", "ends": "2026-12-31T12:00", "gift": false, "caveat": null, "currency": "CNY", "sets_30d": 359.52, "amount_30d": 260.32},
     {"model": "deepseek-flash", "comparison": "matched", "state": "常规", "period": "高峰", "basis": "policy",
      "starts": null, "ends": null, "gift": false, "caveat": null, "currency": "CNY", "sets_30d": 107.86, "amount_30d": 78.1}
   ]}
],
"verified_at": "2026-12-17",
"sources": [
  {"title": "腾讯云：Token订阅入口", "url": "https://cloud.tencent.com/act/pro/tokenplan", "retrieved_at": "2026-12-15"},
  {"title": "腾讯云：个人及Hy积分价", "url": "https://cloud.tencent.com/document/product/1823/133811", "retrieved_at": "2026-12-15"}
]
}`

// canonicalPlan 返回 planDoc 的标准格式。
func canonicalPlan(t *testing.T) []byte {
	t.Helper()
	out, err := Format(KindPlan, []byte(planDoc))
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestPlanFixtureValid(t *testing.T) {
	raw := canonicalPlan(t)
	p, _, err := CheckPlan(raw, nil)
	if err != nil {
		t.Fatalf("样例应通过：%v", err)
	}
	if p.ID != "tencentcloud-general-token-plan" || len(p.Tiers) != 2 || len(p.Estimates) != 1 {
		t.Fatalf("解码结果不对：%+v", p)
	}
	// null 与空数组可以区分
	ms := *p.Models
	if ms[0].Tiers == nil || len(*ms[0].Tiers) != 0 {
		t.Errorf("models[0].tiers 应为空数组")
	}
	if ms[1].Tiers != nil {
		t.Errorf("models[1].tiers 应为 null")
	}
	if got := p.Deductions[1].Tiers; len(got) != 1 || got[0] != "tencentcloud-general-token-plan-lite" {
		t.Errorf("deductions[1].tiers = %v", got)
	}
	if m := p.Measurements[0]; m.Suite != "2026-12-15" || len(m.Entries) != 4 {
		t.Errorf("实测解码不对：%+v", m)
	}
	if e := p.Measurements[0].Entries[0]; e.State != "限时三折" || e.Ends == nil || *e.Ends != "2026-12-31T12:00" ||
		e.Sets30d == nil || *e.Sets30d != 179.76 || e.Amount30d == nil || *e.Amount30d != 130.16 {
		t.Errorf("实测行解码不对：%+v", e)
	}
	if e := p.Measurements[0].Entries[1]; e.Starts != nil || e.Ends != nil || e.Gift {
		t.Errorf("starts、ends 应为 null，gift 应为 false：%+v", e)
	}
	if es := p.Estimates[0]; es.Factor != 2 || len(es.Entries) != 2 || *es.Entries[1].Amount30d != 78.1 {
		t.Errorf("推算解码不对：%+v", es)
	}

	// models 为 null、quota 为 null 都合法
	doc := planNullModels(t)
	p, _, err = CheckPlan(doc, nil)
	if err != nil {
		t.Fatalf("models、quota 为 null 应通过：%v", err)
	}
	if p.Models != nil || p.Tiers[1].Quota != nil {
		t.Errorf("models、tiers[1].quota 应解码为 nil")
	}
}

// planNullModels 返回把 models 与第二个档位的 quota 改成 null 的标准格式文档
// （第二个档位没有额度就不能推算，同时删掉推算项）。
func planNullModels(t *testing.T) []byte {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(planDoc), &m); err != nil {
		t.Fatal(err)
	}
	m["models"] = nil
	m["tiers"].([]any)[1].(map[string]any)["quota"] = nil
	m["estimates"] = []any{}
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	out, err := Format(KindPlan, b)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestPlanShape(t *testing.T) {
	raw := string(canonicalPlan(t))
	cases := []struct{ name, from, to, want string }{
		{"缺少字段", "  \"market\": \"cn\",\n", "", "(根)：缺少字段 market"},
		{"缺少 use", "  \"use\": \"coding\",\n", "", "(根)：缺少字段 use"},
		{"缺少扣费字段", "      \"role\": \"standard\",\n      \"condition\": \"刊例价\",\n", "      \"condition\": \"刊例价\",\n", "deductions[0]：缺少字段 role"},
		{"未知字段", `"object": "plan",`, `"object": "plan", "seller": "x",`, "seller：未知字段"},
		{"子对象未知字段", `"per_seat": false,`, `"per_seat": false, "monthly": 39,`, "tiers[0].prices[0].monthly：未知字段"},
		{"顺序错", "  \"kind\": \"personal\",\n  \"market\": \"cn\",\n", "  \"market\": \"cn\",\n  \"kind\": \"personal\",\n", "(根)：字段顺序应为"},
		{"类型错：布尔", `"per_seat": false,`, `"per_seat": "no",`, "tiers[0].prices[0].per_seat：应为 true 或 false"},
		{"类型错：数值", `"amount": 39,`, `"amount": "39",`, "tiers[0].prices[0].amount：应为数值"},
		{"类型错：实测行 starts", `"starts": "2026-12-15",`, `"starts": 20261215,`, "measurements[0].entries[0].starts：应为字符串"},
		{"实测行缺字段", "          \"gift\": false,\n", "", "measurements[0].entries[0]：缺少字段 gift"},
		{"实测旧字段", `"suite": "2026-12-15",`, `"suite": "2026-12-15", "note": null,`, "measurements[0].note：未知字段"},
		{"扣费 tiers 为 null", "      \"tiers\": [],\n      \"role\"", "      \"tiers\": null,\n      \"role\"", "deductions[0].tiers：应为数组"},
		{"rules 为 null", `"rules": [`, `"rules": null, "x": [`, "rules：应为数组"},
		{"推算 factor 为 null", `"factor": 2,`, `"factor": null,`, "estimates[0].factor：应为数值"},
	}
	for _, c := range cases {
		doc := strings.Replace(raw, c.from, c.to, 1)
		if doc == raw {
			t.Fatalf("%s：替换没有生效", c.name)
		}
		_, _, err := CheckPlan([]byte(doc), nil)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s：应报 %q，得到 %v", c.name, c.want, err)
		}
	}
	// 基准用量 usage：可省略；出现时形状按 PlanUsage 检查
	withUsage := string(planWithUsage(t))
	if _, _, err := CheckPlan([]byte(withUsage), nil); err != nil {
		t.Fatalf("带 usage 的样例应通过：%v", err)
	}
	for _, c := range []struct{ name, from, to, want string }{
		{"usage input 为小数", `"input": 230780`, `"input": 230780.5`, "measurements[0].usage[0].input：应为整数"},
		{"usage cache_read 为字符串", `"cache_read": 3674134`, `"cache_read": "3674134"`, "measurements[0].usage[0].cache_read：应为整数"},
		{"usage 为 null", `"usage": [`, `"usage": null, "x": [`, "measurements[0].usage：应为数组"},
		{"usage 未知字段", `"output": 25140`, `"output": 25140, "cache_write": 0`, "measurements[0].usage[0].cache_write：未知字段"},
		{"usage 缺字段", "          \"cache_read\": 3674134,\n", "", "measurements[0].usage[0]：缺少字段 cache_read"},
	} {
		doc := strings.Replace(withUsage, c.from, c.to, 1)
		if doc == withUsage {
			t.Fatalf("%s：替换没有生效", c.name)
		}
		_, _, err := CheckPlan([]byte(doc), nil)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s：应报 %q，得到 %v", c.name, c.want, err)
		}
	}
	// usage 是实测的第六个字段，紧跟 entries；排在 entries 之前时报字段顺序
	usage := "      \"usage\": [\n        {\n          \"model\": \"deepseek-flash\",\n          \"input\": 230780,\n" +
		"          \"cache_read\": 3674134,\n          \"output\": 25140\n        }\n      ]"
	if !strings.Contains(withUsage, "      ],\n"+usage+"\n    }") {
		t.Fatalf("usage 应紧跟在 entries 之后：\n%s", withUsage)
	}
	misordered := strings.Replace(strings.Replace(withUsage, "      ],\n"+usage+"\n    }", "      ]\n    }", 1),
		"      \"entries\": [", usage+",\n      \"entries\": [", 1)
	if _, _, err := CheckPlan([]byte(misordered), nil); err == nil || !strings.Contains(err.Error(), "measurements[0]：字段顺序应为 tier、measured_at、suite、method、entries、usage") {
		t.Errorf("usage 在 entries 之前应报字段顺序，得到 %v", err)
	}

	// 严格解码：Shape 之外的未知字段也会被 DecodePlan 拒绝
	if _, err := DecodePlan([]byte(`{"id":"x","foo":1}`)); err == nil {
		t.Error("DecodePlan 应拒绝未知字段")
	}
	if _, err := DecodePlan([]byte(`{"id":"x"} {}`)); err == nil {
		t.Error("DecodePlan 应拒绝多余内容")
	}
}

func TestPlanFormatFixedPoint(t *testing.T) {
	raw := canonicalPlan(t)
	again, err := Format(KindPlan, raw)
	if err != nil || !bytes.Equal(again, raw) {
		t.Fatalf("Format 应是不动点：%v\n%s", err, again)
	}
	// 打乱键顺序、改缩进后，Format 应还原
	messy := strings.Replace(string(raw), "  \"id\": \"tencentcloud-general-token-plan\",\n  \"object\": \"plan\",\n",
		"  \"object\": \"plan\",\n  \"id\": \"tencentcloud-general-token-plan\",\n", 1)
	messy = strings.Replace(messy, "\"input\": 200,\n", "\"input\": 200.0,\n", 1)
	messy = strings.ReplaceAll(messy, "\n  ", "\n\t")
	if messy == string(raw) {
		t.Fatal("打乱没有生效")
	}
	out, err := Format(KindPlan, []byte(messy))
	if err != nil || !bytes.Equal(out, raw) {
		t.Fatalf("Format 应还原标准格式：%v\n%s", err, out)
	}
}

func TestPlanFormatArrays(t *testing.T) {
	raw := `{"tiers":[{"prices":[` +
		`{"kind":"auto_renew","currency":"CNY"},{"kind":"list","currency":"CNY"},{"kind":"first_month","currency":"CNY"},{"kind":"list","currency":"USD"}],` +
		`"quota":{"windows":[{"window":"total"},{"window":"month"},{"window":"5h"},{"window":"year"},{"window":"week"},{"window":"day"},{"window":"quarter"}]}}],` +
		`"measurements":[{"entries":[{"model":"b"},{"model":"a"}]}]}`
	out, err := Format(KindPlan, []byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	var d struct {
		Tiers []struct {
			Prices []struct{ Kind, Currency string } `json:"prices"`
			Quota  struct {
				Windows []struct{ Window string } `json:"windows"`
			} `json:"quota"`
		} `json:"tiers"`
		Measurements []struct {
			Entries []struct{ Model string } `json:"entries"`
		} `json:"measurements"`
	}
	if err := json.Unmarshal(out, &d); err != nil {
		t.Fatal(err)
	}
	var prices, windows, rows []string
	for _, p := range d.Tiers[0].Prices {
		prices = append(prices, p.Kind+":"+p.Currency)
	}
	for _, w := range d.Tiers[0].Quota.Windows {
		windows = append(windows, w.Window)
	}
	for _, e := range d.Measurements[0].Entries {
		rows = append(rows, e.Model)
	}
	// list 稳定前移；模型价格的 USD 前移不作用于套餐价格（否则 list:USD 会排第一）
	if got := strings.Join(prices, ","); got != "list:CNY,list:USD,auto_renew:CNY,first_month:CNY" {
		t.Errorf("prices：list 应稳定前移，得到 %s", got)
	}
	if got := strings.Join(windows, ","); got != "5h,day,week,month,quarter,year,total" {
		t.Errorf("quota.windows 应按窗口顺序，得到 %s", got)
	}
	if got := strings.Join(rows, ","); got != "b,a" {
		t.Errorf("实测行不应重排，得到 %s", got)
	}
}

func TestPlanFields(t *testing.T) {
	want := "id,object,name,owned_by,provider,kind,market,use,url,access,tiers,models,deductions,rules,measurements,estimates,verified_at,sources"
	if got := strings.Join(Fields(KindPlan), ","); got != want {
		t.Fatalf("套餐字段顺序：%s", got)
	}
	if KindPlan.Dir() != "plans" || Kinds[len(Kinds)-1] != KindPlan {
		t.Fatalf("KindPlan 应排在最后、目录为 plans：%v %s", Kinds, KindPlan.Dir())
	}
}

// planFS 返回一个能通过 Load 的最小数据目录；plans 为 plans/ 下的文件（nil 表示没有 plans/ 目录）。
func planFS(plans map[string]string) fstest.MapFS {
	fsys := fstest.MapFS{
		"vendors/x.json":                   {Data: []byte(vendorX)},
		"vendors/tencent.json":             {Data: []byte("{\n  \"id\": \"tencent\",\n  \"name\": \"Tencent\",\n  \"url\": \"https://tencent.example\"\n}\n")},
		"models/minimax-m4-highspeed.json": {Data: []byte(modelDoc("minimax-m4-highspeed", "x", ""))},
		"models/deepseek-flash.json":       {Data: []byte(modelDoc("deepseek-flash", "x", ""))},
	}
	for name, doc := range plans {
		fsys["plans/"+name] = &fstest.MapFile{Data: []byte(doc)}
	}
	return fsys
}

func TestLoadPlans(t *testing.T) {
	// 没有 plans/ 目录不是错误
	ds, issues := Load(planFS(nil))
	if issues != nil {
		t.Fatalf("没有 plans/ 时不应有问题：\n%s", issues.Error())
	}
	if len(ds.Plans) != 0 || len(ds.Models) != 2 {
		t.Fatalf("plans=%d models=%d", len(ds.Plans), len(ds.Models))
	}

	// 一个合法的套餐文件
	raw := string(canonicalPlan(t))
	ds, issues = Load(planFS(map[string]string{"tencentcloud-general-token-plan.json": raw}))
	if issues != nil {
		t.Fatalf("合法套餐不应有问题：\n%s", issues.Error())
	}
	if len(ds.Plans) != 1 || ds.Plans[0].Plan.ID != "tencentcloud-general-token-plan" || ds.Plans[0].Path != "plans/tencentcloud-general-token-plan.json" {
		t.Fatalf("Plans = %+v", ds.Plans)
	}

	// 文件名不等于 id、格式不标准、形状错误、不是 .json
	ds, issues = Load(planFS(map[string]string{
		"other.json":  raw,
		"indent.json": strings.Replace(strings.ReplaceAll(raw, "tencentcloud-general-token-plan", "indent"), "  \"object\"", "    \"object\"", 1),
		"shape.json":  strings.Replace(strings.Replace(raw, "tencentcloud-general-token-plan\"", "shape\"", 1), "  \"market\": \"cn\",\n", "", 1),
		"README.md":   "x",
	}))
	got := issues.Error()
	for _, w := range []string{
		"plans/other.json:2: id：文件名应为 tencentcloud-general-token-plan.json",
		"plans/indent.json:3: 格式不标准：第 3 行应为",
		"plans/shape.json:1: 缺少字段 market",
		"plans/README.md: plans/ 下只能放 .json 文件",
	} {
		if !strings.Contains(got, w) {
			t.Errorf("缺少问题 %q\n全部问题：\n%s", w, got)
		}
	}
	// 只有 indent.json 通过内容检查（格式不标准不影响内容校验）
	if len(ds.Plans) != 1 || ds.Plans[0].Plan.ID != "indent" {
		t.Errorf("通过校验的套餐：%v", ds.Plans)
	}
}

// basePlan 返回样例套餐的解码结果；每次调用都是新的副本，可以随意修改。
func basePlan(t *testing.T) Plan {
	t.Helper()
	p, err := DecodePlan(canonicalPlan(t))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// baseUsage 是样例实测（只有 deepseek-flash 有 matched 且非 pending 的行）的合法基准用量。
func baseUsage() []PlanUsage {
	return []PlanUsage{{Model: "deepseek-flash", Input: 230780, CacheRead: 3674134, Output: 25140}}
}

// planWithUsage 返回给样例实测加上 baseUsage 的标准格式文档。
func planWithUsage(t *testing.T) []byte {
	t.Helper()
	return editPlan(t, canonicalPlan(t), func(m map[string]any) {
		at(m, "measurements", 0).(map[string]any)["usage"] = []any{
			map[string]any{"model": "deepseek-flash", "input": 230780, "cache_read": 3674134, "output": 25140},
		}
	})
}

// proxyRow 把样例实测的第 3 行（对照行，不被推算镜像）改成模型 minimax-m4-highspeed 的 comparison 行。
func proxyRow(p *Plan, comparison string) {
	e := &p.Measurements[0].Entries[3]
	e.Model, e.Comparison = "minimax-m4-highspeed", comparison
	if comparison == "sets_only" {
		e.Amount30d = nil
	}
}

// TestValidatePlanRules：spec §7 第 2–10 条，每条规则至少一个被拒绝的例子。
func TestValidatePlanRules(t *testing.T) {
	if err := ValidatePlan(basePlan(t), nil); err != nil {
		t.Fatalf("样例应通过：%v", err)
	}
	const (
		lite     = "tencentcloud-general-token-plan-lite"
		standard = "tencentcloud-general-token-plan-standard"
	)
	cases := []struct {
		name string
		edit func(p *Plan)
		want string
	}{
		// 2. 基本字段与枚举
		{"id 非法", func(p *Plan) { p.ID = "Bad_ID" }, "id：只能用小写字母、数字与 -"},
		{"object 不是 plan", func(p *Plan) { p.Object = "model" }, "object：必须是 plan"},
		{"name 为空", func(p *Plan) { p.Name = " " }, "name：不能为空"},
		{"kind 非法", func(p *Plan) { p.Kind = "family" }, "kind：只能是 personal"},
		{"档位 status 非法", func(p *Plan) { p.Tiers[0].Status = "retired" }, "tiers[0].status：只能是 on_sale"},
		// 3. 档位
		{"tiers 为空", func(p *Plan) { p.Tiers = []PlanTier{} }, "tiers：至少一项"},
		{"档位 ID 前缀不符", func(p *Plan) { p.Tiers[0].ID = "tencentcloud-lite" }, "tiers[0].id：必须以产品 ID 加 - 开头"},
		{"档位 ID 重复", func(p *Plan) { p.Tiers[1].ID = lite }, "tiers[1].id：" + lite + " 重复"},
		{"档位名重复", func(p *Plan) { p.Tiers[1].Name = "Lite" }, "tiers[1].name：Lite 重复"},
		// 3a. 档位状态
		{"档位分段顺序错", func(p *Plan) { p.Tiers[0].Status = "renewal_only" }, "tiers[1].status：档位按 on_sale、renewal_only、discontinued 的顺序分段"},
		{"停售档位带实测", func(p *Plan) {
			p.Tiers[0].Status, p.Tiers[1].Status = "discontinued", "discontinued"
		}, "measurements[0].tier：档位 " + lite + " 已停售"},
		{"停售档位带推算", func(p *Plan) { p.Tiers[1].Status = "discontinued" }, "estimates[0].tier：档位 " + standard + " 已停售"},
		// 3b. 站点
		{"market 非法", func(p *Plan) { p.Market = "intl" }, "market：只能是 cn、global"},
		{"use 缺失", func(p *Plan) { p.Use = "" }, "use：只能是 coding、office"},
		{"use 非法", func(p *Plan) { p.Use = "gaming" }, "use：只能是 coding、office"},
		{"端点区域与 market 不符", func(p *Plan) { p.Access.Endpoints[0].Region = ptr("global") }, "access.endpoints[0].region：global 与产品的 market（cn）不符"},
		// 4. 价格
		{"价格为负", func(p *Plan) { p.Tiers[0].Prices[0].Amount = -1 }, "tiers[0].prices[0].amount：不能为负"},
		{"币种不是三位大写", func(p *Plan) { p.Tiers[0].Prices[0].Currency = "cny" }, "tiers[0].prices[0].currency：三位大写币种代码"},
		{"付款周期非法", func(p *Plan) { p.Tiers[0].Prices[0].Period = "week" }, "tiers[0].prices[0].period：只能是 month"},
		{"两个 list", func(p *Plan) {
			p.Tiers[1].Prices = append(p.Tiers[1].Prices, p.Tiers[1].Prices[0])
			p.Tiers[1].Prices[1].Amount = 99
		}, "tiers[1].prices[1]：同一 (currency, period, per_seat) 只能有一个标价"},
		{"list 带 until", func(p *Plan) { p.Tiers[0].Prices[0].Until = ptr("2026-12-31") }, "tiers[0].prices[0].until：标价不能有截止日"},
		{"list 带条件", func(p *Plan) { p.Tiers[0].Prices[0].Condition = ptr("限新用户") }, "tiers[0].prices[0].condition：标价不能有条件"},
		{"list 不在最前", func(p *Plan) {
			ps := p.Tiers[0].Prices
			ps[0], ps[1] = ps[1], ps[0]
		}, "tiers[0].prices[1]：标价必须排在其他价格形态之前"},
		{"campaign 无条件无期限", func(p *Plan) {
			p.Tiers[0].Prices[1].Kind, p.Tiers[0].Prices[1].Condition, p.Tiers[0].Prices[1].Until = "campaign", nil, nil
		}, "tiers[0].prices[1]：活动价的 condition 与 until 不能同时为 null"},
		{"价格形态重复", func(p *Plan) { p.Tiers[0].Prices = append(p.Tiers[0].Prices, p.Tiers[0].Prices[1]) }, "tiers[0].prices[2]：同一 (kind, currency, period, per_seat, condition) 只能出现一次"},
		{"until 不是日期", func(p *Plan) { p.Tiers[0].Prices[1].Until = ptr("12/31") }, "tiers[0].prices[1].until：日期格式为 YYYY-MM-DD"},
		// 5. 额度
		{"windows 为空", func(p *Plan) { p.Tiers[0].Quota.Windows = nil }, "tiers[0].quota.windows：至少一项"},
		{"windows 乱序", func(p *Plan) {
			p.Tiers[0].Quota.Windows = []PlanWindow{{"month", 780}, {"5h", 50}}
		}, "tiers[0].quota.windows[1].window：窗口按 5h、day、week、month、quarter、year、total 的顺序排列"},
		{"window 重复", func(p *Plan) {
			p.Tiers[0].Quota.Windows = append(p.Tiers[0].Quota.Windows, PlanWindow{"month", 1})
		}, "tiers[0].quota.windows[1].window：month 重复"},
		{"window 非法", func(p *Plan) { p.Tiers[0].Quota.Windows[0].Window = "hour" }, "tiers[0].quota.windows[0].window：只能是 5h"},
		{"额度单位非法", func(p *Plan) { p.Tiers[0].Quota.Unit = "points" }, "tiers[0].quota.unit：只能是 credit"},
		{"额度为负", func(p *Plan) { p.Tiers[0].Quota.Windows[0].Amount = -1 }, "tiers[0].quota.windows[0].amount：不能为负"},
		// 6. 接入
		{"base_url 不是 https", func(p *Plan) { p.Access.Endpoints[0].BaseURL = "http://api.example.cn" }, "access.endpoints[0].base_url：必须以 https:// 或 wss:// 开头"},
		{"端点重复", func(p *Plan) { p.Access.Endpoints = append(p.Access.Endpoints, p.Access.Endpoints[0]) }, "access.endpoints[1]：(region, protocol, base_url) 重复"},
		{"协议非法", func(p *Plan) { p.Access.Endpoints[0].Protocol = ptr("anthropic") }, "access.endpoints[0].protocol：只能是 chat"},
		{"docs_url 不是 https", func(p *Plan) { p.Access.DocsURL = ptr("http://docs.example") }, "access.docs_url：必须是 https 网址"},
		{"工具名重复", func(p *Plan) { p.Access.Tools = append(p.Access.Tools, p.Access.Tools[0]) }, "access.tools[1].name：Claude Code 重复"},
		// 7. 可用模型
		{"模型 tiers 引用不存在的档位", func(p *Plan) { (*p.Models)[2].Tiers = &[]string{"tencentcloud-general-token-plan-pro"} }, "models[2].tiers[0]：档位 tencentcloud-general-token-plan-pro 不在本文件 tiers 中"},
		{"模型重复", func(p *Plan) { *p.Models = append(*p.Models, (*p.Models)[0]) }, "models[3]：同一 (label, call_ids, tiers) 只能出现一次"},
		{"source 不在 sources", func(p *Plan) { (*p.Models)[0].Source = ptr("https://cloud.tencent.com/other") }, "models[0].source：必须是本文件 sources 中的某个 url"},
		{"非 measured 的 source 为 null", func(p *Plan) { (*p.Models)[0].Source = nil }, "models[0].source：不能为 null"},
		{"measured 模型无对应实测行", func(p *Plan) { (*p.Models)[2].Tiers = &[]string{standard} }, "models[2].evidence：measured 要求 measurements 中有"},
		{"measured 带 source", func(p *Plan) { (*p.Models)[2].Source = ptr("https://cloud.tencent.com/act/pro/tokenplan") }, "models[2].source：evidence 为 measured 时必须为 null"},
		{"能力非法", func(p *Plan) { (*p.Models)[1].Capabilities = []string{"chat"} }, "models[1].capabilities[0]：未知取值 chat"},
		{"evidence 非法", func(p *Plan) { (*p.Models)[0].Evidence = "blog" }, "models[0].evidence：只能是 official_doc"},
		// 8. 扣费
		{"扣费五项全空", func(p *Plan) {
			d := &p.Deductions[0]
			d.Input, d.Output, d.CacheRead = nil, nil, nil
		}, "deductions[0]：input、output、cache_read、cache_write、amount 至少一项不为 null"},
		{"扣费为负", func(p *Plan) { p.Deductions[0].Output = ptr(-1.0) }, "deductions[0].output：不能为负"},
		{"扣费 per 非法", func(p *Plan) { p.Deductions[0].Per = "1K_tokens" }, "deductions[0].per：只能是 1M_tokens"},
		{"1M_tokens 用 amount", func(p *Plan) { p.Deductions[0].Amount = ptr(5.0) }, "deductions[0].amount：per 为 1M_tokens 时"},
		{"扣费 role 非法", func(p *Plan) { p.Deductions[0].Role = "base" }, "deductions[0].role：只能是 standard、promo、variant"},
		{"非 promo 的扣费带 until", func(p *Plan) { p.Deductions[0].Until = ptr("2026-12-31") }, "deductions[0].until：只有 role 为 promo 的扣费能有截止日"},
		{"promo 的 until 不是日期", func(p *Plan) {
			p.Deductions[0].Role, p.Deductions[0].Until = "promo", ptr("2026-1-1")
		}, "deductions[0].until：日期格式为 YYYY-MM-DD"},
		{"扣费 tiers 引用不存在的档位", func(p *Plan) { p.Deductions[1].Tiers = []string{"tencentcloud-general-token-plan-max"} }, "deductions[1].tiers[0]：档位 tencentcloud-general-token-plan-max 不在本文件 tiers 中"},
		{"扣费 tiers 重复", func(p *Plan) { p.Deductions[1].Tiers = []string{lite, lite} }, "deductions[1].tiers：" + lite + " 重复"},
		{"扣费行重复", func(p *Plan) {
			d := p.Deductions[1]
			d.Input = ptr(1.0)
			p.Deductions = append(p.Deductions, d)
		}, "deductions[2]：同一 (label, per, tiers, role, condition) 只能出现一次"},
		{"同一模型同一档位两条 standard", func(p *Plan) {
			d := p.Deductions[1]
			d.Tiers, d.Condition = []string{}, ptr("广州")
			p.Deductions = append(p.Deductions, d)
		}, "deductions[2].role：同一 (label, per) 下每个档位至多一条 standard，deductions[1] 已覆盖部分档位"},
		{"同一档位两条 standard（全部档位在前）", func(p *Plan) {
			d := p.Deductions[0]
			d.Tiers, d.Condition = []string{standard}, nil
			p.Deductions = append(p.Deductions, d)
		}, "deductions[2].role：同一 (label, per) 下档位 " + standard + " 已被 deductions[0] 的 standard 覆盖"},
		// 9. 实测
		{"实测档位不在本文件", func(p *Plan) { p.Measurements[0].Tier = "tencentcloud-general-token-plan-max" }, "measurements[0].tier：档位 tencentcloud-general-token-plan-max 不在本文件 tiers 中"},
		{"实测档位重复", func(p *Plan) { p.Measurements = append(p.Measurements, p.Measurements[0]) }, "measurements[1].tier：档位 " + lite + " 重复"},
		{"measured_at 不是日期", func(p *Plan) { p.Measurements[0].MeasuredAt = "20261217" }, "measurements[0].measured_at：日期格式为 YYYY-MM-DD"},
		{"suite 不是日期", func(p *Plan) { p.Measurements[0].Suite = "v3" }, "measurements[0].suite：日期格式为 YYYY-MM-DD"},
		{"method 不是日期", func(p *Plan) { p.Measurements[0].Method = "v1" }, "measurements[0].method：日期格式为 YYYY-MM-DD"},
		{"suite 晚于 measured_at", func(p *Plan) { p.Measurements[0].Suite = "2026-12-18" }, "measurements[0].suite：题库版本 2026-12-18 晚于测量日期 2026-12-17"},
		{"实测行为空", func(p *Plan) { p.Measurements[0].Entries = []PlanEntry{} }, "measurements[0].entries：至少一项"},
		{"实测 (model, state, period) 重复", func(p *Plan) {
			e := &p.Measurements[0].Entries[3]
			e.State, e.Period = "常规", "高峰"
		}, "measurements[0].entries[3]：(model, state, period) 与 entries[1] 重复"},
		{"comparison 取值非法", func(p *Plan) { p.Measurements[0].Entries[3].Comparison = "exact" }, "measurements[0].entries[3].comparison：只能是 matched、proxy、sets_only、partial"},
		{"basis 取值非法", func(p *Plan) { p.Measurements[0].Entries[3].Basis = "official" }, "measurements[0].entries[3].basis：只能是 policy、observed、conditional、comparison、announced、pending"},
		{"state 为空", func(p *Plan) { p.Measurements[0].Entries[3].State = " " }, "measurements[0].entries[3].state：不能为空"},
		{"period 为空", func(p *Plan) { p.Measurements[0].Entries[3].Period = "" }, "measurements[0].entries[3].period：不能为空"},
		{"period 含带分钟的钟点", func(p *Plan) { p.Measurements[0].Entries[3].Period = "14:05–14:35" }, "measurements[0].entries[3].period：出现带分钟的钟点 14:05"},
		{"period 含一位数小时的钟点", func(p *Plan) { p.Measurements[0].Entries[3].Period = "夜间 9:30 起" }, "measurements[0].entries[3].period：出现带分钟的钟点 9:30"},
		{"starts 格式错", func(p *Plan) { p.Measurements[0].Entries[0].Starts = ptr("2026-12-15 08:00") }, "measurements[0].entries[0].starts：格式为 YYYY-MM-DD 或 YYYY-MM-DDTHH:MM"},
		{"ends 带秒", func(p *Plan) { p.Measurements[0].Entries[0].Ends = ptr("2026-12-31T12:00:00") }, "measurements[0].entries[0].ends：格式为 YYYY-MM-DD 或 YYYY-MM-DDTHH:MM"},
		{"ends 不是存在的日期", func(p *Plan) { p.Measurements[0].Entries[2].Ends = ptr("2026-02-30") }, "measurements[0].entries[2].ends：格式为 YYYY-MM-DD 或 YYYY-MM-DDTHH:MM（北京时间），且是存在的日期与时刻"},
		{"starts 晚于 ends", func(p *Plan) { p.Measurements[0].Entries[2].Starts = ptr("2027-01-01") }, "measurements[0].entries[2].starts：2027-01-01 晚于 ends（2026-12-31）"},
		{"同一天 starts 的时刻晚于 ends", func(p *Plan) {
			p.Measurements[0].Entries[0].Starts = ptr("2026-12-31T13:00")
		}, "measurements[0].entries[0].starts：2026-12-31T13:00 晚于 ends（2026-12-31T12:00）"},
		{"announced 行没有 starts", func(p *Plan) { p.Measurements[0].Entries[3].Basis = "announced" }, "measurements[0].entries[3].starts：basis 为 announced 时不能为 null"},
		{"同一轮两种币种", func(p *Plan) { p.Measurements[0].Entries[3].Currency = "USD" }, "measurements[0].entries[3].currency：同一轮各行的币种相同，entries[0] 为 CNY"},
		{"币种不是三位大写", func(p *Plan) { p.Measurements[0].Entries[0].Currency = "cny" }, "measurements[0].entries[0].currency：三位大写币种代码"},
		{"pending 行带套数", func(p *Plan) {
			e := &p.Measurements[0].Entries[3]
			e.Basis, e.Amount30d = "pending", nil
		}, "measurements[0].entries[3].sets_30d：basis 为 pending（待核）时为 null"},
		{"pending 行带金额", func(p *Plan) {
			e := &p.Measurements[0].Entries[3]
			e.Basis, e.Sets30d = "pending", nil
		}, "measurements[0].entries[3].amount_30d：只有 comparison 为 matched 或 proxy 且 basis 不是 pending 时有金额"},
		{"非 pending 行缺套数", func(p *Plan) { p.Measurements[0].Entries[3].Sets30d = nil }, "measurements[0].entries[3].sets_30d：不能为 null（只有 basis 为 pending 时为 null）"},
		{"sets_only 行带金额", func(p *Plan) { p.Measurements[0].Entries[3].Comparison = "sets_only" }, "measurements[0].entries[3].amount_30d：只有 comparison 为 matched 或 proxy 且 basis 不是 pending 时有金额，这一行应为 null"},
		{"sets_only 行带金额且 usage 齐全", func(p *Plan) {
			p.Measurements[0].Usage = baseUsage()
			p.Measurements[0].Entries[3].Comparison = "sets_only"
		}, "measurements[0].entries[3].amount_30d：只有 comparison 为 matched 或 proxy 且 basis 不是 pending 时有金额，这一行应为 null 或省略"},
		{"partial 行不是 pending", func(p *Plan) {
			e := &p.Measurements[0].Entries[3]
			e.Comparison, e.Amount30d = "partial", nil
		}, "measurements[0].entries[3].basis：comparison 为 partial（题目不全）时只能是 pending"},
		{"sets_only 行是 pending", func(p *Plan) {
			e := &p.Measurements[0].Entries[3]
			e.Comparison, e.Basis, e.Sets30d, e.Amount30d = "sets_only", "pending", nil, nil
		}, "measurements[0].entries[3].basis：comparison 为 sets_only 时不能是 pending"},
		{"套数三位小数", func(p *Plan) { p.Measurements[0].Entries[3].Sets30d = ptr(53.931) }, "measurements[0].entries[3].sets_30d：最多两位小数"},
		{"金额三位小数", func(p *Plan) { p.Measurements[0].Entries[3].Amount30d = ptr(39.055) }, "measurements[0].entries[3].amount_30d：最多两位小数"},
		{"套数为 0", func(p *Plan) { p.Measurements[0].Entries[3].Sets30d = ptr(0.0) }, "measurements[0].entries[3].sets_30d：必须大于 0"},
		{"金额为负", func(p *Plan) { p.Measurements[0].Entries[3].Amount30d = ptr(-1.0) }, "measurements[0].entries[3].amount_30d：必须大于 0"},
		// 9b. 基准用量 usage（plan-project-price spec §2.1 校验 1、2）
		{"usage 模型重复", func(p *Plan) {
			p.Measurements[0].Usage = append(baseUsage(), baseUsage()...)
		}, "measurements[0].usage[1].model：deepseek-flash 重复"},
		{"usage input 为 0", func(p *Plan) {
			p.Measurements[0].Usage = baseUsage()
			p.Measurements[0].Usage[0].Input = 0
		}, "measurements[0].usage[0].input：必须是正整数"},
		{"usage output 为负", func(p *Plan) {
			p.Measurements[0].Usage = baseUsage()
			p.Measurements[0].Usage[0].Output = -25140
		}, "measurements[0].usage[0].output：必须是正整数"},
		{"usage cache_read 为负", func(p *Plan) {
			p.Measurements[0].Usage = baseUsage()
			p.Measurements[0].Usage[0].CacheRead = -1
		}, "measurements[0].usage[0].cache_read：必须是非负整数"},
		{"usage 为空数组但有 matched 行", func(p *Plan) { p.Measurements[0].Usage = []PlanUsage{} },
			"measurements[0].usage：缺少模型 deepseek-flash 的用量"},
		{"usage 缺 proxy 行的模型", func(p *Plan) {
			proxyRow(p, "proxy")
			p.Measurements[0].Usage = baseUsage()
		}, "measurements[0].usage：缺少模型 minimax-m4-highspeed 的用量"},
		{"usage 含 sets_only 行的模型", func(p *Plan) {
			proxyRow(p, "sets_only")
			p.Measurements[0].Usage = append(baseUsage(), PlanUsage{Model: "minimax-m4-highspeed", Input: 1, CacheRead: 0, Output: 1})
		}, "measurements[0].usage[1].model：这一轮没有模型 minimax-m4-highspeed 的 comparison 为 matched 或 proxy 且 basis 不是 pending 的行"},
		{"usage 含只有 pending 行的模型", func(p *Plan) {
			e := &p.Measurements[0].Entries[3]
			e.Model, e.Basis, e.Sets30d, e.Amount30d = "minimax-m4-highspeed", "pending", nil, nil
			p.Measurements[0].Usage = append(baseUsage(), PlanUsage{Model: "minimax-m4-highspeed", Input: 1, CacheRead: 0, Output: 1})
		}, "measurements[0].usage[1].model：这一轮没有模型 minimax-m4-highspeed"},
		{"usage 含这一轮没有的模型", func(p *Plan) {
			p.Measurements[0].Usage = []PlanUsage{{Model: "qwen4-max", Input: 1, CacheRead: 0, Output: 1}}
		}, "measurements[0].usage[0].model：这一轮没有模型 qwen4-max"},
		// 9a. 推算
		{"推算的锚不是实测档位", func(p *Plan) { p.Estimates[0].Anchor = standard }, "estimates[0].anchor：锚 " + standard + " 必须是 measurements 中的档位"},
		{"推算档位本身有实测", func(p *Plan) {
			m := p.Measurements[0]
			m.Tier = standard
			p.Measurements = append(p.Measurements, m)
		}, "estimates[0].tier：档位 " + standard + " 已有实测，删除这一项推算"},
		{"推算档位不在本文件", func(p *Plan) { p.Estimates[0].Tier = "tencentcloud-general-token-plan-max" }, "estimates[0].tier：档位 tencentcloud-general-token-plan-max 不在本文件 tiers 中"},
		{"推算 basis 非法", func(p *Plan) { p.Estimates[0].Basis = "price_ratio" }, "estimates[0].basis：只能是 quota_ratio"},
		{"推算条件不成立：额度单位不同", func(p *Plan) { p.Tiers[1].Quota.Label = "点数" }, "estimates[0]：不满足推算条件：两档的额度单位不同"},
		{"推算条件不成立：窗口种类不同", func(p *Plan) {
			p.Tiers[1].Quota.Windows = []PlanWindow{{"5h", 100}, {"month", 1560}}
		}, "estimates[0]：不满足推算条件：两档的额度窗口种类不同"},
		{"推算条件不成立：锚只剩含赠与对照行", func(p *Plan) {
			m := &p.Measurements[0]
			m.Entries = m.Entries[2:]
		}, "estimates[0].anchor：锚 " + lite + " 那一轮没有可镜像的行"},
		{"推算条件不成立：锚只剩预告与待核行", func(p *Plan) {
			es := p.Measurements[0].Entries
			es[0].Basis = "announced"
			es[1].Basis, es[1].Sets30d, es[1].Amount30d = "pending", nil, nil
		}, "estimates[0].anchor：锚 " + lite + " 那一轮没有可镜像的行"},
		{"推算的 factor 与复算不符", func(p *Plan) { p.Estimates[0].Factor = 3 }, "estimates[0].factor：与复算值 2 不符，运行 go run ./cmd/check --fix 重算"},
		{"推算的 factor 超过四位小数", func(p *Plan) { p.Estimates[0].Factor = 2.00001 }, "estimates[0].factor：最多四位小数"},
		{"推算少一行", func(p *Plan) { p.Estimates[0].Entries = p.Estimates[0].Entries[:1] }, "estimates[0].entries：有 1 行，由锚 " + lite + " 生成应为 2 行，运行 go run ./cmd/check --fix 重算"},
		{"推算多一行", func(p *Plan) {
			e := p.Estimates[0].Entries[1]
			e.Period = "非峰"
			p.Estimates[0].Entries = append(p.Estimates[0].Entries, e)
		}, "estimates[0].entries：有 3 行，由锚 " + lite + " 生成应为 2 行，运行 go run ./cmd/check --fix 重算"},
		{"推算行为空", func(p *Plan) { p.Estimates[0].Entries = []PlanEstimateEntry{} }, "estimates[0].entries：有 0 行，由锚 " + lite + " 生成应为 2 行"},
		{"推算行为空且锚不可用", func(p *Plan) {
			p.Estimates[0].Anchor, p.Estimates[0].Entries = standard, []PlanEstimateEntry{}
		}, "estimates[0].entries：至少一项"},
		{"推算照抄字段不同：state", func(p *Plan) { p.Estimates[0].Entries[0].State = "常规" }, "estimates[0].entries[0].state：与锚行（" + lite + " 的 entries[0]）不同，应为 限时三折，运行 go run ./cmd/check --fix 重算"},
		{"推算照抄字段不同：ends", func(p *Plan) { p.Estimates[0].Entries[0].Ends = nil }, "estimates[0].entries[0].ends：与锚行（" + lite + " 的 entries[0]）不同，应为 2026-12-31T12:00"},
		{"推算照抄字段不同：顺序", func(p *Plan) {
			es := p.Estimates[0].Entries
			es[0], es[1] = es[1], es[0]
		}, "estimates[0].entries[0].state：与锚行（" + lite + " 的 entries[0]）不同，应为 限时三折"},
		{"推算套数与复算不符", func(p *Plan) { p.Estimates[0].Entries[0].Sets30d = ptr(360.0) }, "estimates[0].entries[0].sets_30d：与复算值 359.52 不符（锚行 179.76 × factor 2），运行 go run ./cmd/check --fix 重算"},
		{"推算金额与复算不符", func(p *Plan) { p.Estimates[0].Entries[1].Amount30d = ptr(80.0) }, "estimates[0].entries[1].amount_30d：与复算值 78.1 不符（锚行 39.05 × factor 2），运行 go run ./cmd/check --fix 重算"},
		{"推算金额应为 null", func(p *Plan) {
			a := &p.Measurements[0].Entries[1]
			a.Comparison, a.Amount30d = "sets_only", nil
			p.Estimates[0].Entries[1].Comparison = "sets_only"
		}, "estimates[0].entries[1].amount_30d：锚行的 amount_30d 为 null 或省略，这一行也应没有值"},
		{"锚行有金额而推算行省略", func(p *Plan) { p.Estimates[0].Entries[1].Amount30d = nil },
			"estimates[0].entries[1].amount_30d：与复算值 78.1 不符（锚行 39.05 × factor 2）"},
		{"推算镜像了含赠行", func(p *Plan) {
			p.Estimates[0].Entries = append(p.Estimates[0].Entries, scaleRow(p.Measurements[0].Entries[2], 2))
		}, "estimates[0].entries[2].gift：推算不镜像含赠的行"},
		{"推算镜像了对照行", func(p *Plan) {
			p.Estimates[0].Entries = append(p.Estimates[0].Entries, scaleRow(p.Measurements[0].Entries[3], 2))
		}, "estimates[0].entries[2].basis：推算不镜像 basis 为 comparison 的行"},
		{"实测行 caveat 非法", func(p *Plan) { p.Measurements[0].Entries[0].Caveat = ptr("flaky") }, "measurements[0].entries[0].caveat：只能是 version_unverified、env_diff、small_sample"},
		{"推算没有照抄 caveat", func(p *Plan) {
			p.Measurements[0].Entries[0].Caveat = ptr("small_sample")
		}, "estimates[0].entries[0].caveat：与锚行（" + lite + " 的 entries[0]）不同，应为 small_sample"},
		{"推算档位重复", func(p *Plan) { p.Estimates = append(p.Estimates, p.Estimates[0]) }, "estimates[1].tier：档位 " + standard + " 重复"},
		// 10. 来源
		{"verified_at 为 null", func(p *Plan) { p.VerifiedAt = nil }, "verified_at：不能为 null"},
		{"verified_at 不是日期", func(p *Plan) { p.VerifiedAt = ptr("2026-12") }, "verified_at：日期格式为 YYYY-MM-DD"},
		{"sources 为空", func(p *Plan) { p.Sources = []Source{} }, "sources：至少一条官方来源"},
		{"来源不是 https", func(p *Plan) { p.Sources[0].URL = "http://cloud.tencent.com/act/pro/tokenplan" }, "sources[0].url：必须是 https 网址"},
		{"来源是第三方聚合站", func(p *Plan) { p.Sources[0].URL = "https://openrouter.ai/x" }, "sources[0].url：openrouter.ai 是第三方聚合站"},
		{"retrieved_at 不是日期", func(p *Plan) { p.Sources[0].RetrievedAt = "昨天" }, "sources[0].retrieved_at：日期格式为 YYYY-MM-DD"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := basePlan(t)
			c.edit(&p)
			err := ValidatePlan(p, nil)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("应报 %q，得到 %v", c.want, err)
			}
		})
	}
}

// TestValidatePlanAccepts：不该报错的写法。档位 ID 是否带 -legacy 不校验（D21）；随日期变化的条件不进校验（D20）。
func TestValidatePlanAccepts(t *testing.T) {
	cases := []struct {
		name string
		edit func(p *Plan)
	}{
		{"非在售档位的 ID 不带 -legacy", func(p *Plan) { p.Tiers[1].Status = "renewal_only" }},
		{"在售档位改为停售并挪到末段，ID 不变", func(p *Plan) {
			p.Tiers[0].Status = "discontinued"
			p.Tiers[0], p.Tiers[1] = p.Tiers[1], p.Tiers[0]
			p.Measurements, p.Estimates = []PlanMeasurement{}, []PlanEstimate{}
			(*p.Models) = (*p.Models)[:2]
		}},
		{"活动价 until 是过去的日期", func(p *Plan) {
			p.Tiers[0].Prices[1].Until = ptr("2020-01-01")
			p.Tiers[1].Prices = append(p.Tiers[1].Prices, PlanPrice{Kind: "campaign", Currency: "CNY", Amount: 59, Period: "month", Until: ptr("2020-06-30")})
		}},
		{"实测与核对日期很旧", func(p *Plan) {
			m := &p.Measurements[0]
			m.MeasuredAt, m.Suite, p.VerifiedAt = "2020-01-01", "2019-12-01", ptr("2020-01-01")
		}},
		// 9. 实测（与 TestValidatePlanRules 的被拒绝例子一一对应的通过例子）
		{"同一模型不同 (state, period) 各一行", func(p *Plan) {
			e := p.Measurements[0].Entries[1]
			e.Period, e.Sets30d = "非峰", ptr(107.86)
			p.Measurements[0].Entries = append(p.Measurements[0].Entries, e)
			es := p.Estimates[0].Entries[1]
			es.Period, es.Sets30d = "非峰", ptr(215.72)
			p.Estimates[0].Entries = append(p.Estimates[0].Entries, es)
		}},
		{"period 是不带分钟的时段", func(p *Plan) { p.Measurements[0].Entries[3].Period = "夜间 22–08" }},
		{"suite 等于 measured_at", func(p *Plan) { p.Measurements[0].Suite = "2026-12-17" }},
		{"starts 等于 ends（都精确到分钟）", func(p *Plan) {
			p.Measurements[0].Entries[2].Starts, p.Measurements[0].Entries[2].Ends = ptr("2026-12-20T08:00"), ptr("2026-12-20T08:00")
		}},
		{"starts 只到日、ends 同一天精确到分钟", func(p *Plan) {
			p.Measurements[0].Entries[2].Starts, p.Measurements[0].Entries[2].Ends = ptr("2026-12-20"), ptr("2026-12-20T12:00")
		}},
		{"starts 精确到分钟、ends 同一天只到日", func(p *Plan) {
			p.Measurements[0].Entries[2].Starts, p.Measurements[0].Entries[2].Ends = ptr("2026-12-20T12:00"), ptr("2026-12-20")
		}},
		{"只有 ends 没有 starts", func(p *Plan) { p.Measurements[0].Entries[2].Starts = nil }},
		{"announced 行有 starts", func(p *Plan) {
			e := &p.Measurements[0].Entries[3]
			e.Basis, e.Starts = "announced", ptr("2027-01-01")
		}},
		{"pending 行套数与金额都为 null", func(p *Plan) {
			e := &p.Measurements[0].Entries[3]
			e.Basis, e.Sets30d, e.Amount30d = "pending", nil, nil
		}},
		{"proxy 行有套数与金额", func(p *Plan) { p.Measurements[0].Entries[3].Comparison = "proxy" }},
		{"sets_only 行只有套数", func(p *Plan) {
			e := &p.Measurements[0].Entries[3]
			e.Comparison, e.Amount30d = "sets_only", nil
		}},
		{"partial 行是 pending", func(p *Plan) {
			e := &p.Measurements[0].Entries[3]
			e.Comparison, e.Basis, e.Sets30d, e.Amount30d = "partial", "pending", nil, nil
		}},
		{"observed 行的 ends 已过", func(p *Plan) {
			e := &p.Measurements[0].Entries[2]
			e.Basis, e.Starts, e.Ends = "observed", nil, ptr("2020-01-01")
		}},
		{"仅续订档位带实测与推算", func(p *Plan) { p.Tiers[0].Status, p.Tiers[1].Status = "renewal_only", "renewal_only" }},
		// amount_30d 可省略（plan-project-price spec §2.2）
		{"matched 行不带 amount_30d", func(p *Plan) { p.Measurements[0].Entries[3].Amount30d = nil }},
		{"proxy 行不带 amount_30d", func(p *Plan) {
			e := &p.Measurements[0].Entries[3]
			e.Comparison, e.Amount30d = "proxy", nil
		}},
		{"实测与推算各行都不带 amount_30d", func(p *Plan) {
			for i := range p.Measurements[0].Entries {
				p.Measurements[0].Entries[i].Amount30d = nil
			}
			for i := range p.Estimates[0].Entries {
				p.Estimates[0].Entries[i].Amount30d = nil
			}
			p.Measurements[0].Usage = baseUsage()
		}},
		// 9b. 基准用量 usage
		{"带合法 usage", func(p *Plan) { p.Measurements[0].Usage = baseUsage() }},
		{"usage 的 cache_read 为 0", func(p *Plan) {
			p.Measurements[0].Usage = baseUsage()
			p.Measurements[0].Usage[0].CacheRead = 0
		}},
		{"proxy 行的用量记在行自己的模型下", func(p *Plan) {
			proxyRow(p, "proxy")
			p.Measurements[0].Usage = append(baseUsage(), PlanUsage{Model: "minimax-m4-highspeed", Input: 120000, CacheRead: 0, Output: 9000})
		}},
		{"usage 不含 sets_only 行的模型", func(p *Plan) {
			proxyRow(p, "sets_only")
			p.Measurements[0].Usage = baseUsage()
		}},
		{"只有 sets_only 与 pending 行时 usage 为空数组", func(p *Plan) {
			for i := range p.Measurements[0].Entries {
				e := &p.Measurements[0].Entries[i]
				e.Comparison, e.Amount30d = "sets_only", nil
			}
			for i := range p.Estimates[0].Entries {
				e := &p.Estimates[0].Entries[i]
				e.Comparison, e.Amount30d = "sets_only", nil
			}
			p.Measurements[0].Usage = []PlanUsage{}
		}},
		// 9a. 推算
		{"推算镜像 observed 与 conditional 行", func(p *Plan) {
			m, es := p.Measurements[0].Entries, p.Estimates[0].Entries
			m[0].Basis, es[0].Basis = "observed", "observed"
			m[1].Basis, es[1].Basis = "conditional", "conditional"
		}},
		{"锚里的预告、待核行不镜像", func(p *Plan) {
			m := &p.Measurements[0]
			m.Entries = append(m.Entries,
				PlanEntry{Model: "deepseek-flash", Comparison: "matched", State: "调价后", Period: "全天", Basis: "announced",
					Starts: ptr("2027-01-01"), Currency: "CNY", Sets30d: ptr(40.0), Amount30d: ptr(30.0)},
				PlanEntry{Model: "deepseek-flash", Comparison: "partial", State: "待核", Period: "全天", Basis: "pending", Currency: "CNY"})
		}},
		{"锚行 amount_30d 为 null 时推算行也为 null", func(p *Plan) {
			a, es := &p.Measurements[0].Entries[1], &p.Estimates[0].Entries[1]
			a.Comparison, a.Amount30d = "sets_only", nil
			es.Comparison, es.Amount30d = "sets_only", nil
		}},
		{"promo 扣费 until 已过", func(p *Plan) {
			d := p.Deductions[0]
			d.Role, d.Condition, d.Until = "promo", ptr("限时 5 折"), ptr("2020-01-01")
			p.Deductions = append(p.Deductions, d)
		}},
		{"kind 是 tool_membership", func(p *Plan) { p.Kind = "tool_membership" }},
		{"kind 是 app_membership", func(p *Plan) { p.Kind = "app_membership" }},
		{"区域代号不是 cn/global 时不比较 market", func(p *Plan) { p.Access.Endpoints[0].Region = ptr("ap-southeast-1") }},
		{"standard 分档位各一条", func(p *Plan) {
			d := p.Deductions[1]
			d.Tiers = []string{"tencentcloud-general-token-plan-standard"}
			p.Deductions = append(p.Deductions, d)
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := basePlan(t)
			c.edit(&p)
			if err := ValidatePlan(p, nil); err != nil {
				t.Errorf("应通过：%v", err)
			}
		})
	}
}

// TestLoadPlanCrossFile：spec §7 第 11–14 条（跨文件）。
func TestLoadPlanCrossFile(t *testing.T) {
	const (
		id   = "tencentcloud-general-token-plan"
		name = id + ".json"
	)
	raw := string(canonicalPlan(t))
	withProvider := strings.Replace(raw, `"provider": null`, `"provider": "tc-plan"`, 1)
	provider := func(owner string) string {
		return "{\n  \"id\": \"tc-plan\",\n  \"name\": \"TC Plan\",\n  \"url\": null,\n  \"owned_by\": \"" + owner + "\"\n}\n"
	}
	// providerModel 返回以 tc-plan 为供应商、base_url 为 u 的 deepseek-flash 模型
	providerModel := func(u string) string {
		return strings.Replace(modelDoc("deepseek-flash", "x", ""), `"providers": [],`, `"providers": [
    {
      "id": "tc-plan",
      "model": "deepseek-flash",
      "base_url": "`+u+`",
      "endpoints": {
        "chat": "POST /chat/completions"
      },
      "reasoning_param": null
    }
  ],`, 1)
	}
	// 另一个产品：ID 是本产品 ID 的前缀，于是可以写出与本产品相同的档位 ID
	other := strings.Replace(raw, `"id": "`+id+`",`, `"id": "tencentcloud-general-token",`, 1)
	// 基准用量：本产品带 usage；另一个产品 tencentcloud-other-plan（档位 ID 不冲突）按需改题库版本与用量
	withUsage := string(planWithUsage(t))
	otherUsage := func(suite, input string) string {
		doc := strings.ReplaceAll(withUsage, id, "tencentcloud-other-plan")
		doc = strings.Replace(doc, `"suite": "2026-12-15"`, `"suite": "`+suite+`"`, 1)
		return strings.Replace(doc, `"input": 230780`, `"input": `+input, 1)
	}
	cases := []struct {
		name  string
		files map[string]string // 路径 → 内容，覆盖 planFS 的默认文件
		want  string            // 空表示应通过
	}{
		{"全部通过", map[string]string{"plans/" + name: raw}, ""},
		{"引用不存在的厂商", map[string]string{"plans/" + name: strings.Replace(raw, `"owned_by": "tencent"`, `"owned_by": "ghost"`, 1)},
			"plans/" + name + ":5: owned_by：厂商 ghost 不存在"},
		{"引用不存在的供应商", map[string]string{"plans/" + name: withProvider},
			"plans/" + name + ":6: provider：供应商 tc-plan 不存在"},
		{"供应商归属与套餐不同", map[string]string{"plans/" + name: withProvider, "providers/tc-plan.json": provider("x")},
			"provider：供应商 tc-plan 的 owned_by（x）必须与套餐的 owned_by（tencent）相同"},
		{"引用不存在的模型", map[string]string{"plans/" + name: strings.Replace(raw, `"model": "minimax-m4-highspeed"`, `"model": "minimax-m9"`, 1)},
			"models[1].model：模型 minimax-m9 不存在"},
		{"实测行引用不存在的模型", map[string]string{"plans/" + name: strings.ReplaceAll(raw, `"deepseek-flash"`, `"deepseek-ghost"`)},
			"measurements[0].entries[0].model：模型 deepseek-ghost 不存在"},
		{"引用别名", map[string]string{
			"plans/" + name:                    strings.Replace(raw, `"model": "minimax-m4-highspeed"`, `"model": "mm-fast"`, 2),
			"models/minimax-m4-highspeed.json": modelDoc("minimax-m4-highspeed", "x", `"mm-fast"`)},
			"deductions[0].model：mm-fast 是别名，改用规范 ID minimax-m4-highspeed"},
		{"档位 ID 跨文件重复", map[string]string{"plans/" + name: raw, "plans/tencentcloud-general-token.json": other},
			"plans/tencentcloud-general-token.json:31: tiers[0].id：档位 ID " + id + "-lite 全仓库唯一，已出现在 plans/" + name},
		{"档位 ID 等于产品 ID", map[string]string{"plans/" + name: raw,
			"plans/tencentcloud-general-token.json": strings.ReplaceAll(other, id+"-standard", id)},
			"tiers[1].id：档位 ID " + id + " 与产品 plans/" + name + " 的 ID 相同"},
		{"供应商端点在套餐里", map[string]string{"plans/" + name: withProvider, "providers/tc-plan.json": provider("tencent"),
			"models/deepseek-flash.json": providerModel("https://api.example.cn/anthropic")}, ""},
		{"供应商端点不在套餐里", map[string]string{"plans/" + name: withProvider, "providers/tc-plan.json": provider("tencent"),
			"models/deepseek-flash.json": providerModel("https://api.example.cn/v1")},
			"models/deepseek-flash.json:44: providers[0].base_url：tc-plan 是套餐供应商，base_url https://api.example.cn/v1 必须出现在引用它的套餐（plans/" + name + "）的 access.endpoints 中"},
		{"没有套餐引用的供应商不查端点", map[string]string{"plans/" + name: raw, "providers/tc-plan.json": provider("tencent"),
			"models/deepseek-flash.json": providerModel("https://api.example.cn/v1")}, ""},
		// 同一（suite, model）的基准用量在全部文件里相同（plan-project-price spec §2.1 校验 3）
		{"两个文件同题同模型用量相同", map[string]string{"plans/" + name: withUsage,
			"plans/tencentcloud-other-plan.json": otherUsage("2026-12-15", "230780")}, ""},
		{"两个文件同题同模型用量不同", map[string]string{"plans/" + name: withUsage,
			"plans/tencentcloud-other-plan.json": otherUsage("2026-12-15", "230781")},
			"plans/tencentcloud-other-plan.json:231: measurements[0].usage[0]：题库 2026-12-15 下模型 deepseek-flash 的用量（input 230781、cache_read 3674134、output 25140）" +
				"与 plans/" + name + " 的 measurements[0].usage[0]（input 230780、cache_read 3674134、output 25140）不同"},
		{"题库版本不同时用量可以不同", map[string]string{"plans/" + name: withUsage,
			"plans/tencentcloud-other-plan.json": otherUsage("2026-12-01", "230781")}, ""},
		{"一个文件带 usage、另一个省略", map[string]string{"plans/" + name: withUsage,
			"plans/tencentcloud-other-plan.json": strings.ReplaceAll(raw, id, "tencentcloud-other-plan")}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fsys := planFS(nil)
			for p, doc := range c.files {
				fsys[p] = &fstest.MapFile{Data: []byte(doc)}
			}
			_, issues := Load(fsys)
			got := ""
			if issues != nil {
				got = issues.Error()
			}
			if c.want == "" && got != "" || c.want != "" && !strings.Contains(got, c.want) {
				t.Errorf("应报 %q，得到：\n%s", c.want, got)
			}
		})
	}
}
