package schema

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Owlbay/modelinfo-data/internal/jsonschema"
	"github.com/Owlbay/modelinfo-data/jsonx"
	"github.com/Owlbay/modelinfo-data/model"
)

func load(t *testing.T, k model.Kind) *jsonschema.Schema {
	t.Helper()
	s, err := jsonschema.Parse(For(k))
	if err != nil {
		t.Fatalf("%s.schema.json：%v", k, err)
	}
	return s
}

// 仓库中的每个文件都要通过对应的 schema（Go 校验的结论由 model 包的 TestRepoData 保证）。
func TestRepoDataPassesSchema(t *testing.T) {
	for _, k := range model.Kinds {
		s := load(t, k)
		files, _ := filepath.Glob(filepath.Join("..", k.Dir(), "*.json"))
		if len(files) == 0 && k != model.KindPlan && k != model.KindTerm { // 套餐与词条目录允许暂时为空
			t.Fatalf("%s/ 下没有文件", k.Dir())
		}
		for _, f := range files {
			raw, _ := os.ReadFile(f)
			n, err := jsonx.Parse(raw)
			if err != nil {
				t.Errorf("%s：%v", f, err)
				continue
			}
			for _, e := range s.Validate(n) {
				t.Errorf("%s：%s", f, e)
			}
		}
	}
}

// 可省略的新字段写入后，schema 与 Go 校验都应接受；旧文件零改动仍通过。
func TestOptionalNewFieldsAcceptedByBoth(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "models", "qwen3.8-max.json"))
	if err != nil {
		t.Fatal(err)
	}
	// 先去掉样本自带的顶层 weights，作为旧文件使用，下面再插入
	old := regexp.MustCompile(`(?m)^  "weights": \{\n(?:    .*\n)*  \},\n`).ReplaceAllString(string(raw), "")
	// 核验日期随数据更新，不写死
	doc := regexp.MustCompile(`"verified_at": "[^"]*"\n  }`).ReplaceAllString(old, `"verified_at": "2026-11-12",
    "lifecycle": {
      "shutdown_date": "2027-06-01",
      "source": "https://example.com/deprecation"
    }
  }`)
	doc = strings.Replace(doc, `"features": [`, `"price_details": [
    {
      "currency": "USD",
      "unit": "1M_bytes",
      "amount": 1.5,
      "charge": "input",
      "modality": "file",
      "condition": "batch",
      "dimensions": {"region": "global"},
      "service_tier": "batch",
      "billing_granularity": "byte"
    }
  ],
  "features": [`, 1)
	doc = strings.Replace(doc, `"aliases": [
    "qwen3.8-max-0902",
    "qwen3.8-max-2026-09-02"
  ],`, `"aliases": [
    "qwen3.8-max-0902",
    "qwen3.8-max-2026-09-02"
  ],
  "snapshot_lifecycle": [
    {"id": "qwen3.8-max-0902", "shutdown_date": "2027-01-01"}
  ],`, 1)
	doc = strings.Replace(doc, `"category": "multimodal",`, `"category": "multimodal",
  "weights": {
    "status": "closed",
    "license": null
  },`, 1)
	formatted, err := model.Format(model.KindModel, []byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	n, err := jsonx.Parse(formatted)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range load(t, model.KindModel).Validate(n) {
		t.Errorf("schema：%s", e)
	}
	if _, _, err := model.CheckModel(formatted, nil); err != nil {
		t.Errorf("Go 校验：%v", err)
	}
}

// 分类、新功能标签与厂商国家写入后，schema 与 Go 校验都应接受；写错时都应拒绝。
func TestTaxonomyFieldsBoth(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "models", "qwen3.8-max.json"))
	if err != nil {
		t.Fatal(err)
	}
	check := func(category, feature string) (schemaErrs []string, goErr error) {
		doc := regexp.MustCompile(`(?m)^  "category": "[^"]*",\n`).ReplaceAllString(string(raw), "")
		doc = strings.Replace(doc, `"name": "Qwen3.8-Max",`, `"name": "Qwen3.8-Max", "category": `+category+`,`, 1)
		doc = regexp.MustCompile(`"features": \[[^\]]*\]`).ReplaceAllString(doc, `"features": [`+feature+`]`)
		formatted, err := model.Format(model.KindModel, []byte(doc))
		if err != nil {
			t.Fatal(err)
		}
		n, err := jsonx.Parse(formatted)
		if err != nil {
			t.Fatal(err)
		}
		_, _, goErr = model.CheckModel(formatted, nil)
		return load(t, model.KindModel).Validate(n), goErr
	}
	if errs, err := check(`"multimodal"`, `"web_search"`); len(errs) > 0 || err != nil {
		t.Errorf("应接受：schema %v，Go %v", errs, err)
	}
	for _, c := range [][2]string{{`"chat"`, `"web_search"`}, {`""`, `"web_search"`}, {`"multimodal"`, `"search"`}} {
		if errs, err := check(c[0], c[1]); len(errs) == 0 || err == nil {
			t.Errorf("%v 应拒绝：schema %v，Go %v", c, errs, err)
		}
	}

	s := load(t, model.KindVendor)
	for _, c := range []struct {
		country string
		ok      bool
	}{{`"CN"`, true}, {`"cn"`, false}, {`"CHN"`, false}, {`""`, false}} {
		doc := []byte(`{"id": "x", "name": "X", "url": "https://x.ai", "country": ` + c.country + `}`)
		n, err := jsonx.Parse(doc)
		if err != nil {
			t.Fatal(err)
		}
		errs := s.Validate(n)
		_, goErr := model.DecodeVendor(doc)
		if (len(errs) == 0) != c.ok || (goErr == nil) != c.ok {
			t.Errorf("country %s：schema %v，Go %v", c.country, errs, goErr)
		}
	}
}

// 改坏的文档应同时被 schema 与 Go 校验拒绝。
func TestBrokenDocsRejectedByBoth(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "models", "qwen3.8-max.json"))
	if err != nil {
		t.Fatal(err)
	}
	s := load(t, model.KindModel)
	cases := []struct{ name, from, to string }{
		{"缺少字段", "  \"name\": \"Qwen3.8-Max\",\n", ""},
		{"未知字段", `"object": "model",`, `"object": "model", "foo": 1,`},
		{"object 取值", `"object": "model"`, `"object": "models"`},
		{"ID 大写", `"id": "qwen3.8-max"`, `"id": "Qwen3.8-max"`},
		{"未知接口类型", `"chat",`, `"chatty",`},
		{"上下文为 0", `"context": 1000000`, `"context": 0`},
		{"上下文为小数", `"context": 1000000`, `"context": 1.5`},
		{"价格为负", `"input": 2,`, `"input": -2,`},
		{"币种小写", `"currency": "USD"`, `"currency": "usd"`},
		{"未知单位", `"unit": "1M_tokens"`, `"unit": "tokens"`},
		{"未知状态", `"status": "active"`, `"status": "live"`},
		{"日期格式", `"verified_at": "20`, `"verified_at": "20/`}, // 不写死具体日期，模型被重新核实后仍然有效
		{"数组写成 null", `"features": [`, `"features": null, "x": [`},
		{"端点格式", `"POST /compatible-mode/v1/chat/completions"`, `"/compatible-mode/v1/chat/completions"`},
		{"未知译文语言", `"zh": {`, `"fr": {`},
		{"来源不是 https", `"url": "https://docs.modelstudio`, `"url": "http://docs.modelstudio`},
		{"别名重复", `"qwen3.8-max-2026-09-02"`, `"qwen3.8-max-0902"`},
	}
	for _, c := range cases {
		doc := strings.Replace(string(raw), c.from, c.to, 1)
		if doc == string(raw) {
			t.Fatalf("%s：替换没有生效", c.name)
		}
		n, err := jsonx.Parse([]byte(doc))
		if err != nil {
			t.Fatalf("%s：%v", c.name, err)
		}
		if errs := s.Validate(n); len(errs) == 0 {
			t.Errorf("%s：schema 应拒绝", c.name)
		}
		if _, _, err := model.CheckModel([]byte(doc), nil); err == nil {
			t.Errorf("%s：Go 校验应拒绝", c.name)
		}
	}
}

// schema 的字段、必填项与 Go 结构体一一对应：没有 omitempty 的字段必填，所有对象不允许额外字段。
func TestSchemaMatchesGoTypes(t *testing.T) {
	for _, c := range []struct {
		k model.Kind
		t reflect.Type
	}{
		{model.KindModel, reflect.TypeFor[model.Model]()},
		{model.KindVendor, reflect.TypeFor[model.Vendor]()},
		{model.KindProvider, reflect.TypeFor[model.ProviderInfo]()},
		{model.KindPlan, reflect.TypeFor[model.Plan]()},
		{model.KindTerm, reflect.TypeFor[model.Term]()},
	} {
		t.Run(string(c.k), func(t *testing.T) {
			s := load(t, c.k)
			compare(t, s, s.Root(), c.t, string(c.k))
		})
	}
}

func compare(t *testing.T, s *jsonschema.Schema, sc jsonx.Node, ty reflect.Type, at string) {
	t.Helper()
	if ref, ok := sc.Get("$ref"); ok {
		sc, _ = s.Resolve(ref.S)
	}
	if ty.Kind() == reflect.Pointer {
		ty = ty.Elem()
	}
	switch ty.Kind() {
	case reflect.Struct:
		props, _ := sc.Get("properties")
		req, _ := sc.Get("required")
		extra, ok := sc.Get("additionalProperties")
		if !ok || extra.Kind != jsonx.Bool || extra.B {
			t.Errorf("%s：应设 additionalProperties: false", at)
		}
		var fields, required, reqSchema []string
		for i := range ty.NumField() {
			f := ty.Field(i)
			name, opts, _ := strings.Cut(f.Tag.Get("json"), ",")
			fields = append(fields, name)
			if !strings.Contains(opts, "omitempty") {
				required = append(required, name)
			}
			ps, ok := props.Get(name)
			if !ok {
				t.Errorf("%s：schema 缺少字段 %s", at, name)
				continue
			}
			compare(t, s, ps, f.Type, at+"."+name)
		}
		for _, r := range req.Items {
			reqSchema = append(reqSchema, r.S)
		}
		if !slices.Equal(props.Keys, fields) {
			t.Errorf("%s：schema 字段 %v，Go 字段 %v（顺序也应一致，便于对照）", at, props.Keys, fields)
		}
		if !slices.Equal(reqSchema, required) {
			t.Errorf("%s：schema 必填 %v，Go 必填 %v", at, reqSchema, required)
		}
	case reflect.Slice:
		if items, ok := sc.Get("items"); ok {
			compare(t, s, items, ty.Elem(), at+"[]")
		}
	case reflect.Map:
		if extra, ok := sc.Get("additionalProperties"); ok && extra.Kind == jsonx.Object {
			compare(t, s, extra, ty.Elem(), at+".*")
		}
	}
}

// schema 中的枚举与 Go 的取值列表相同。
func TestSchemaEnums(t *testing.T) {
	for _, c := range []struct {
		k     model.Kind
		cases []enumCase
	}{
		{model.KindModel, []enumCase{
			{"#/definitions/apiType", model.APITypes},
			{"#/definitions/modality", model.ModalityIn},
			{"#/definitions/feature", model.Features},
			{"#/definitions/category", model.Categories},
			{"#/definitions/price/properties/unit", model.Units},
			{"#/definitions/priceDetail/properties/unit", model.Units},
			{"#/definitions/priceDetail/properties/charge", model.PriceCharges},
			{"#/definitions/priceDetail/properties/modality", model.PriceModalities},
			{"#/definitions/priceDetail/properties/service_tier", model.PriceServiceTiers},
			{"#/definitions/priceDetail/properties/billing_granularity", model.PriceBillingGranularities},
			{"#/properties/info/properties/status", model.Statuses},
			{"#/definitions/weightStatus", model.WeightStatuses},
			{"#/properties/translations/propertyNames", model.Langs},
		}},
		{model.KindPlan, []enumCase{
			{"#/properties/kind", model.PlanKinds},
			{"#/properties/market", model.PlanMarkets},
			{"#/properties/use", model.PlanUses},
			{"#/definitions/tier/properties/status", model.PlanTierStatuses},
			{"#/definitions/price/properties/kind", model.PlanPriceKinds},
			{"#/definitions/price/properties/period", model.PlanPeriods},
			{"#/definitions/tier/properties/quota/properties/unit", model.PlanQuotaUnits},
			{"#/definitions/tier/properties/quota/properties/windows/items/properties/window", model.PlanWindows},
			{"#/definitions/endpoint/properties/protocol", model.APITypes},
			{"#/definitions/plan_model/properties/capabilities/items", model.PlanCapabilities},
			{"#/definitions/plan_model/properties/evidence", model.PlanEvidence},
			{"#/definitions/deduction/properties/per", model.Units},
			{"#/definitions/deduction/properties/role", model.PlanRoles},
			{"#/definitions/entry/properties/comparison", model.PlanComparisons},
			{"#/definitions/entry/properties/basis", model.PlanBases},
			{"#/definitions/estimate/properties/basis", model.PlanEstimateBases},
		}},
		{model.KindTerm, []enumCase{
			{"#/properties/category", model.TermCategories},
		}},
	} {
		t.Run(string(c.k), func(t *testing.T) {
			s := load(t, c.k)
			for _, e := range c.cases {
				n, err := s.Resolve(e.path)
				if err != nil {
					t.Errorf("%s：%v", e.path, err)
					continue
				}
				en, _ := n.Get("enum")
				var got []string
				for _, it := range en.Items {
					if it.Kind == jsonx.String { // protocol 的枚举里另有 null
						got = append(got, it.S)
					}
				}
				if !slices.Equal(got, e.want) {
					t.Errorf("%s：schema %v，Go %v", e.path, got, e.want)
				}
			}
		})
	}
}

type enumCase struct {
	path string
	want []string
}

// 套餐的内联夹具（不读 plans/）：一份有效文档，及其上的坏例子。
const planFixture = `{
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
   "prices": [{"kind": "list", "currency": "CNY", "amount": 39, "period": "month", "per_seat": false, "condition": null, "until": null}],
   "quota": {"unit": "credit", "label": "积分", "approximate": false, "windows": [{"window": "month", "amount": 780}]}},
  {"id": "tencentcloud-general-token-plan-standard", "name": "Standard", "status": "on_sale",
   "prices": [{"kind": "list", "currency": "CNY", "amount": 79, "period": "month", "per_seat": false, "condition": null, "until": null}],
   "quota": {"unit": "credit", "label": "积分", "approximate": false, "windows": [{"window": "month", "amount": 1560}]}}
],
"models": [
  {"model": "minimax-m4-highspeed", "label": "MiniMax-M4-Highspeed", "call_ids": ["minimax-m4-highspeed"], "tiers": [], "capabilities": ["text"],
   "evidence": "official_doc", "source": "https://cloud.tencent.com/document/product/1823/133811"}
],
"deductions": [
  {"model": "minimax-m4-highspeed", "label": "MiniMax-M4-Highspeed", "per": "1M_tokens", "tiers": [], "role": "standard",
   "condition": "刊例价", "until": null, "input": 200, "output": 800, "cache_read": 12, "cache_write": null, "amount": null}
],
"rules": ["每月 1 日重置积分"],
"measurements": [
  {"tier": "tencentcloud-general-token-plan-lite", "measured_at": "2026-12-16", "suite": "2026-12-15", "method": "2026-12-18",
   "entries": [
     {"model": "deepseek-flash", "comparison": "matched", "state": "限时三折", "period": "高峰", "basis": "policy",
      "starts": "2026-12-15", "ends": "2026-12-31T12:00", "gift": false, "caveat": null, "currency": "CNY", "sets_30d": 179.76},
     {"model": "deepseek-flash", "comparison": "partial", "state": "待核", "period": "全天", "basis": "pending",
      "starts": null, "ends": null, "gift": false, "caveat": null, "currency": "CNY", "sets_30d": null}
   ],
   "usage": [{"model": "deepseek-flash", "input": 230780, "cache_read": 3674134, "output": 25140}]}
],
"estimates": [
  {"tier": "tencentcloud-general-token-plan-standard", "anchor": "tencentcloud-general-token-plan-lite", "basis": "quota_ratio",
   "factor": 2, "note": null, "entries": [
     {"model": "deepseek-flash", "comparison": "matched", "state": "限时三折", "period": "高峰", "basis": "policy",
      "starts": "2026-12-15", "ends": "2026-12-31T12:00", "gift": false, "caveat": null, "currency": "CNY", "sets_30d": 359.52}
   ]}
],
"verified_at": "2026-12-17",
"sources": [
  {"title": "腾讯云：个人及Hy积分价", "url": "https://cloud.tencent.com/document/product/1823/133811", "retrieved_at": "2026-12-15"}
]
}`

func TestPlanFixtureAccepted(t *testing.T) {
	n, err := jsonx.Parse([]byte(planFixture))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range load(t, model.KindPlan).Validate(n) {
		t.Errorf("schema：%s", e)
	}
	if _, _, err := model.CheckPlan([]byte(planFixture), nil); err != nil {
		t.Errorf("Go 校验：%v", err)
	}
}

// 样例的合法变体：schema 与 Go 校验都接受。
func TestPlanVariantsAccepted(t *testing.T) {
	s := load(t, model.KindPlan)
	for _, c := range []struct{ name, from, to string }{
		{"usage 的 cache_read 为 0", `"cache_read": 3674134`, `"cache_read": 0`},
	} {
		doc := strings.Replace(planFixture, c.from, c.to, 1)
		if doc == planFixture {
			t.Fatalf("%s：替换没有生效", c.name)
		}
		n, err := jsonx.Parse([]byte(doc))
		if err != nil {
			t.Fatalf("%s：%v", c.name, err)
		}
		for _, e := range s.Validate(n) {
			t.Errorf("%s：schema：%s", c.name, e)
		}
		if _, _, err := model.CheckPlan([]byte(doc), nil); err != nil {
			t.Errorf("%s：Go 校验：%v", c.name, err)
		}
	}
}

// 套餐的坏文档应同时被 schema 与 Go 校验拒绝。
func TestBrokenPlansRejectedByBoth(t *testing.T) {
	s := load(t, model.KindPlan)
	cases := []struct{ name, from, to string }{
		{"缺少字段", `"market": "cn",`, ``},
		{"未知字段", `"object": "plan",`, `"object": "plan", "foo": 1,`},
		{"object 取值", `"object": "plan"`, `"object": "plans"`},
		{"ID 大写", `"id": "tencentcloud-general-token-plan",`, `"id": "Tencentcloud-general-token-plan",`},
		{"套餐类型", `"kind": "personal"`, `"kind": "solo"`},
		{"站点", `"market": "cn"`, `"market": "eu"`},
		{"用途缺失", `"use": "coding",`, ``},
		{"用途非法", `"use": "coding"`, `"use": "gaming"`},
		{"档位状态", `"status": "on_sale"`, `"status": "live"`},
		{"价格形态", `"kind": "list"`, `"kind": "sale"`},
		{"价格为负", `"amount": 39`, `"amount": -39`},
		{"付款周期", `"period": "month", "per_seat"`, `"period": "week", "per_seat"`},
		{"额度单位", `"unit": "credit"`, `"unit": "points"`},
		{"额度窗口", `"window": "month"`, `"window": "fortnight"`},
		{"额度窗口为空", `"windows": [{"window": "month", "amount": 780}]`, `"windows": []`},
		{"接入协议", `"protocol": "messages"`, `"protocol": "msg"`},
		{"端点不是 https", `"base_url": "https://api`, `"base_url": "http://api`},
		{"模型证据", `"evidence": "official_doc"`, `"evidence": "hearsay"`},
		{"扣费单位", `"per": "1M_tokens"`, `"per": "tokens"`},
		{"扣费 role 取值", `"role": "standard"`, `"role": "default"`},
		{"扣费缺 role", `"role": "standard",`, ``},
		{"扣费 tiers 为 null", `"tiers": [], "role"`, `"tiers": null, "role"`},
		{"扣费 until 格式", `"until": null, "input"`, `"until": "2026/12/31", "input"`},
		{"verified_at 格式", `"verified_at": "2026-12-17"`, `"verified_at": "17/12/2026"`},
		{"实测缺 suite", `"suite": "2026-12-15", `, ``},
		{"实测旧字段", `"suite": "2026-12-15",`, `"suite": "2026-12-15", "note": null,`},
		{"实测行旧字段", `"gift": false,`, `"gift": false, "windows": [],`},
		{"实测行缺 basis", `"basis": "policy",`, ``},
		{"comparison 取值", `"comparison": "matched"`, `"comparison": "exact"`},
		{"实测行 basis 取值", `"basis": "policy"`, `"basis": "official"`},
		{"starts 写法", `"starts": "2026-12-15"`, `"starts": "2026/12/15"`},
		{"ends 带秒", `"ends": "2026-12-31T12:00"`, `"ends": "2026-12-31T12:00:00"`},
		{"gift 类型", `"gift": false`, `"gift": "no"`},
		{"套数为 0", `"sets_30d": 179.76`, `"sets_30d": 0`},
		{"state 为空", `"state": "限时三折"`, `"state": ""`},
		{"实测缺 usage", `],
   "usage": [{"model": "deepseek-flash", "input": 230780, "cache_read": 3674134, "output": 25140}]}`, `]}`},
		{"usage 为 null", `"usage": [`, `"usage": null, "x": [`},
		{"usage input 为小数", `"input": 230780`, `"input": 230780.5`},
		{"usage input 为 0", `"input": 230780`, `"input": 0`},
		{"usage cache_read 为负", `"cache_read": 3674134`, `"cache_read": -1`},
		{"usage output 为字符串", `"output": 25140`, `"output": "25140"`},
		{"usage 缺 output", `, "output": 25140`, ``},
		{"usage 未知字段", `"output": 25140`, `"output": 25140, "cache_write": 0`},
		{"usage 模型 ID 大写", `"usage": [{"model": "deepseek-flash"`, `"usage": [{"model": "DeepSeek-Flash"`},
		{"推算 basis 取值", `"basis": "quota_ratio"`, `"basis": "ratio"`},
		{"推算行旧写法", `"factor": 2, "note": null, "entries": [
     {"model": "deepseek-flash", "comparison": "matched", "state": "限时三折", "period": "高峰", "basis": "policy",
      "starts": "2026-12-15", "ends": "2026-12-31T12:00", "gift": false, "caveat": null, "currency": "CNY", "sets_30d": 359.52}`,
			`"factor": 2, "note": null, "entries": [{"model": "deepseek-flash", "currency": "CNY", "sets_30d": 359.52}`},
		{"来源为空", `"sources": [
  {"title": "腾讯云：个人及Hy积分价", "url": "https://cloud.tencent.com/document/product/1823/133811", "retrieved_at": "2026-12-15"}
]`, `"sources": []`},
	}
	for _, c := range cases {
		doc := strings.Replace(planFixture, c.from, c.to, 1)
		if doc == planFixture {
			t.Fatalf("%s：替换没有生效", c.name)
		}
		n, err := jsonx.Parse([]byte(doc))
		if err != nil {
			t.Fatalf("%s：%v", c.name, err)
		}
		if errs := s.Validate(n); len(errs) == 0 {
			t.Errorf("%s：schema 应拒绝", c.name)
		}
		if _, _, err := model.CheckPlan([]byte(doc), nil); err == nil {
			t.Errorf("%s：Go 校验应拒绝", c.name)
		}
	}
}

// 词条的内联夹具（不读 terms/）：一份有效文档，及其上的坏例子。
const termFixture = `{
"id": "distillation",
"term": "蒸馏",
"aliases": ["知识蒸馏", "distillation"],
"category": "training",
"summary": "用大模型的输出去训练小模型。",
"body": ["大模型当老师，小模型当学生。"],
"example": "八成是蒸的。",
"related": ["fine-tuning"],
"sources": [{"title": "Distilling the Knowledge in a Neural Network", "url": "https://arxiv.org/abs/1503.02531"}],
"updated_at": "2026-12-24",
"translations": {"en": {"term": "Distillation", "summary": "Training a small model on a large one.", "body": ["The large model teaches."], "example": "Probably distilled."}}
}`

// 词条的合法写法两边都接受（含恰好到上限的长度），坏文档两边都拒绝。
func TestTermsBoth(t *testing.T) {
	s := load(t, model.KindTerm)
	zh := func(n int) string { return strings.Repeat("字", n) }
	const (
		summary, enSummary = `"summary": "用大模型的输出去训练小模型。"`, `"summary": "Training a small model on a large one."`
		body, enBody       = `"body": ["大模型当老师，小模型当学生。"]`, `"body": ["The large model teaches."]`
	)
	cases := []struct {
		name, from, to string
		ok             bool
	}{
		{"原样", "", "", true},
		{"空数组", `"related": ["fine-tuning"]`, `"related": []`, true},
		{"summary 60 字", summary, `"summary": "` + zh(60) + `"`, true},
		{"body 200 字", body, `"body": ["` + zh(200) + `"]`, true},
		{"英文 summary 160 字", enSummary, `"summary": "` + zh(160) + `"`, true},
		{"英文 body 500 字", enBody, `"body": ["` + zh(500) + `"]`, true},

		{"缺少字段", `"term": "蒸馏",`, ``, false},
		{"未知字段", `"term": "蒸馏",`, `"term": "蒸馏", "foo": 1,`, false},
		{"ID 大写", `"id": "distillation"`, `"id": "Distillation"`, false},
		{"term 为空", `"term": "蒸馏"`, `"term": ""`, false},
		{"别名重复", `"知识蒸馏", "distillation"`, `"知识蒸馏", "知识蒸馏"`, false},
		{"分类取值", `"category": "training"`, `"category": "misc"`, false},
		{"summary 换行", summary, `"summary": "一\n二"`, false},
		{"summary 61 字", summary, `"summary": "` + zh(61) + `"`, false},
		{"body 为空", body, `"body": []`, false},
		{"body 201 字", body, `"body": ["` + zh(201) + `"]`, false},
		{"example 为空串", `"example": "八成是蒸的。"`, `"example": ""`, false},
		{"related 重复", `["fine-tuning"]`, `["fine-tuning", "fine-tuning"]`, false},
		{"来源不是 https", `"url": "https://`, `"url": "http://`, false},
		{"来源有多余字段", `"title": "Dis`, `"retrieved_at": "2026-12-24", "title": "Dis`, false},
		{"日期格式", `"2026-12-24"`, `"2026/12/24"`, false},
		{"缺 translations.en", `"translations": {"en": {`, `"translations": {"fr": {`, false},
		{"译文缺字段", `"term": "Distillation", `, ``, false},
		{"英文 summary 161 字", enSummary, `"summary": "` + zh(161) + `"`, false},
		{"英文 body 501 字", enBody, `"body": ["` + zh(501) + `"]`, false},
	}
	for _, c := range cases {
		doc := strings.Replace(termFixture, c.from, c.to, 1)
		if c.from != "" && doc == termFixture {
			t.Fatalf("%s：替换没有生效", c.name)
		}
		n, err := jsonx.Parse([]byte(doc))
		if err != nil {
			t.Fatalf("%s：%v", c.name, err)
		}
		errs := s.Validate(n)
		_, _, goErr := model.CheckTerm([]byte(doc))
		if (len(errs) == 0) != c.ok || (goErr == nil) != c.ok {
			t.Errorf("%s：schema %v，Go %v，应接受 = %v", c.name, errs, goErr, c.ok)
		}
	}
}
