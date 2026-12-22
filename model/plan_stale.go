package model

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/Owlbay/modelinfo-data/jsonx"
)

// PlanStaleDays 是「目录层待核对」与「待复测」的天数阈值：距今超过这么多天才算（恰好等于不算）。
// 前台的「待复测」标记使用同一个值。
const PlanStaleDays = 45

// StaleKind 是过期提醒的类别（spec §12.6），取值就是报告里的中文名称。
type StaleKind string

const (
	StaleVerify    StaleKind = "目录层待核对" // verified_at 距今超过 days 天
	StaleRemeasure StaleKind = "待复测"    // measurements[].measured_at 距今超过 days 天
	StaleExpired   StaleKind = "活动到期"   // until、实测行的 ends 早于今天，或预告行的 starts 已到
	StaleModelOff  StaleKind = "模型下线"   // 引用的模型 info.status 为 deprecated 或 retired
	StaleMapping   StaleKind = "可补映射"   // model: null 的行现在能对上唯一的模型
	StaleEstimate  StaleKind = "可补推算"   // 档位无实测无推算，却满足推算条件
	StaleShutdown  StaleKind = "模型停用"   // shutdown_date 已早于今天，但 status 仍为 active 或 deprecated
)

// StaleKinds 是各类的固定顺序（报告末行的计数按此顺序）。
var StaleKinds = []StaleKind{StaleVerify, StaleRemeasure, StaleExpired, StaleModelOff, StaleMapping, StaleEstimate, StaleShutdown}

// StaleItem 是一条待处理的过期项，定位方式与 Issue 相同。
type StaleItem struct {
	File string // 相对数据目录的路径，如 plans/x.json
	Line int    // 从 1 开始
	Path string // 字段路径，如 tiers[0].prices[2].until
	Kind StaleKind
	Msg  string // 说明（中文）
}

// String 形如「plans/x.json:31: tiers[0].prices[2].until：活动价已于 … 到期」，与 Issue 的写法一致。
func (s StaleItem) String() string {
	return Issue{File: s.File, Line: s.Line, Path: s.Path, Msg: s.Msg}.String()
}

// StalePlans 报告随日期变化的待处理项（spec §12.6）。它不是校验：只看已通过校验的套餐（ds.Plans），
// 按文件名、行号排序；没有套餐时返回 nil。日期按自然日比较：today 只取年月日，
// verified_at、measured_at 距 today 超过 days 天才报；until 早于 today 才报；
// 实测行 basis 为 policy、conditional、announced 且 ends 的日期早于 today 才报（带时分时只比日期），
// basis 为 announced 且 starts 的日期不晚于 today 时报。
func StalePlans(ds *Dataset, today time.Time, days int) []StaleItem {
	if ds == nil || len(ds.Plans) == 0 {
		return nil
	}
	day := func(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC) }
	now := day(today)
	age := func(s string) (int, bool) {
		d, err := time.Parse("2006-01-02", s)
		if err != nil {
			return 0, false
		}
		return int(now.Sub(d) / (24 * time.Hour)), true
	}

	status := map[string]string{}   // 模型 ID → info.status
	owners := map[string][]string{} // 小写的 ID 或别名 → 规范 ID
	for _, m := range ds.Models {
		status[m.Model.ID] = m.Model.Info.Status
		claim := func(name string) {
			k := strings.ToLower(name)
			if !slices.Contains(owners[k], m.Model.ID) {
				owners[k] = append(owners[k], m.Model.ID)
			}
		}
		claim(m.Model.ID)
		for _, a := range m.Model.Aliases {
			claim(a)
		}
	}

	var out []StaleItem
	for _, pf := range ds.Plans {
		p := pf.Plan
		add := func(at string, kind StaleKind, msg string, args ...any) {
			out = append(out, StaleItem{File: pf.Path, Line: jsonx.Locate(pf.Raw, at), Path: at, Kind: kind, Msg: fmt.Sprintf(msg, args...)})
		}
		expired := func(at string, until *string) {
			if until == nil {
				return
			}
			if n, ok := age(*until); ok && n > 0 {
				add(at, StaleExpired, "活动价已于 %s 到期，去官方页面确认后删除或改期", *until)
			}
		}
		offline := func(at string, id *string) {
			if id == nil {
				return
			}
			if st := status[*id]; st == "deprecated" || st == "retired" {
				add(at, StaleModelOff, "引用的模型 %s 已下线（%s），去套餐的官方页确认是否仍可用", *id, st)
			}
		}
		mapping := func(at, label string, callIDs []string) {
			var ids []string
			for _, name := range append([]string{label}, callIDs...) {
				for _, id := range owners[strings.ToLower(name)] {
					if !slices.Contains(ids, id) {
						ids = append(ids, id)
					}
				}
			}
			if len(ids) == 1 {
				add(at, StaleMapping, "%s 现在可以对上模型 %s，把 model 填成 %s", label, ids[0], ids[0])
			}
		}

		if p.VerifiedAt != nil {
			if n, ok := age(*p.VerifiedAt); ok && n > days {
				add("verified_at", StaleVerify, "目录层已 %d 天未整份核对（%s）", n, *p.VerifiedAt)
			}
		}
		for i, t := range p.Tiers {
			for j, pr := range t.Prices {
				expired(fmt.Sprintf("tiers[%d].prices[%d].until", i, j), pr.Until)
			}
		}
		if p.Models != nil {
			for i, m := range *p.Models {
				at := fmt.Sprintf("models[%d].model", i)
				offline(at, m.Model)
				if m.Model == nil {
					mapping(at, m.Label, m.CallIDs)
				}
			}
		}
		for i, d := range p.Deductions {
			at := fmt.Sprintf("deductions[%d]", i)
			expired(at+".until", d.Until)
			offline(at+".model", d.Model)
			if d.Model == nil {
				mapping(at+".model", d.Label, nil)
			}
		}
		for i, m := range p.Measurements {
			at := fmt.Sprintf("measurements[%d]", i)
			if n, ok := age(m.MeasuredAt); ok && n > days {
				add(at+".measured_at", StaleRemeasure, "实测已 %d 天（%s），待复测", n, m.MeasuredAt)
			}
			for j, e := range m.Entries {
				ea := fmt.Sprintf("%s.entries[%d]", at, j)
				offline(ea+".model", &e.Model)
				row := e.State + " · " + e.Period
				// 只比日期：ends 带时分时，截止当天不报。observed、comparison 的行是对已结束活动的观察或对照，不报。
				if e.Ends != nil && slices.Contains([]string{"policy", "conditional", "announced"}, e.Basis) {
					if n, ok := age(dayOf(*e.Ends)); ok && n > 0 {
						add(ea+".ends", StaleExpired, "实测行「%s」的计费状态已于 %s 结束，回评测库更新计价规则后重新导出（不在这里手改）", row, *e.Ends)
					}
				}
				if e.Starts != nil && e.Basis == "announced" {
					if n, ok := age(dayOf(*e.Starts)); ok && n >= 0 {
						add(ea+".starts", StaleExpired, "实测行「%s」预告的计费状态已于 %s 生效，回评测库更新计价规则后重新导出（不在这里手改）", row, *e.Starts)
					}
				}
			}
		}
		for _, tier := range unestimatedTiers(p) {
			if anchor := suggestAnchor(p, tier.ID); anchor != "" {
				i := slices.IndexFunc(p.Tiers, func(t PlanTier) bool { return t.ID == tier.ID })
				add(fmt.Sprintf("tiers[%d].id", i), StaleEstimate, "档位 %s 没有实测也没有推算，满足推算条件，建议以 %s 为锚", tier.ID, anchor)
			}
		}
	}
	slices.SortStableFunc(out, func(a, b StaleItem) int {
		if c := strings.Compare(a.File, b.File); c != 0 {
			return c
		}
		return a.Line - b.Line
	})
	return out
}

// dayOf 取 YYYY-MM-DD 或 YYYY-MM-DDTHH:MM 的日期部分。
func dayOf(s string) string {
	d, _, _ := strings.Cut(s, "T")
	return d
}

// unestimatedTiers 返回不是 discontinued、既不在 measurements[].tier 也不在 estimates[].tier 的档位。
func unestimatedTiers(p Plan) []PlanTier {
	has := map[string]bool{}
	for _, m := range p.Measurements {
		has[m.Tier] = true
	}
	for _, e := range p.Estimates {
		has[e.Tier] = true
	}
	var out []PlanTier
	for _, t := range p.Tiers {
		if t.Status != "discontinued" && !has[t.ID] {
			out = append(out, t)
		}
	}
	return out
}

// suggestAnchor 在有实测的档位里找满足推算条件（canEstimate，且那一轮至少有一行可镜像）的锚，
// 多个时取 30 天有效额度最接近的一档（比值的对数绝对值 |ln(a/want)| 最小，并列取实测里靠前的）；没有则返回空串。
func suggestAnchor(p Plan, tier string) string {
	want, _, ok := PlanQuota30(planTier(p, tier).Quota)
	if !ok {
		return ""
	}
	best, bestDiff := "", math.Inf(1)
	for _, m := range p.Measurements {
		if canEstimate(p, tier, m.Tier) != nil || len(mirrorRows(&m)) == 0 {
			continue
		}
		a, _, _ := PlanQuota30(planTier(p, m.Tier).Quota)
		if d := math.Abs(math.Log(a / want)); d < bestDiff {
			best, bestDiff = m.Tier, d
		}
	}
	return best
}
