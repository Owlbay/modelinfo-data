package model

import (
	"strings"
	"testing"
)

func withWeights(t *testing.T, weightsJSON string) []byte {
	t.Helper()
	raw := string(sample(t))
	doc := strings.Replace(raw, `"category": "multimodal",`, `"category": "multimodal",
  "weights": `+weightsJSON+`,`, 1)
	if doc == raw {
		t.Fatal("插入 weights 没有生效")
	}
	formatted, err := Format(KindModel, []byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	return formatted
}

func TestWeightsAccepted(t *testing.T) {
	for _, c := range []struct {
		name, json, status string
		license            *string
	}{
		{"开源有协议", `{
    "status": "open",
    "license": "Apache License 2.0"
  }`, "open", ptr("Apache License 2.0")},
		{"开源未写出协议名", `{
    "status": "open",
    "license": null
  }`, "open", nil},
		{"闭源", `{
    "status": "closed",
    "license": null
  }`, "closed", nil},
		{"未知", `{
    "status": "unknown",
    "license": null
  }`, "unknown", nil},
	} {
		raw := withWeights(t, c.json)
		m, _, err := CheckModel(raw, nil)
		if err != nil {
			t.Errorf("%s 应通过：%v\n%s", c.name, err, raw)
			continue
		}
		if m.Weights == nil || m.Weights.Status != c.status {
			t.Errorf("%s：weights = %+v", c.name, m.Weights)
			continue
		}
		if (m.Weights.License == nil) != (c.license == nil) || (c.license != nil && *m.Weights.License != *c.license) {
			t.Errorf("%s：license = %v", c.name, m.Weights.License)
		}
	}
}

func TestWeightsValidation(t *testing.T) {
	base := string(withWeights(t, `{
    "status": "open",
    "license": "Apache License 2.0"
  }`))
	cases := []struct {
		name, from, to, want string
	}{
		{"未知 status", `"status": "open"`, `"status": "opensource"`, "只能是"},
		{"空协议名", `"license": "Apache License 2.0"`, `"license": ""`, "不能为空"},
		{"空白协议名", `"license": "Apache License 2.0"`, `"license": "   "`, "不能为空"},
		{"闭源却写协议", `"status": "open"`, `"status": "closed"`, "必须为 null"},
		{"未知却写协议", `"status": "open"`, `"status": "unknown"`, "必须为 null"},
		{"缺少 license", `,
    "license": "Apache License 2.0"`, ``, "缺少字段 license"},
		{"缺少 status", `"status": "open",
    `, ``, "缺少字段 status"},
		{"未知字段", `"license": "Apache License 2.0"`, `"license": "Apache License 2.0",
    "url": "https://example.com/license"`, "未知字段"},
		{"空对象", `{
    "status": "open",
    "license": "Apache License 2.0"
  }`, `{}`, "缺少字段"},
	}
	for _, c := range cases {
		doc := strings.Replace(base, c.from, c.to, 1)
		if doc == base {
			t.Fatalf("%s：替换没有生效", c.name)
		}
		_, _, err := CheckModel([]byte(doc), nil)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s：得到 %v，应包含 %q", c.name, err, c.want)
		}
	}
}
