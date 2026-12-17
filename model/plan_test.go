package model

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"testing/fstest"
)

// planDoc 是一个合法的套餐文档（取自 spec §2 的例子并补全：两个档位、一条带 tiers 的扣费行、一项推算），
// 键已按标准顺序排列，但缩进不是标准写法；标准格式由 Format 得到。
const planDoc = `{
"id": "tencentcloud-general-token-plan",
"object": "plan",
"name": "腾讯云 通用 Token Plan",
"owned_by": "tencent",
"provider": null,
"kind": "personal",
"market": "cn",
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
  {"tier": "tencentcloud-general-token-plan-lite", "measured_at": "2026-12-17", "method": "2026-12-15",
   "client": "Example CLI 1.0", "period": null, "verification": null, "note": null,
   "entries": [
     {"model": "deepseek-flash", "condition": "峰谷同步", "currency": "CNY", "amount_30d": 39,
      "other_states": [{"condition": "仅原厂闲时", "amount_30d": 20}],
      "scenarios": [{"kind": "promo", "label": "3 折", "amount_30d": 130, "until": "2026-12-31"}],
      "windows": [{"window": "month", "amount": 39, "amount_30d": 39}, {"window": "5h", "amount": 1.5, "amount_30d": 216}],
      "binding": "month", "intervals": 3, "cache_hit_rate": null, "max_change": null,
      "flags": [], "note": "峰谷同步"}
   ]}
],
"estimates": [
  {"tier": "tencentcloud-general-token-plan-standard", "anchor": "tencentcloud-general-token-plan-lite", "basis": "quota_ratio",
   "factor": 2, "note": null, "entries": [{"model": "deepseek-flash", "currency": "CNY", "amount_30d": 78}]}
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
	if e := p.Measurements[0].Entries[0]; e.Intervals == nil || *e.Intervals != 3 || e.Amount30d == nil || *e.Amount30d != 39 {
		t.Errorf("实测行解码不对：%+v", e)
	}
	if p.Estimates[0].Factor != 2 || p.Estimates[0].Entries[0].Amount30d != 78 {
		t.Errorf("推算解码不对：%+v", p.Estimates[0])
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

// planNullModels 返回把 models 与第二个档位的 quota 改成 null 的标准格式文档。
func planNullModels(t *testing.T) []byte {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(planDoc), &m); err != nil {
		t.Fatal(err)
	}
	m["models"] = nil
	m["tiers"].([]any)[1].(map[string]any)["quota"] = nil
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
		{"缺少扣费字段", "      \"role\": \"standard\",\n      \"condition\": \"刊例价\",\n", "      \"condition\": \"刊例价\",\n", "deductions[0]：缺少字段 role"},
		{"未知字段", `"object": "plan",`, `"object": "plan", "seller": "x",`, "seller：未知字段"},
		{"子对象未知字段", `"per_seat": false,`, `"per_seat": false, "monthly": 39,`, "tiers[0].prices[0].monthly：未知字段"},
		{"顺序错", "  \"kind\": \"personal\",\n  \"market\": \"cn\",\n", "  \"market\": \"cn\",\n  \"kind\": \"personal\",\n", "(根)：字段顺序应为"},
		{"类型错：布尔", `"per_seat": false,`, `"per_seat": "no",`, "tiers[0].prices[0].per_seat：应为 true 或 false"},
		{"类型错：数值", `"amount": 39,`, `"amount": "39",`, "tiers[0].prices[0].amount：应为数值"},
		{"类型错：整数", `"intervals": 3,`, `"intervals": 3.5,`, "measurements[0].entries[0].intervals：应为整数"},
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
		`"measurements":[{"entries":[{"windows":[{"window":"month"},{"window":"5h"}]}]}]}`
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
			Entries []struct {
				Windows []struct{ Window string } `json:"windows"`
			} `json:"entries"`
		} `json:"measurements"`
	}
	if err := json.Unmarshal(out, &d); err != nil {
		t.Fatal(err)
	}
	var prices, windows, entryWindows []string
	for _, p := range d.Tiers[0].Prices {
		prices = append(prices, p.Kind+":"+p.Currency)
	}
	for _, w := range d.Tiers[0].Quota.Windows {
		windows = append(windows, w.Window)
	}
	for _, w := range d.Measurements[0].Entries[0].Windows {
		entryWindows = append(entryWindows, w.Window)
	}
	// list 稳定前移；模型价格的 USD 前移不作用于套餐价格（否则 list:USD 会排第一）
	if got := strings.Join(prices, ","); got != "list:CNY,list:USD,auto_renew:CNY,first_month:CNY" {
		t.Errorf("prices：list 应稳定前移，得到 %s", got)
	}
	if got := strings.Join(windows, ","); got != "5h,day,week,month,quarter,year,total" {
		t.Errorf("quota.windows 应按窗口顺序，得到 %s", got)
	}
	if got := strings.Join(entryWindows, ","); got != "month,5h" {
		t.Errorf("实测行的 windows 不应重排，得到 %s", got)
	}
}

func TestPlanFields(t *testing.T) {
	want := "id,object,name,owned_by,provider,kind,market,url,access,tiers,models,deductions,rules,measurements,estimates,verified_at,sources"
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
		"indent.json": strings.Replace(strings.Replace(raw, "tencentcloud-general-token-plan\"", "indent\"", 1), "  \"object\"", "    \"object\"", 1),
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
