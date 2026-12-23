package model

import (
	"regexp"
	"strings"
	"testing"
)

var categoryLine = regexp.MustCompile(`(?m)^  "category": "[^"]*",\n`)

// withoutCategory 去掉样例里的 category，得到加字段之前的旧文件。
func withoutCategory(raw string) string { return categoryLine.ReplaceAllString(raw, "") }

func TestValidateCategory(t *testing.T) {
	raw := withoutCategory(string(sample(t))) // 旧文件：不带 category
	base, _, err := CheckModel([]byte(raw), nil)
	if err != nil || base.Category != nil {
		t.Fatalf("不带 category 的旧文件应通过：%v", err)
	}
	for _, c := range []struct {
		category, in, out string
		ok                bool
	}{
		{"text", "text", "text", true},
		{"text", "text image", "text", false},
		{"text", "text", "text audio", false},
		{"multimodal", "text image", "text", true},
		{"multimodal", "text", "text", false},
		{"multimodal", "text image", "image", false},
		{"image", "text", "image", true},
		{"image", "image", "text", false},
		{"video", "text", "video", true},
		{"video", "video", "text", false},
		{"3d", "image", "3d", true},
		{"3d", "3d", "text", false},
		{"embedding", "text", "embedding", true},
		{"embedding", "text", "text", false},
		{"speech", "audio", "text", true},
		{"speech", "text", "audio", true},
		{"speech", "text", "text", false},
		{"music", "text", "audio", true},
		{"music", "text", "text", false},
		{"decision", "text", "score", true},
		{"decision", "text", "text", true},
		{"decision", "text", "image", false},
		{"ocr", "image", "text", true},
		{"rerank", "text", "score", true},
		{"translation", "text", "text", true},
		{"moderation", "text", "score", true},
		{"world", "text", "video", true},
		{"embodied", "image", "text", true},
	} {
		m := base
		m.Category = &c.category
		m.Modalities = Modalities{Input: strings.Fields(c.in), Output: strings.Fields(c.out)}
		err := Validate(m, nil)
		if c.ok && err != nil {
			t.Errorf("%s %s→%s 应通过：%v", c.category, c.in, c.out, err)
		}
		if !c.ok && (err == nil || !strings.Contains(err.Error(), "category："+c.category+" 要求")) {
			t.Errorf("%s %s→%s 应报模态不符：%v", c.category, c.in, c.out, err)
		}
	}
	for _, v := range []string{"chat", ""} {
		m := base
		m.Category = &v
		if err := Validate(m, nil); err == nil || !strings.Contains(err.Error(), "category：未知取值") {
			t.Errorf("未知分类 %q：%v", v, err)
		}
	}
}

func TestCategoryFormatAndNewFeatures(t *testing.T) {
	raw := withoutCategory(string(sample(t)))
	doc := strings.Replace(raw, `"name": "Qwen3.8-Max",`, `"name": "Qwen3.8-Max",
  "category": "multimodal",`, 1)
	doc = regexp.MustCompile(`"features": \[[^\]]*\]`).ReplaceAllString(doc, `"features": ["web_search", "code_execution", "computer_use", "fine_tuning", "editing", "voice_cloning", "diarization", "timestamps"]`)
	out, err := Format(KindModel, []byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	m, _, err := CheckModel(out, nil)
	if err != nil {
		t.Fatal(err)
	}
	if m.Category == nil || *m.Category != "multimodal" {
		t.Fatalf("category = %v", m.Category)
	}
}

func TestVendorCountry(t *testing.T) {
	const head = `{"id":"x","name":"X","url":"https://x.ai"`
	for _, ok := range []string{`}`, `,"country":"US"}`, `,"country":"HK"}`} {
		if _, err := DecodeVendor([]byte(head + ok)); err != nil {
			t.Errorf("%s 应通过：%v", ok, err)
		}
	}
	for _, bad := range []string{"us", "USA", "UK", "XK", "ZZ", ""} {
		_, err := DecodeVendor([]byte(head + `,"country":"` + bad + `"}`))
		if err == nil || !strings.Contains(err.Error(), "country：") {
			t.Errorf("country %q 应拒绝：%v", bad, err)
		}
	}
	out, err := Format(KindVendor, []byte(`{"country":"US","icon":"x","url":"https://x.ai","name":"X","id":"x"}`))
	if err != nil || !strings.HasSuffix(string(out), "\"icon\": \"x\",\n  \"country\": \"US\"\n}\n") {
		t.Fatalf("Format(vendor) = %s %v", out, err)
	}
}
