package model

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// termDoc 是一个合法的词条文档（取自 spec §2 的例子并补全），键顺序合法，缩进不标准；标准格式由 Format 得到。
const termDoc = `{
"id": "distillation",
"term": "蒸馏",
"aliases": ["知识蒸馏", "distillation"],
"category": "training",
"summary": "用大模型的输出去训练小模型，让小模型学到接近的本事。",
"body": ["大模型当老师，小模型当学生。", "圈里说某模型「是蒸出来的」，常带贬义。"],
"example": "这模型一开口就自称是别家的，八成是蒸的。",
"related": ["fine-tuning"],
"sources": [{"title": "Distilling the Knowledge in a Neural Network", "url": "https://arxiv.org/abs/1503.02531"}],
"updated_at": "2026-12-24",
"translations": {"en": {"term": "Distillation", "summary": "Training a small model on a large model's outputs.", "body": ["The large model teaches; the small one learns."], "example": "It says it's another model. Probably distilled."}}
}`

// canonicalTerm 返回 termDoc 的标准格式，pairs 是依次替换的（原文, 新文）。
func canonicalTerm(t *testing.T, pairs ...string) []byte {
	t.Helper()
	doc := termDoc
	for i := 0; i < len(pairs); i += 2 {
		next := strings.Replace(doc, pairs[i], pairs[i+1], 1)
		if next == doc {
			t.Fatalf("替换没有生效：%q", pairs[i])
		}
		doc = next
	}
	out, err := Format(KindTerm, []byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestTermFixtureValid(t *testing.T) {
	v, _, err := CheckTerm(canonicalTerm(t))
	if err != nil {
		t.Fatalf("样例应通过：%v", err)
	}
	if v.ID != "distillation" || len(v.Body) != 2 || v.Example == nil || v.Translations.En.Term != "Distillation" || len(v.Sources) != 1 {
		t.Fatalf("解码结果不对：%+v", v)
	}
	want := "id,term,aliases,category,summary,body,example,related,sources,updated_at,translations"
	if got := strings.Join(Fields(KindTerm), ","); got != want {
		t.Errorf("字段顺序：%s", got)
	}
	if KindTerm.Dir() != "terms" || !slices.Contains(Kinds, KindTerm) {
		t.Errorf("目录 %s，Kinds %v", KindTerm.Dir(), Kinds)
	}
}

func TestTermRules(t *testing.T) {
	valid := func(edit func(*Term)) error {
		v, err := DecodeTerm([]byte(termDoc))
		if err != nil {
			t.Fatal(err)
		}
		edit(&v)
		return ValidateTerm(v)
	}
	long := func(n int) string { return strings.Repeat("字", n) }

	// 边界内的写法都接受；长度按 Unicode 字符计，不按字节
	for _, c := range []struct {
		name string
		edit func(*Term)
	}{
		{"可以为空的数组", func(v *Term) { v.Aliases, v.Related, v.Sources = []string{}, []string{}, []TermSource{} }},
		{"中英文 example 同为 null", func(v *Term) { v.Example, v.Translations.En.Example = nil, nil }},
		{"summary 恰好 60 字", func(v *Term) { v.Summary = long(60) }},
		{"body 恰好 3 段、每段 200 字", func(v *Term) { v.Body = []string{long(200), long(200), long(200)} }},
		{"英文 summary 恰好 160 字", func(v *Term) { v.Translations.En.Summary = long(160) }},
		{"英文 body 恰好 3 段、每段 500 字", func(v *Term) { v.Translations.En.Body = []string{long(500), long(500), long(500)} }},
		{"正文里的普通符号", func(v *Term) {
			v.Body = []string{"C# 里 a<b、3 * 4、[注] (见下)、-1、#1 都是普通文字。"}
		}},
		{"来源不限官方页面", func(v *Term) { v.Sources[0].URL = "https://github.com/x/y" }},
	} {
		if err := valid(c.edit); err != nil {
			t.Errorf("%s：应通过，得到 %v", c.name, err)
		}
	}

	for _, c := range []struct {
		name string
		edit func(*Term)
		want string
	}{
		{"id 有大写", func(v *Term) { v.ID = "Distillation" }, "id：只能用小写字母"},
		{"id 有点号", func(v *Term) { v.ID = "a.b" }, "id：只能用小写字母"},
		{"term 为空", func(v *Term) { v.Term = " " }, "term：不能为空"},
		{"aliases 为 null", func(v *Term) { v.Aliases = nil }, "aliases：不能为 null"},
		{"别名为空", func(v *Term) { v.Aliases[1] = "" }, "aliases[1]：不能为空"},
		{"别名重复", func(v *Term) { v.Aliases[1] = v.Aliases[0] }, "aliases：知识蒸馏 重复"},
		{"别名等于 term", func(v *Term) { v.Aliases[1] = v.Term }, "aliases[1]：不能与 term 相同"},
		{"未知分类", func(v *Term) { v.Category = "misc" }, "category：只能是 behavior、training、"},
		{"summary 为空", func(v *Term) { v.Summary = "" }, "summary：不能为空"},
		{"summary 换行", func(v *Term) { v.Summary = "一\n二" }, "summary：不能换行"},
		{"summary 超长", func(v *Term) { v.Summary = long(61) }, "summary：不能超过 60 个字符，现在是 61 个"},
		{"body 没有段落", func(v *Term) { v.Body = []string{} }, "body：应为 1–3 段"},
		{"body 段落过多", func(v *Term) { v.Body = []string{"一", "二", "三", "四"} }, "body：应为 1–3 段，现在是 4 段"},
		{"body 有空段", func(v *Term) { v.Body[1] = "" }, "body[1]：不能为空"},
		{"body 超长", func(v *Term) { v.Body[1] = long(201) }, "body[1]：每段不能超过 200 个字符，现在是 201 个"},
		{"body 含 Markdown 粗体", func(v *Term) { v.Body[0] = "这是**重点**。" }, "body[0]：只写纯文本"},
		{"body 含 Markdown 代码", func(v *Term) { v.Body[0] = "调用 `foo`。" }, "body[0]：只写纯文本"},
		{"body 含 Markdown 链接", func(v *Term) { v.Body[0] = "见[论文](https://x.ai)。" }, "body[0]：只写纯文本"},
		{"body 含 Markdown 标题", func(v *Term) { v.Body[0] = "## 原理" }, "body[0]：只写纯文本"},
		{"body 含 Markdown 列表", func(v *Term) { v.Body[0] = "两种：\n- 甲\n- 乙" }, "body[0]：只写纯文本"},
		{"body 含 HTML", func(v *Term) { v.Body[0] = "一<br>二" }, "body[0]：只写纯文本"},
		{"example 为空串", func(v *Term) { v.Example = ptr("") }, "example：不能为空，没有时写 null"},
		{"related 为 null", func(v *Term) { v.Related = nil }, "related：不能为 null"},
		{"related 重复", func(v *Term) { v.Related = []string{"a", "a"} }, "related：a 重复"},
		{"related 指向自己", func(v *Term) { v.Related = []string{"a", "distillation"} }, "related[1]：不能指向自己"},
		{"sources 为 null", func(v *Term) { v.Sources = nil }, "sources：不能为 null"},
		{"来源标题为空", func(v *Term) { v.Sources[0].Title = "" }, "sources[0].title：不能为空"},
		{"来源不是 https", func(v *Term) { v.Sources[0].URL = "http://arxiv.org/abs/1503.02531" }, "sources[0].url：必须是 https 网址"},
		{"日期格式", func(v *Term) { v.UpdatedAt = "2026/12/24" }, "updated_at：日期格式为 YYYY-MM-DD"},
		{"日期不存在", func(v *Term) { v.UpdatedAt = "2026-02-30" }, "updated_at：不是有效日期"},
		{"英文 term 为空", func(v *Term) { v.Translations.En.Term = "" }, "translations.en.term：不能为空"},
		{"英文 summary 为空", func(v *Term) { v.Translations.En.Summary = "" }, "translations.en.summary：不能为空"},
		{"英文 summary 换行", func(v *Term) { v.Translations.En.Summary = "a\nb" }, "translations.en.summary：不能换行"},
		{"英文 summary 超长", func(v *Term) { v.Translations.En.Summary = long(161) }, "translations.en.summary：不能超过 160 个字符"},
		{"英文 body 没有段落", func(v *Term) { v.Translations.En.Body = nil }, "translations.en.body：应为 1–3 段"},
		{"英文 body 超长", func(v *Term) { v.Translations.En.Body[0] = long(501) }, "translations.en.body[0]：每段不能超过 500 个字符"},
		{"英文 body 含 HTML", func(v *Term) { v.Translations.En.Body[0] = "<b>a</b>" }, "translations.en.body[0]：只写纯文本"},
		{"英文 example 为空串", func(v *Term) { v.Translations.En.Example = ptr("") }, "translations.en.example：不能为空"},
		{"只有中文 example", func(v *Term) { v.Translations.En.Example = nil }, "translations.en.example：与中文 example 要么都写"},
		{"只有英文 example", func(v *Term) { v.Example = nil }, "translations.en.example：与中文 example 要么都写"},
	} {
		if err := valid(c.edit); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s：得到 %v，应包含 %q", c.name, err, c.want)
		}
	}
}

// 结构问题（缺字段、未知字段、顺序、类型）与语法错误由 CheckTerm 报告。
func TestTermShape(t *testing.T) {
	for _, c := range []struct{ name, from, to, want string }{
		{"缺少字段", `"example": "这模型一开口就自称是别家的，八成是蒸的。",`, ``, "缺少字段 example"},
		{"未知字段", `"term": "蒸馏",`, `"term": "蒸馏", "foo": 1,`, "foo：未知字段"},
		{"字段顺序", `"id": "distillation",
"term": "蒸馏",`, `"term": "蒸馏", "id": "distillation",`, "字段顺序应为 id、term"},
		{"数组写成 null", `"related": ["fine-tuning"]`, `"related": null`, "related：应为数组"},
		{"缺 translations.en", `"translations": {"en": {`, `"translations": {"fr": {`, "translations：缺少字段 en"},
		{"多余的译文语言", `"translations": {`, `"translations": {"fr": {}, `, "translations.fr：未知字段"},
		{"译文缺字段", `"term": "Distillation", `, ``, "translations.en：缺少字段 term"},
	} {
		doc := strings.Replace(termDoc, c.from, c.to, 1)
		if doc == termDoc {
			t.Fatalf("%s：替换没有生效", c.name)
		}
		if _, _, err := CheckTerm([]byte(doc)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s：得到 %v，应包含 %q", c.name, err, c.want)
		}
	}
	var se *SyntaxError
	if _, _, err := CheckTerm([]byte("{")); !errors.As(err, &se) {
		t.Errorf("语法错误应为 *SyntaxError，得到 %v", err)
	}
	if _, err := DecodeTerm([]byte(termDoc + "{}")); err == nil {
		t.Error("JSON 之后有多余内容应报错")
	}
}

func TestLoadTerms(t *testing.T) {
	fineTuning := canonicalTerm(t, `"id": "distillation"`, `"id": "fine-tuning"`, `"related": ["fine-tuning"]`, `"related": ["distillation"]`)
	load := func(terms map[string][]byte) (*Dataset, Issues) {
		fsys := fstest.MapFS{
			"vendors/x.json": {Data: []byte(vendorX)},
			"models/a.json":  {Data: []byte(modelDoc("a", "x", ""))},
		}
		for name, raw := range terms {
			fsys["terms/"+name] = &fstest.MapFile{Data: raw}
		}
		return Load(fsys)
	}

	// 没有 terms/ 目录不是错误
	if ds, issues := load(nil); issues != nil || len(ds.Terms) != 0 {
		t.Fatalf("没有 terms/ 时应通过：%v", issues)
	}
	// 可以互相引用；按文件名排序
	ds, issues := load(map[string][]byte{"fine-tuning.json": fineTuning, "distillation.json": canonicalTerm(t)})
	if issues != nil || len(ds.Terms) != 2 || ds.Terms[0].Term.ID != "distillation" || !bytes.Equal(ds.Terms[1].Raw, fineTuning) {
		t.Fatalf("应通过：%v，%d 条", issues, len(ds.Terms))
	}

	for _, c := range []struct {
		name  string
		terms map[string][]byte
		want  []string // 全部问题，顺序相同
	}{
		{"related 指向不存在", map[string][]byte{"distillation.json": canonicalTerm(t)},
			[]string{"terms/distillation.json:16: related[0]：词条 fine-tuning 不存在"}},
		{"related 指向自己", map[string][]byte{"distillation.json": canonicalTerm(t, `["fine-tuning"]`, `["distillation"]`)},
			[]string{"terms/distillation.json:16: related[0]：不能指向自己"}},
		{"被引用的词条有误时只报它自己", map[string][]byte{
			"distillation.json": canonicalTerm(t),
			"fine-tuning.json":  bytes.Replace(fineTuning, []byte(`"training"`), []byte(`"misc"`), 1),
		}, []string{"terms/fine-tuning.json:8: category：只能是 behavior、training、evaluation、prompting、agent、access、industry"}},
		{"文件名与 id 不同", map[string][]byte{"other.json": canonicalTerm(t)},
			[]string{"terms/other.json:2: id：文件名应为 distillation.json（与 id 一致）"}},
	} {
		_, issues := load(c.terms)
		var got []string
		for _, i := range issues {
			got = append(got, i.String())
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s：得到 %q，应为 %q", c.name, got, c.want)
		}
	}
	// 格式不标准照常报告
	if _, issues := load(map[string][]byte{"distillation.json": []byte(termDoc), "fine-tuning.json": fineTuning}); len(issues) != 1 || !strings.Contains(issues[0].Msg, "格式不标准") {
		t.Errorf("应只报格式不标准：%v", issues)
	}
}
