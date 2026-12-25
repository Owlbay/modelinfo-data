package model

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// root 是数据仓库根目录（含 vendors/、providers/、models/）。
const root = ".."

// 仓库中的全部数据必须通过校验（语法、结构、取值、引用、别名、文件名、标准格式）。
func TestRepoData(t *testing.T) {
	ds, issues := LoadDir(root)
	for _, i := range issues {
		t.Error(i)
	}
	if len(ds.Models) < 1000 || len(ds.Vendors) == 0 || len(ds.Providers) == 0 {
		t.Fatalf("数据过少：%d 个模型、%d 个厂商、%d 个供应商", len(ds.Models), len(ds.Vendors), len(ds.Providers))
	}
	// 标准格式是 Format 的不动点
	var noWeights []string
	for _, f := range ds.Models {
		out, err := Format(KindModel, f.Raw)
		if err != nil || !bytes.Equal(out, f.Raw) {
			t.Errorf("%s：不是标准格式", f.Path)
		}
		// category、weights 在格式里可省略（兼容旧数据），仓库内的模型都必须有
		m, _, err := Decode(f.Raw)
		if err != nil || m.Category == nil {
			t.Errorf("%s：缺少 category", f.Path)
		}
		if err != nil || m.Weights == nil {
			noWeights = append(noWeights, strings.TrimSuffix(filepath.Base(f.Path), ".json"))
		}
	}
	if len(noWeights) > 0 {
		t.Errorf("%d 个模型缺少 weights：%s", len(noWeights), strings.Join(noWeights, "、"))
	}
}

func sample(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, "models", "qwen3.8-max.json"))
	if err != nil {
		t.Fatal(err)
	}
	// 去掉顶层 weights：样本用作不带该字段的旧数据，需要时由 withWeights 插入
	raw = regexp.MustCompile(`(?m)^  "weights": \{\n(?:    .*\n)*  \},\n`).ReplaceAll(raw, nil)
	// 核验日期随数据更新，统一成固定值，测试里的文本替换才不受影响
	return regexp.MustCompile(`"verified_at": "[^"]*"`).ReplaceAll(raw, []byte(`"verified_at": "2026-11-12"`))
}

func TestValidateRules(t *testing.T) {
	raw := sample(t)
	base, _, err := Decode(raw)
	if err != nil || Validate(base, nil) != nil {
		t.Fatalf("样例应通过校验：%v %v", err, Validate(base, nil))
	}
	f := func(v float64) *float64 { return &v }
	reg := func(names map[string][]string) *Registry {
		return &Registry{Vendors: map[string]bool{"alibaba": true}, Providers: map[string]bool{"alibaba": true}, Names: names}
	}
	cases := []struct {
		name string
		edit func(m *Model)
		reg  *Registry
		want string
	}{
		{"prices 为 null", func(m *Model) { m.Prices = nil }, nil, "prices"},
		{"价格为负", func(m *Model) { m.Prices[0].Input = f(-1) }, nil, "prices[0]"},
		{"币种重复", func(m *Model) { m.Prices[1].Currency = "USD" }, nil, "重复"},
		{"USD 不在第一项", func(m *Model) { m.Prices[0].Currency, m.Prices[1].Currency = "CNY", "USD" }, nil, "prices[1]：USD 必须排在第一项"},
		{"供应商价格 USD 不在第一项", func(m *Model) {
			ps := []Price{m.Prices[1], m.Prices[0]}
			ps[0].Currency, ps[1].Currency = "CNY", "USD"
			m.Providers[0].Prices = &ps
		}, nil, "providers[0].prices[1]：USD 必须排在第一项"},
		{"接口类型不在 api.types", func(m *Model) { m.API.Types = []string{"chat"} }, nil, "api.types"},
		{"发布日与 created 不一致", func(m *Model) { m.Info.ReleaseDate = ptr("2020-01-01") }, nil, "created"},
		{"输出大于上下文", func(m *Model) { m.Limits.Output = ptr(int64(1 << 40)) }, nil, "context"},
		{"厂商不存在", func(m *Model) { m.OwnedBy = "nobody" }, reg(nil), "厂商 nobody 不存在"},
		{"供应商不存在", func(m *Model) { m.Providers[0].ID = "nobody" }, reg(nil), "供应商 nobody 不存在"},
		{"简介为 null 却有译文", func(m *Model) { m.Info.Description = nil }, nil, "info.description 为 null"},
		{"别名等于自身", func(m *Model) { m.Aliases = append(m.Aliases, m.ID) }, nil, "自身 ID"},
		{"别名重复", func(m *Model) { m.Aliases = append(m.Aliases, m.Aliases[0]) }, nil, "aliases"},
		{"别名被其他模型使用", func(m *Model) {}, reg(map[string][]string{"qwen3.8-max-0902": {"qwen3.8-max", "other"}}), "已被模型 other 使用"},
		{"ID 是其他模型的别名", func(m *Model) {}, reg(map[string][]string{"qwen3.8-max": {"qwen3.8-max", "other"}}), "已是模型 other 的别名"},
		{"第三方聚合站来源", func(m *Model) { m.Sources[0].URL = "https://openrouter.ai/qwen/qwen3.8-max" }, nil, "第三方聚合站"},
		{"SDK 目录来源", func(m *Model) { m.Sources[0].URL = "https://models.dev/api.json" }, nil, "models.dev 是第三方聚合站"},
		{"代码托管来源", func(m *Model) { m.Sources[0].URL = "https://github.com/openai/openai-node" }, nil, "github.com 不是官方文档"},
		{"第一条来源不是详情页", func(m *Model) { m.Info.Docs = ptr("https://example.com/other") }, nil, "sources[0].url：第一条来源必须是模型详情页"},
	}
	for _, c := range cases {
		m, _, _ := Decode(raw)
		c.edit(&m)
		err := Validate(m, c.reg)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s：得到 %v，应包含 %q", c.name, err, c.want)
		}
	}
}

func ptr[T any](v T) *T { return &v }

func TestShape(t *testing.T) {
	raw := string(sample(t))
	cases := []struct {
		name, from, to, want string
	}{
		{"缺少字段", `"created": 1785715200,`, ``, "缺少字段 created"},
		{"未知字段", `"object": "model",`, `"object": "model", "foo": 1,`, "foo：未知字段"},
		{"字段顺序", `"object": "model",
  "created": 1785715200,`, `"created": 1785715200,
  "object": "model",`, "字段顺序应为 id、object、created"},
		{"数组写成 null", `"efforts": [
      "low",
      "medium",
      "xhigh"
    ]`, `"efforts": null`, "reasoning.efforts：应为数组"},
		{"对象写成 null", `"limits": {`, `"limits": null, "x": {`, "limits：应为对象"},
		{"整数写成小数", `"context": 1000000,`, `"context": 1000000.5,`, "limits.context：应为整数"},
		{"provider 缺 reasoning_param", `"reasoning_param": "reasoning_effort",`, ``, "providers[0]：缺少字段 reasoning_param"},
	}
	for _, c := range cases {
		doc := strings.Replace(raw, c.from, c.to, 1)
		if doc == raw {
			t.Fatalf("%s：替换没有生效", c.name)
		}
		_, _, err := CheckModel([]byte(doc), nil)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s：得到 %v，应包含 %q", c.name, err, c.want)
		}
	}
}

func TestFormat(t *testing.T) {
	raw := sample(t)
	// 打乱顺序、压缩、改数值写法后，Format 应还原为原文
	messy := strings.Replace(string(raw), `"object": "model",
  "created": 1785715200,`, `"created": 1785715200,
  "object": "model",`, 1)
	messy = strings.Replace(messy, `"input": 2,`, `"input": 2.0,`, 1)
	messy = strings.ReplaceAll(messy, "\n  ", "\n\t")
	out, err := Format(KindModel, []byte(messy))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out, raw) {
		t.Fatalf("Format 应还原标准格式，得到：\n%s", out)
	}
	// endpoints 等 map 的键保持原顺序
	v, err := Format(KindVendor, []byte(`{"icon":"x","url":"https://x.ai","name":"X","id":"x"}`))
	if err != nil || string(v) != "{\n  \"id\": \"x\",\n  \"name\": \"X\",\n  \"url\": \"https://x.ai\",\n  \"icon\": \"x\"\n}\n" {
		t.Fatalf("Format(vendor) = %s %v", v, err)
	}
}

func TestFields(t *testing.T) {
	want := "id,object,created,owned_by,name,category,weights,api,limits,modalities,reasoning,prices,price_details,features,info,providers,aliases,snapshot_lifecycle,translations,sources"
	if got := strings.Join(Fields(KindModel), ","); got != want {
		t.Fatalf("模型字段顺序：%s", got)
	}
}

func TestFormatUSDFirst(t *testing.T) {
	raw := `{"prices":[{"currency":"CNY","unit":"1M_tokens"},{"currency":"EUR","unit":"1M_tokens"},{"currency":"USD","unit":"1M_tokens"}],` +
		`"providers":[{"prices":[{"currency":"CNY","unit":"1M_tokens"},{"currency":"USD","unit":"1M_tokens"}]}]}`
	out, err := Format(KindModel, []byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	var d struct {
		Prices    []Price `json:"prices"`
		Providers []struct {
			Prices []Price `json:"prices"`
		} `json:"providers"`
	}
	if err := json.Unmarshal(out, &d); err != nil {
		t.Fatal(err)
	}
	cur := func(ps []Price) string {
		var s []string
		for _, p := range ps {
			s = append(s, p.Currency)
		}
		return strings.Join(s, ",")
	}
	if got := cur(d.Prices); got != "USD,CNY,EUR" {
		t.Errorf("模型级 prices 顺序 = %s", got)
	}
	if got := cur(d.Providers[0].Prices); got != "USD,CNY" {
		t.Errorf("providers[].prices 顺序 = %s", got)
	}
}
