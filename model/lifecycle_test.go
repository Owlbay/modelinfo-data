package model

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOldJSONStillValid(t *testing.T) {
	raw := sample(t)
	m, _, err := CheckModel(raw, nil)
	if err != nil {
		t.Fatalf("旧 JSON 应继续通过：%v", err)
	}
	if m.Info.Lifecycle != nil || m.PriceDetails != nil || m.SnapshotLifecycle != nil {
		t.Fatalf("旧 JSON 不应带出新字段：%+v %+v %+v", m.Info.Lifecycle, m.PriceDetails, m.SnapshotLifecycle)
	}
	out, err := Format(KindModel, raw)
	if err != nil || !bytes.Equal(out, raw) {
		t.Fatalf("旧 JSON 格式化应保持原样")
	}
}

func withNewFields(t *testing.T, extra string) []byte {
	t.Helper()
	raw := string(sample(t))
	// 插在 verified_at 之后、info 结束之前
	from := `"verified_at": "2026-11-12"
  }`
	to := `"verified_at": "2026-11-12",
    "lifecycle": {
      "deprecation_notice_date": "2026-12-01",
      "shutdown_date": "2027-06-01",
      "replacement": ["qwen4-max"],
      "source": "https://docs.modelstudio.console.alibabacloud.com/en/model-studio/qwen3-8-max"
    }
  }`
	doc := strings.Replace(raw, from, to, 1)
	if doc == raw {
		t.Fatal("插入 lifecycle 没有生效")
	}
	if extra != "" {
		doc = strings.Replace(doc, `"aliases": [`, extra+`
  "aliases": [`, 1)
	}
	formatted, err := Format(KindModel, []byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	return formatted
}

func TestLifecycleAndPriceDetailsAccepted(t *testing.T) {
	extra := `"price_details": [
    {
      "currency": "USD",
      "unit": "1M_tokens",
      "amount": 2,
      "charge": "input",
      "modality": "text",
      "condition": "long_context",
      "dimensions": {"min_input_tokens": 128000, "max_input_tokens": 256000},
      "service_tier": "standard",
      "billing_granularity": "token",
      "list": true,
      "valid_from": "2026-08-03",
      "valid_until": "2027-08-03",
      "note": "long context tier"
    },
    {
      "currency": "USD",
      "unit": "1M_bytes",
      "amount": null,
      "charge": "session",
      "condition": "standby"
    }
  ],
  "features": [
    "tools",
    "structured_output",
    "streaming",
    "caching",
    "batch"
  ],
  "info": {`
	raw := string(sample(t))
	doc := strings.Replace(raw, `"features": [
    "tools",
    "structured_output",
    "streaming",
    "caching",
    "batch"
  ],
  "info": {`, extra, 1)
	if doc == raw {
		t.Fatal("插入 price_details 没有生效")
	}
	doc = strings.Replace(doc, `"verified_at": "2026-11-12"
  }`, `"verified_at": "2026-11-12",
    "lifecycle": {
      "deprecation_notice_date": "2026-12-01",
      "shutdown_date": "2027-06-01",
      "replacement": ["qwen4-max"],
      "source": "https://example.com/deprecation"
    }
  }`, 1)
	doc = strings.Replace(doc, `"aliases": [
    "qwen3.8-max-0902",
    "qwen3.8-max-2026-09-02"
  ],`, `"aliases": [
    "qwen3.8-max-0902",
    "qwen3.8-max-2026-09-02"
  ],
  "snapshot_lifecycle": [
    {
      "id": "qwen3.8-max-0902",
      "deprecation_notice_date": "2026-11-01",
      "shutdown_date": "2026-12-01",
      "replacement": ["qwen3.8-max"],
      "source": "https://example.com/snapshots"
    }
  ],`, 1)
	formatted, err := Format(KindModel, []byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	m, _, err := CheckModel(formatted, nil)
	if err != nil {
		t.Fatalf("新字段合法文档应通过：%v\n%s", err, formatted)
	}
	if m.Info.Lifecycle == nil || m.Info.Lifecycle.ShutdownDate == nil || *m.Info.Lifecycle.ShutdownDate != "2027-06-01" {
		t.Fatalf("lifecycle = %+v", m.Info.Lifecycle)
	}
	if len(m.PriceDetails) != 2 || m.PriceDetails[1].Unit != "1M_bytes" || m.PriceDetails[1].Amount != nil {
		t.Fatalf("price_details = %+v", m.PriceDetails)
	}
	if len(m.SnapshotLifecycle) != 1 || m.SnapshotLifecycle[0].ID != "qwen3.8-max-0902" {
		t.Fatalf("snapshot_lifecycle = %+v", m.SnapshotLifecycle)
	}
	// status active 且已填写未来的 shutdown_date 合法
	if m.Info.Status != "active" {
		t.Fatalf("status = %s", m.Info.Status)
	}
}

func TestActiveWithShutdownDateOK(t *testing.T) {
	raw := withNewFields(t, "")
	if _, _, err := CheckModel(raw, nil); err != nil {
		t.Fatalf("active + shutdown_date 应通过普通校验：%v", err)
	}
}

func TestPriceDetailsWhenPricesEmpty(t *testing.T) {
	raw := string(sample(t))
	doc := strings.Replace(raw, `"prices": [
    {
      "currency": "USD",
      "unit": "1M_tokens",
      "input": 2,
      "output": 6,
      "cache_read": 0.17,
      "cache_write": 2.5
    },
    {
      "currency": "CNY",
      "unit": "1M_tokens",
      "input": 12,
      "output": 36,
      "cache_read": null,
      "cache_write": null
    }
  ],`, `"prices": [],
  "price_details": [
    {
      "currency": "USD",
      "unit": "second",
      "amount": 0.06,
      "charge": "session",
      "condition": "active"
    }
  ],`, 1)
	if doc == raw {
		t.Fatal("替换 prices 没有生效")
	}
	formatted, err := Format(KindModel, []byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := CheckModel(formatted, nil); err != nil {
		t.Fatalf("prices 为 [] 时 price_details 应可用：%v\n%s", err, formatted)
	}
}

func TestNewFieldValidation(t *testing.T) {
	base := withNewFields(t, "")
	cases := []struct {
		name, from, to, want string
	}{
		{"日期格式", `"shutdown_date": "2027-06-01"`, `"shutdown_date": "2027/06/01"`, "YYYY-MM-DD"},
		{"无效日历日", `"shutdown_date": "2027-06-01"`, `"shutdown_date": "2027-02-31"`, "不是有效日期"},
		{"通知日晚于停用日", `"deprecation_notice_date": "2026-12-01"`, `"deprecation_notice_date": "2027-07-01"`, "不能晚于 shutdown_date"},
		{"source 不是网址", `"source": "https://docs.modelstudio.console.alibabacloud.com/en/model-studio/qwen3-8-max"`, `"source": "not-a-url"`, "http"},
		{"replacement 重复", `"replacement": [
        "qwen4-max"
      ]`, `"replacement": [
        "qwen4-max",
        "qwen4-max"
      ]`, "重复"},
	}
	for _, c := range cases {
		doc := strings.Replace(string(base), c.from, c.to, 1)
		if doc == string(base) {
			t.Fatalf("%s：替换没有生效", c.name)
		}
		_, _, err := CheckModel([]byte(doc), nil)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s：得到 %v，应包含 %q", c.name, err, c.want)
		}
	}
}

func TestPriceDetailValidation(t *testing.T) {
	raw := string(sample(t))
	insert := `"price_details": [
    {
      "currency": "USD",
      "unit": "1M_tokens",
      "amount": 2,
      "charge": "input"
    }
  ],
  "features": [`
	doc := strings.Replace(raw, `"features": [`, insert, 1)
	if doc == raw {
		t.Fatal("插入 price_details 没有生效")
	}
	formatted, err := Format(KindModel, []byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := CheckModel(formatted, nil); err != nil {
		t.Fatalf("最小 price_details 应通过：%v\n%s", err, formatted)
	}
	base := string(formatted)
	cases := []struct {
		name, from, to, want string
	}{
		{"未知 charge", `"charge": "input"`, `"charge": "prompt"`, "charge"},
		{"未知 modality", `"charge": "input"`, `"charge": "input",
      "modality": "document"`, "modality"},
		{"未知 unit", `"unit": "1M_tokens"`, `"unit": "tokens"`, "unit"},
		{"金额为负", `"amount": 2`, `"amount": -1`, "不能为负"},
		{"condition 非 snake_case", `"charge": "input"`, `"charge": "input",
      "condition": "Long-Context"`, "snake_case"},
		{"未知 service_tier", `"charge": "input"`, `"charge": "input",
      "service_tier": "turbo"`, "service_tier"},
		{"未知 billing_granularity", `"charge": "input"`, `"charge": "input",
      "billing_granularity": "hour"`, "billing_granularity"},
		{"valid_from 晚于 valid_until", `"charge": "input"`, `"charge": "input",
      "valid_from": "2027-02-01",
      "valid_until": "2027-01-01"`, "不能晚于 valid_until"},
		{"modality 空串", `"charge": "input"`, `"charge": "input",
      "modality": ""`, "modality"},
		{"condition 空串", `"charge": "input"`, `"charge": "input",
      "condition": ""`, "snake_case"},
		{"service_tier 空串", `"charge": "input"`, `"charge": "input",
      "service_tier": ""`, "service_tier"},
		{"billing_granularity 空串", `"charge": "input"`, `"charge": "input",
      "billing_granularity": ""`, "billing_granularity"},
		{"缺少 charge", `,
      "charge": "input"`, ``, "缺少字段 charge"},
		{"未知字段", `"charge": "input"`, `"charge": "input",
      "foo": 1`, "未知字段"},
	}
	for _, c := range cases {
		got := strings.Replace(base, c.from, c.to, 1)
		if got == base {
			t.Fatalf("%s：替换没有生效", c.name)
		}
		_, _, err := CheckModel([]byte(got), nil)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s：得到 %v，应包含 %q", c.name, err, c.want)
		}
	}

	dup := strings.Replace(base, `"charge": "input"
    }
  ],`, `"charge": "input"
    },
    {
      "currency": "USD",
      "unit": "1M_tokens",
      "amount": 2,
      "charge": "input"
    }
  ],`, 1)
	if dup == base {
		t.Fatal("构造重复项没有生效")
	}
	if _, _, err := CheckModel([]byte(dup), nil); err == nil || !strings.Contains(err.Error(), "完全重复") {
		t.Errorf("重复明细：得到 %v", err)
	}
}

func TestEmptyAndThirdPartyLifecycleRejected(t *testing.T) {
	m, _, err := CheckModel(sample(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	m.Info.Lifecycle = &Lifecycle{}
	if err := Validate(m, nil); err == nil || !strings.Contains(err.Error(), "空对象") {
		t.Errorf("空 lifecycle：得到 %v", err)
	}
	u := "https://openrouter.ai/models/x"
	m.Info.Lifecycle = &Lifecycle{Source: &u}
	m.SnapshotLifecycle = []SnapshotLifecycle{{ID: "x-2026-01-01", Source: &u}}
	err = Validate(m, nil)
	for _, want := range []string{"info.lifecycle.source", "snapshot_lifecycle[0].source"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("聚合站来源应报 %s，得到 %v", want, err)
		}
	}
}

func TestPriceDetailSameConditionRejected(t *testing.T) {
	m, _, err := CheckModel(sample(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	a, b := 1.0, 2.0
	row := PriceDetail{Currency: "USD", Unit: "minute", Amount: &a, Charge: "session"}
	other := row
	other.Amount = &b
	m.PriceDetails = []PriceDetail{row, other}
	if err := Validate(m, nil); err == nil || !strings.Contains(err.Error(), "计价条件相同") {
		t.Errorf("同条件两个价：得到 %v", err)
	}
}

func TestSnapshotLifecycleValidation(t *testing.T) {
	raw := string(sample(t))
	doc := strings.Replace(raw, `"aliases": [
    "qwen3.8-max-0902",
    "qwen3.8-max-2026-09-02"
  ],`, `"aliases": [
    "qwen3.8-max-0902",
    "qwen3.8-max-2026-09-02"
  ],
  "snapshot_lifecycle": [
    {
      "id": "qwen3.8-max-0902",
      "shutdown_date": "2026-12-01"
    }
  ],`, 1)
	if doc == raw {
		t.Fatal("插入 snapshot_lifecycle 没有生效")
	}
	formatted, err := Format(KindModel, []byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := CheckModel(formatted, nil); err != nil {
		t.Fatalf("合法 snapshot_lifecycle 应通过：%v", err)
	}
	dup := strings.Replace(string(formatted), `"id": "qwen3.8-max-0902",
      "shutdown_date": "2026-12-01"
    }`, `"id": "qwen3.8-max-0902",
      "shutdown_date": "2026-12-01"
    },
    {
      "id": "qwen3.8-max-0902"
    }`, 1)
	if _, _, err := CheckModel([]byte(dup), nil); err == nil || !strings.Contains(err.Error(), "重复") {
		t.Errorf("快照 id 重复应报错：%v", err)
	}
	badDate := strings.Replace(string(formatted), `"shutdown_date": "2026-12-01"`, `"shutdown_date": "12-01-2026"`, 1)
	if _, _, err := CheckModel([]byte(badDate), nil); err == nil || !strings.Contains(err.Error(), "YYYY-MM-DD") {
		t.Errorf("非法日期应报错：%v", err)
	}
}

func TestPricesUnitBytes(t *testing.T) {
	raw := string(sample(t))
	doc := strings.Replace(raw, `"unit": "1M_tokens"`, `"unit": "1M_bytes"`, 1)
	if _, _, err := CheckModel([]byte(doc), nil); err != nil {
		t.Fatalf("prices[].unit 应接受 1M_bytes：%v", err)
	}
}

func TestUnknownLifecycleFieldRejected(t *testing.T) {
	raw := string(withNewFields(t, ""))
	doc := strings.Replace(raw, `"source": "https://docs.modelstudio.console.alibabacloud.com/en/model-studio/qwen3-8-max"`, `"source": "https://docs.modelstudio.console.alibabacloud.com/en/model-studio/qwen3-8-max",
      "foo": 1`, 1)
	if _, _, err := CheckModel([]byte(doc), nil); err == nil || !strings.Contains(err.Error(), "未知字段") {
		t.Errorf("lifecycle 未知字段应拒绝：%v", err)
	}
}

func TestRepoModelsUnchangedByFormat(t *testing.T) {
	files, _ := filepath.Glob(filepath.Join(root, "models", "*.json"))
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		out, err := Format(KindModel, raw)
		if err != nil || !bytes.Equal(out, raw) {
			t.Errorf("%s：加入可省略字段后 Format 不应改写现有文件", f)
		}
	}
}
