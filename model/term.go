package model

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Owlbay/modelinfo-data/jsonx"
)

// 词条（terms/*.json）：一个文件一条大模型圈的黑话或术语，中英文都必填。字段含义见仓库的 docs/fields.md。
// 词条不引用模型或厂商，只通过 related 引用其他词条；来源可以为空，是对「每个数值都能在官方页面找到」的明确例外。
//
// 与其他种类相同：结构体字段的声明顺序就是键的标准顺序，全部字段都必须出现（没有写 null 或空数组）。

// Term 是一条词条的完整数据。
type Term struct {
	ID           string           `json:"id"`
	Term         string           `json:"term"`
	Aliases      []string         `json:"aliases"`
	Category     string           `json:"category"`
	Summary      string           `json:"summary"`
	Body         []string         `json:"body"`
	Example      *string          `json:"example"`
	Related      []string         `json:"related"`
	Sources      []TermSource     `json:"sources"`
	UpdatedAt    string           `json:"updated_at"`
	Translations TermTranslations `json:"translations"`
}

// TermSource 是词条的一个来源；与模型的 Source 不同，不记查阅日期，也不限官方页面。
type TermSource struct {
	Title string `json:"title"`
	URL   string `json:"url"`
}

// TermTranslations 是词条的译文，目前只有英文，必填。
type TermTranslations struct {
	En TermTranslation `json:"en"`
}

// TermTranslation 是一种语言的译文。
type TermTranslation struct {
	Term    string   `json:"term"`
	Summary string   `json:"summary"`
	Body    []string `json:"body"`
	Example *string  `json:"example"`
}

// TermCategories 是词条分类，声明顺序即展示顺序。新增取值时同时更新 schema/term.schema.json 与 docs/fields.md。
var TermCategories = []string{"behavior", "training", "evaluation", "prompting", "agent", "access", "industry"}

// 词条文字的长度上限，按 Unicode 字符计。同时写在 schema/term.schema.json 的 pattern 里（body 段数除外）。
const (
	termSummaryMax   = 60
	termBodyMax      = 200
	termSummaryMaxEn = 160
	termBodyMaxEn    = 500
	termParagraphs   = 3
)

// reMarkup 匹配正文里不该出现的 Markdown（反引号、粗体、链接、行首的标题、列表与引用）与 HTML 标签、注释。
var reMarkup = regexp.MustCompile("(?m)`|\\*\\*|\\[[^\\]]*\\]\\([^)]*\\)|^\\s*(?:#{1,6}|[-*+>]|\\d+\\.)\\s|</?[A-Za-z][^<>]*>|<!--")

// DecodeTerm 严格解析一个词条文档：未知字段、JSON 之后的多余内容都报错（重复键由 CheckTerm 的语法检查报告）。
// 只解码，不校验取值。
func DecodeTerm(data []byte) (Term, error) {
	var t Term
	err := strict(data, &t)
	return t, err
}

// CheckTerm 完整检查一个词条文档：JSON 语法（*SyntaxError）、结构（Shape）、取值规则（ValidateTerm）。
// 通过时返回解析结果与保留键顺序的树；否则 error 为 *SyntaxError 或 Problems。
// 文件名、标准格式与 related 指向的词条是否存在由 Load 检查。
func CheckTerm(raw []byte) (Term, jsonx.Node, error) {
	n, err := parse(raw)
	if err != nil {
		return Term{}, n, err
	}
	if p := Shape(KindTerm, n); p != nil {
		return Term{}, n, p
	}
	t, err := DecodeTerm(raw)
	if err != nil {
		return Term{}, n, Problems{"(根)：" + err.Error()}
	}
	if err := ValidateTerm(t); err != nil {
		return t, n, err
	}
	return t, n, nil
}

// ValidateTerm 检查词条的取值规则。related 指向的词条是否存在由 Load 检查。
func ValidateTerm(t Term) error {
	var p Problems
	add := func(path, msg string, args ...any) { p = append(p, path+"："+fmt.Sprintf(msg, args...)) }

	if !reOwner.MatchString(t.ID) {
		add("id", "只能用小写字母、数字与 -")
	}
	if strings.TrimSpace(t.Term) == "" {
		add("term", "不能为空")
	}
	if t.Aliases == nil {
		add("aliases", "不能为 null，没有时写空数组")
	}
	unique(add, "aliases", t.Aliases)
	for i, a := range t.Aliases {
		at := fmt.Sprintf("aliases[%d]", i)
		switch {
		case strings.TrimSpace(a) == "":
			add(at, "不能为空")
		case a == t.Term:
			add(at, "不能与 term 相同")
		}
	}
	oneOf(add, "category", t.Category, TermCategories)
	termText(add, "", t.Summary, t.Body, t.Example, termSummaryMax, termBodyMax)
	if t.Related == nil {
		add("related", "不能为 null，没有时写空数组")
	}
	unique(add, "related", t.Related)
	if i := slices.Index(t.Related, t.ID); i >= 0 {
		add(fmt.Sprintf("related[%d]", i), "不能指向自己")
	}
	if t.Sources == nil {
		add("sources", "不能为 null，没有时写空数组")
	}
	for i, s := range t.Sources {
		at := fmt.Sprintf("sources[%d]", i)
		if strings.TrimSpace(s.Title) == "" {
			add(at+".title", "不能为空")
		}
		if !isURL(s.URL, "https://") {
			add(at+".url", "必须是 https 网址")
		}
	}
	calendarDate(add, "updated_at", &t.UpdatedAt)

	en := t.Translations.En
	if strings.TrimSpace(en.Term) == "" {
		add("translations.en.term", "不能为空")
	}
	termText(add, "translations.en.", en.Summary, en.Body, en.Example, termSummaryMaxEn, termBodyMaxEn)
	if (t.Example == nil) != (en.Example == nil) {
		add("translations.en.example", "与中文 example 要么都写，要么都为 null")
	}
	if len(p) > 0 {
		return p
	}
	return nil
}

// termText 检查一种语言的 summary、body、example；prefix 是字段路径的前缀（中文为空）。
func termText(add func(string, string, ...any), prefix, summary string, body []string, example *string, summaryMax, bodyMax int) {
	if strings.TrimSpace(summary) == "" {
		add(prefix+"summary", "不能为空")
	}
	if strings.ContainsAny(summary, "\r\n") {
		add(prefix+"summary", "不能换行")
	}
	if n := utf8.RuneCountInString(summary); n > summaryMax {
		add(prefix+"summary", "不能超过 %d 个字符，现在是 %d 个", summaryMax, n)
	}
	if len(body) == 0 || len(body) > termParagraphs {
		add(prefix+"body", "应为 1–%d 段，现在是 %d 段", termParagraphs, len(body))
	}
	for i, s := range body {
		at := fmt.Sprintf("%sbody[%d]", prefix, i)
		if strings.TrimSpace(s) == "" {
			add(at, "不能为空")
		}
		if n := utf8.RuneCountInString(s); n > bodyMax {
			add(at, "每段不能超过 %d 个字符，现在是 %d 个", bodyMax, n)
		}
		if m := reMarkup.FindString(s); m != "" {
			add(at, "只写纯文本，不能含 Markdown 或 HTML（%s）", strings.TrimSpace(m))
		}
	}
	if example != nil && strings.TrimSpace(*example) == "" {
		add(prefix+"example", "不能为空，没有时写 null")
	}
}
