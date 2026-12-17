package model

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/Owlbay/modelinfo-data/jsonx"
)

// 套餐枚举字段的取值范围。新增取值时同时更新 schema/plan.schema.json 与 docs/fields.md。
// 接入协议 access.endpoints[].protocol 用 APITypes，扣费 deductions[].per 用 Units。
var (
	PlanKinds         = []string{"personal", "team", "addon", "tool_membership", "app_membership"}
	PlanMarkets       = []string{"cn", "global"}
	PlanTierStatuses  = []string{"on_sale", "renewal_only", "discontinued"} // 也是 tiers 的分段顺序
	PlanPriceKinds    = []string{"list", "auto_renew", "first_month", "first_purchase", "new_customer", "campaign"}
	PlanPeriods       = []string{"month", "quarter", "year", "once"}
	PlanQuotaUnits    = []string{"credit", "token", "request", "currency", "relative"}
	PlanWindows       = planWindows // quota.windows[].window，也是标准顺序
	PlanEntryWindows  = []string{"5h", "week", "month"}
	PlanCapabilities  = []string{"text", "reasoning", "vision", "image_generation", "video_generation", "audio", "3d", "embedding"}
	PlanEvidence      = []string{"official_doc", "official_api", "client", "measured"}
	PlanRoles         = []string{"standard", "promo", "variant"}
	PlanBases         = []string{"quota_ratio"}
	PlanScenarioKinds = []string{"bonus", "offpeak", "promo"}
	PlanFlags         = []string{"trial", "estimate", "load_dependent", "unstable", "missing_window"}
)

// recalcHint 附在推算与复算不符的错误末尾。
const recalcHint = "，运行 go run ./cmd/check --fix 重算"

// ValidatePlan 检查套餐的取值规则（spec §7 第 2–10 条）。reg 不为 nil 时另查引用（第 11–12 条：
// 厂商、供应商存在且归属一致，模型引用是规范 ID）。档位 ID 全仓库唯一与供应商端点一致（第 13–14 条）由 Load 检查。
// 随日期变化的条件（活动价过期、实测或核对过旧）不在这里检查，见 StalePlans。
func ValidatePlan(p Plan, reg *Registry) error {
	var pr Problems
	add := func(path, msg string, args ...any) { pr = append(pr, path+"："+fmt.Sprintf(msg, args...)) }

	// 2. 基本字段与枚举
	if !reOwner.MatchString(p.ID) {
		add("id", "只能用小写字母、数字与 -")
	}
	if p.Object != "plan" {
		add("object", "必须是 plan")
	}
	if strings.TrimSpace(p.Name) == "" {
		add("name", "不能为空")
	}
	if !reOwner.MatchString(p.OwnedBy) {
		add("owned_by", "只能用小写字母、数字与 -")
	}
	if p.Provider != nil && !reOwner.MatchString(*p.Provider) {
		add("provider", "只能用小写字母、数字与 -")
	}
	oneOf(add, "kind", p.Kind, PlanKinds)
	// 3b. 站点
	oneOf(add, "market", p.Market, PlanMarkets)
	if p.URL != nil && !isURL(*p.URL, "https://") {
		add("url", "必须是 https 网址")
	}

	tierIDs := planAccess(add, p)
	planTiers(add, p)
	planModels(add, p, tierIDs)
	planDeductions(add, p, tierIDs)
	measured := planMeasurements(add, p, tierIDs)
	planEstimates(add, p, tierIDs, measured)

	if p.Rules == nil {
		add("rules", "不能为 null，没有时写空数组")
	}
	for i, r := range p.Rules {
		if strings.TrimSpace(r) == "" {
			add(fmt.Sprintf("rules[%d]", i), "不能为空")
		}
	}

	// 10. 来源
	if p.VerifiedAt == nil {
		add("verified_at", "不能为 null：对照官方页面整份核对后写核对日期")
	}
	date(add, "verified_at", p.VerifiedAt)
	if len(p.Sources) == 0 {
		add("sources", "至少一条官方来源")
	}
	for i, s := range p.Sources {
		path := fmt.Sprintf("sources[%d]", i)
		if !isURL(s.URL, "https://") {
			add(path+".url", "必须是 https 网址")
		} else if h := thirdParty(s.URL); h != "" {
			add(path+".url", "%s 是第三方聚合站，来源必须是出售方的官方页面", h)
		}
		date(add, path+".retrieved_at", &s.RetrievedAt)
	}

	if reg != nil {
		planRefs(add, p, reg)
	}
	if len(pr) > 0 {
		return pr
	}
	return nil
}

// planAccess 检查接入（第 3b、6 条），并返回本文件的档位 ID 集合（供其余规则引用）。
func planAccess(add func(string, string, ...any), p Plan) map[string]bool {
	a := p.Access
	seen := map[string]bool{}
	for i, e := range a.Endpoints {
		at := fmt.Sprintf("access.endpoints[%d]", i)
		if !isURL(e.BaseURL, "https://", "wss://") {
			add(at+".base_url", "必须以 https:// 或 wss:// 开头")
		}
		if e.Protocol != nil {
			oneOf(add, at+".protocol", *e.Protocol, APITypes)
		}
		if e.Region != nil && slices.Contains(PlanMarkets, *e.Region) && *e.Region != p.Market {
			add(at+".region", "%s 与产品的 market（%s）不符", *e.Region, p.Market)
		}
		key := strOrNull(e.Region) + "\x00" + strOrNull(e.Protocol) + "\x00" + e.BaseURL
		if seen[key] {
			add(at, "(region, protocol, base_url) 重复")
		}
		seen[key] = true
	}
	for _, f := range []struct {
		name string
		v    *string
	}{{"api_key_url", a.APIKeyURL}, {"docs_url", a.DocsURL}, {"usage_url", a.UsageURL}} {
		if f.v != nil && !isURL(*f.v, "https://") {
			add("access."+f.name, "必须是 https 网址")
		}
	}
	tools := map[string]bool{}
	for i, t := range a.Tools {
		at := fmt.Sprintf("access.tools[%d]", i)
		if strings.TrimSpace(t.Name) == "" {
			add(at+".name", "不能为空")
		} else if tools[t.Name] {
			add(at+".name", "%s 重复", t.Name)
		}
		tools[t.Name] = true
		if !isURL(t.URL, "https://") {
			add(at+".url", "必须是 https 网址")
		}
	}

	ids := map[string]bool{}
	for _, t := range p.Tiers {
		ids[t.ID] = true
	}
	return ids
}

// planTiers 检查档位、价格与额度（第 3、3a、4、5 条）。
func planTiers(add func(string, string, ...any), p Plan) {
	if len(p.Tiers) == 0 {
		add("tiers", "至少一项")
	}
	ids, names := map[string]bool{}, map[string]bool{}
	lastStatus := 0
	for i, t := range p.Tiers {
		at := fmt.Sprintf("tiers[%d]", i)
		switch {
		case !reOwner.MatchString(t.ID):
			add(at+".id", "只能用小写字母、数字与 -")
		case !strings.HasPrefix(t.ID, p.ID+"-") || t.ID == p.ID+"-":
			add(at+".id", "必须以产品 ID 加 - 开头（%s-…）", p.ID)
		case ids[t.ID]:
			add(at+".id", "%s 重复", t.ID)
		}
		ids[t.ID] = true
		if strings.TrimSpace(t.Name) == "" {
			add(at+".name", "不能为空")
		} else if names[t.Name] {
			add(at+".name", "%s 重复（同名的旧档位写「%s（旧版）」）", t.Name, t.Name)
		}
		names[t.Name] = true
		if s := slices.Index(PlanTierStatuses, t.Status); s < 0 {
			add(at+".status", "只能是 %s", strings.Join(PlanTierStatuses, "、"))
		} else {
			if s < lastStatus {
				add(at+".status", "档位按 %s 的顺序分段，%s 不能排在 %s 之后", strings.Join(PlanTierStatuses, "、"), t.Status, PlanTierStatuses[lastStatus])
			}
			lastStatus = max(lastStatus, s)
		}
		planPrices(add, at+".prices", t.Prices)
		if t.Quota != nil {
			planQuota(add, at+".quota", *t.Quota)
		}
	}
}

// planPrices 检查一个档位的价格形态（第 4 条）。
func planPrices(add func(string, string, ...any), path string, ps []PlanPrice) {
	if ps == nil {
		add(path, "不能为 null，没有公开价时写空数组")
	}
	seen, lists := map[string]bool{}, map[string]bool{}
	nonList := false
	for i, pr := range ps {
		at := fmt.Sprintf("%s[%d]", path, i)
		oneOf(add, at+".kind", pr.Kind, PlanPriceKinds)
		if !reCurrency.MatchString(pr.Currency) {
			add(at+".currency", "三位大写币种代码")
		}
		if pr.Amount < 0 {
			add(at+".amount", "不能为负")
		}
		oneOf(add, at+".period", pr.Period, PlanPeriods)
		if pr.Condition != nil && strings.TrimSpace(*pr.Condition) == "" {
			add(at+".condition", "不能为空字符串，没有时写 null")
		}
		date(add, at+".until", pr.Until)
		key := fmt.Sprintf("%s\x00%s\x00%s\x00%t\x00%s", pr.Kind, pr.Currency, pr.Period, pr.PerSeat, strOrNull(pr.Condition))
		if seen[key] {
			add(at, "同一 (kind, currency, period, per_seat, condition) 只能出现一次")
		}
		seen[key] = true
		switch pr.Kind {
		case "list":
			if pr.Condition != nil {
				add(at+".condition", "标价不能有条件")
			}
			if pr.Until != nil {
				add(at+".until", "标价不能有截止日")
			}
			k := fmt.Sprintf("%s\x00%s\x00%t", pr.Currency, pr.Period, pr.PerSeat)
			if lists[k] {
				add(at, "同一 (currency, period, per_seat) 只能有一个标价")
			}
			lists[k] = true
			if nonList {
				add(at, "标价必须排在其他价格形态之前")
			}
		case "campaign":
			if pr.Condition == nil && pr.Until == nil {
				add(at, "活动价的 condition 与 until 不能同时为 null（官方都没写时 condition 写「官方未写明条件与期限」）")
			}
		}
		if pr.Kind != "list" {
			nonList = true
		}
	}
}

// planQuota 检查额度（第 5 条）。
func planQuota(add func(string, string, ...any), path string, q PlanQuota) {
	oneOf(add, path+".unit", q.Unit, PlanQuotaUnits)
	if strings.TrimSpace(q.Label) == "" {
		add(path+".label", "不能为空")
	}
	if len(q.Windows) == 0 {
		add(path+".windows", "至少一项")
	}
	seen := map[string]bool{}
	last := -1
	for i, w := range q.Windows {
		at := fmt.Sprintf("%s.windows[%d]", path, i)
		r := slices.Index(planWindows, w.Window)
		switch {
		case r < 0:
			add(at+".window", "只能是 %s", strings.Join(planWindows, "、"))
		case seen[w.Window]:
			add(at+".window", "%s 重复", w.Window)
		case r < last:
			add(at+".window", "窗口按 %s 的顺序排列", strings.Join(planWindows, "、"))
		}
		seen[w.Window] = true
		last = max(last, r)
		if w.Amount < 0 {
			add(at+".amount", "不能为负")
		}
	}
}

// planModels 检查可用模型（第 7 条）。
func planModels(add func(string, string, ...any), p Plan, tierIDs map[string]bool) {
	if p.Models == nil {
		return
	}
	sources := map[string]bool{}
	for _, s := range p.Sources {
		sources[s.URL] = true
	}
	seen := map[string]bool{}
	for i, m := range *p.Models {
		at := fmt.Sprintf("models[%d]", i)
		if m.Model != nil && !reID.MatchString(*m.Model) {
			add(at+".model", "模型 ID 格式不对")
		}
		if strings.TrimSpace(m.Label) == "" {
			add(at+".label", "不能为空")
		}
		if m.CallIDs == nil {
			add(at+".call_ids", "不能为 null，未知时写空数组")
		}
		tiersKey := "null"
		if m.Tiers != nil {
			tierRefs(add, at+".tiers", *m.Tiers, tierIDs)
			tiersKey = "[" + strings.Join(*m.Tiers, "\x00") + "]"
		}
		key := m.Label + "\x01" + strings.Join(m.CallIDs, "\x00") + "\x01" + tiersKey
		if seen[key] {
			add(at, "同一 (label, call_ids, tiers) 只能出现一次")
		}
		seen[key] = true
		if m.Capabilities == nil {
			add(at+".capabilities", "不能为 null，未标注时写空数组")
		}
		enum(add, at+".capabilities", m.Capabilities, PlanCapabilities)
		oneOf(add, at+".evidence", m.Evidence, PlanEvidence)
		if m.Evidence != "measured" {
			switch {
			case m.Source == nil:
				add(at+".source", "不能为 null（evidence 为 measured 时才写 null）")
			case !sources[*m.Source]:
				add(at+".source", "必须是本文件 sources 中的某个 url")
			}
			continue
		}
		if m.Source != nil {
			add(at+".source", "evidence 为 measured 时必须为 null")
		}
		if m.Model == nil {
			add(at+".model", "evidence 为 measured 时不能为 null")
			continue
		}
		found := false
		if m.Tiers != nil {
			for _, ms := range p.Measurements {
				if slices.Contains(*m.Tiers, ms.Tier) && anchorEntry(&ms, *m.Model) != nil {
					found = true
					break
				}
			}
		}
		if !found {
			add(at+".evidence", "measured 要求 measurements 中有 tiers 所列档位的、模型为 %s 的实测行", *m.Model)
		}
	}
}

// planDeductions 检查扣费单价（第 8 条）。
func planDeductions(add func(string, string, ...any), p Plan, tierIDs map[string]bool) {
	if p.Deductions == nil {
		add("deductions", "不能为 null，没有扣费表时写空数组")
	}
	seen := map[string]bool{}
	// standard 覆盖：(label, per) → 档位 ID（"" 表示全部档位）→ 第一条覆盖它的下标
	standard := map[string]map[string]int{}
	for i, d := range p.Deductions {
		at := fmt.Sprintf("deductions[%d]", i)
		if d.Model != nil && !reID.MatchString(*d.Model) {
			add(at+".model", "模型 ID 格式不对")
		}
		if strings.TrimSpace(d.Label) == "" {
			add(at+".label", "不能为空")
		}
		oneOf(add, at+".per", d.Per, Units)
		tierRefs(add, at+".tiers", d.Tiers, tierIDs)
		unique(add, at+".tiers", d.Tiers)
		oneOf(add, at+".role", d.Role, PlanRoles)
		if d.Condition != nil && strings.TrimSpace(*d.Condition) == "" {
			add(at+".condition", "不能为空字符串，没有时写 null")
		}
		if d.Until != nil && d.Role != "promo" {
			add(at+".until", "只有 role 为 promo 的扣费能有截止日")
		}
		date(add, at+".until", d.Until)
		values := []struct {
			name string
			v    *float64
		}{{"input", d.Input}, {"output", d.Output}, {"cache_read", d.CacheRead}, {"cache_write", d.CacheWrite}, {"amount", d.Amount}}
		has := false
		for _, f := range values {
			if f.v == nil {
				continue
			}
			has = true
			if *f.v < 0 {
				add(at+"."+f.name, "不能为负")
			}
		}
		if !has {
			add(at, "input、output、cache_read、cache_write、amount 至少一项不为 null")
		}
		if d.Per == "1M_tokens" && d.Amount != nil {
			add(at+".amount", "per 为 1M_tokens 时用 input、output、cache_read、cache_write，amount 写 null")
		}
		tiers := slices.Clone(d.Tiers)
		slices.Sort(tiers)
		key := strings.Join([]string{d.Label, d.Per, strings.Join(tiers, ","), d.Role, strOrNull(d.Condition)}, "\x00")
		if seen[key] {
			add(at, "同一 (label, per, tiers, role, condition) 只能出现一次")
		}
		seen[key] = true

		if d.Role != "standard" {
			continue
		}
		lp := d.Label + "\x00" + d.Per
		if standard[lp] == nil {
			standard[lp] = map[string]int{}
		}
		cover := standard[lp]
		if len(d.Tiers) == 0 {
			if len(cover) > 0 {
				add(at+".role", "同一 (label, per) 下每个档位至多一条 standard，deductions[%d] 已覆盖部分档位", firstOf(cover))
			}
			if _, ok := cover[""]; !ok {
				cover[""] = i
			}
			continue
		}
		for _, t := range d.Tiers {
			prev, dup := cover[t]
			if all, ok := cover[""]; ok {
				prev, dup = all, true
			}
			if dup {
				add(at+".role", "同一 (label, per) 下档位 %s 已被 deductions[%d] 的 standard 覆盖", t, prev)
				break
			}
		}
		for _, t := range d.Tiers {
			if _, ok := cover[t]; !ok {
				cover[t] = i
			}
		}
	}
}

// firstOf 返回 map 里最小的值（最早覆盖的下标），让错误信息稳定。
func firstOf(m map[string]int) int {
	first := math.MaxInt
	for _, v := range m {
		first = min(first, v)
	}
	return first
}

// planMeasurements 检查实测（第 3a、9 条），返回有实测的档位集合。
func planMeasurements(add func(string, string, ...any), p Plan, tierIDs map[string]bool) map[string]bool {
	if p.Measurements == nil {
		add("measurements", "不能为 null，没有实测时写空数组")
	}
	measured := map[string]bool{}
	for i, m := range p.Measurements {
		at := fmt.Sprintf("measurements[%d]", i)
		switch {
		case !tierIDs[m.Tier]:
			add(at+".tier", "档位 %s 不在本文件 tiers 中", m.Tier)
		case measured[m.Tier]:
			add(at+".tier", "档位 %s 重复（每个档位只保留最近一轮）", m.Tier)
		case planTier(p, m.Tier).Status == "discontinued":
			add(at+".tier", "档位 %s 已停售，删除它的实测", m.Tier)
		}
		measured[m.Tier] = true
		date(add, at+".measured_at", &m.MeasuredAt)
		date(add, at+".method", &m.Method)
		if len(m.Entries) == 0 {
			add(at+".entries", "至少一项")
		}
		models := map[string]bool{}
		for j, e := range m.Entries {
			ep := fmt.Sprintf("%s.entries[%d]", at, j)
			if !reID.MatchString(e.Model) {
				add(ep+".model", "模型 ID 格式不对")
			} else if models[e.Model] {
				add(ep+".model", "%s 重复", e.Model)
			}
			models[e.Model] = true
			planEntry(add, ep, e)
		}
	}
	return measured
}

// planEntry 检查一行实测（第 9 条）。
func planEntry(add func(string, string, ...any), path string, e PlanEntry) {
	if e.Condition != nil && strings.TrimSpace(*e.Condition) == "" {
		add(path+".condition", "不能为空字符串，不分状态时写 null")
	}
	if !reCurrency.MatchString(e.Currency) {
		add(path+".currency", "三位大写币种代码")
	}
	money(add, path+".amount_30d", e.Amount30d)
	for i, s := range e.OtherStates {
		at := fmt.Sprintf("%s.other_states[%d]", path, i)
		if strings.TrimSpace(s.Condition) == "" {
			add(at+".condition", "不能为空")
		}
		money(add, at+".amount_30d", s.Amount30d)
	}
	for i, s := range e.Scenarios {
		at := fmt.Sprintf("%s.scenarios[%d]", path, i)
		oneOf(add, at+".kind", s.Kind, PlanScenarioKinds)
		money(add, at+".amount_30d", s.Amount30d)
		date(add, at+".until", s.Until)
	}
	windows := map[string]PlanEntryWindow{}
	for i, w := range e.Windows {
		at := fmt.Sprintf("%s.windows[%d]", path, i)
		if !slices.Contains(PlanEntryWindows, w.Window) {
			add(at+".window", "只能是 %s", strings.Join(PlanEntryWindows, "、"))
		} else if _, dup := windows[w.Window]; dup {
			add(at+".window", "%s 重复", w.Window)
		}
		windows[w.Window] = w
		money(add, at+".amount", w.Amount)
		money(add, at+".amount_30d", w.Amount30d)
	}
	if e.Binding != nil {
		w, ok := windows[*e.Binding]
		switch {
		case !ok:
			add(path+".binding", "%s 不在该行的 windows 中", *e.Binding)
		case !samePtr(w.Amount30d, e.Amount30d):
			add(path+".binding", "windows 中 %s 的 amount_30d 必须等于该行的 amount_30d", *e.Binding)
		}
	}
	for _, f := range []struct {
		name string
		v    *float64
	}{{"cache_hit_rate", e.CacheHitRate}, {"max_change", e.MaxChange}} {
		if f.v != nil && (*f.v < 0 || *f.v > 1) {
			add(path+"."+f.name, "必须在 0–1 之间")
		}
	}
	enum(add, path+".flags", e.Flags, PlanFlags)
	if slices.Contains(e.Flags, "missing_window") != (e.Amount30d == nil) {
		add(path+".amount_30d", "带 missing_window 标记时为 null，否则不能为 null")
	}
}

// planEstimates 检查推算（第 3a、9a 条）。
func planEstimates(add func(string, string, ...any), p Plan, tierIDs, measured map[string]bool) {
	if p.Estimates == nil {
		add("estimates", "不能为 null，没有推算时写空数组")
	}
	seen := map[string]bool{}
	for i, e := range p.Estimates {
		at := fmt.Sprintf("estimates[%d]", i)
		tierOK := false
		switch {
		case !tierIDs[e.Tier]:
			add(at+".tier", "档位 %s 不在本文件 tiers 中", e.Tier)
		case seen[e.Tier]:
			add(at+".tier", "档位 %s 重复", e.Tier)
		case measured[e.Tier]:
			add(at+".tier", "档位 %s 已有实测，删除这一项推算（实测优先）", e.Tier)
		case planTier(p, e.Tier).Status == "discontinued":
			add(at+".tier", "档位 %s 已停售，删除它的推算", e.Tier)
		default:
			tierOK = true
		}
		seen[e.Tier] = true
		anchorOK := measured[e.Anchor]
		if !anchorOK {
			add(at+".anchor", "锚 %s 必须是 measurements 中的档位", e.Anchor)
		}
		basisOK := slices.Contains(PlanBases, e.Basis)
		if !basisOK {
			add(at+".basis", "只能是 %s", strings.Join(PlanBases, "、"))
		}
		if e.Note != nil && strings.TrimSpace(*e.Note) == "" {
			add(at+".note", "不能为空字符串，没有时写 null")
		}
		if len(e.Entries) == 0 {
			add(at+".entries", "至少一项")
		}
		if !hasDecimals(e.Factor, 4) {
			add(at+".factor", "最多四位小数")
		}
		factorOK := false
		if tierOK && anchorOK && basisOK {
			ratio, err := planFactor(p, e.Tier, e.Anchor)
			switch {
			case err != nil:
				add(at, "不满足推算条件：%s", err)
			case math.Abs(e.Factor-ratio) > 0.00005+1e-12:
				add(at+".factor", "与复算值 %s 不符%s", fmtNum(roundTo(ratio, 4)), recalcHint)
			default:
				factorOK = true
			}
		}
		var anchor *PlanMeasurement
		if anchorOK {
			anchor = measurementOf(p, e.Anchor)
		}
		models := map[string]bool{}
		for j, row := range e.Entries {
			rp := fmt.Sprintf("%s.entries[%d]", at, j)
			if models[row.Model] {
				add(rp+".model", "%s 重复", row.Model)
			}
			models[row.Model] = true
			if !reCurrency.MatchString(row.Currency) {
				add(rp+".currency", "三位大写币种代码")
			}
			if !hasDecimals(row.Amount30d, 2) {
				add(rp+".amount_30d", "最多两位小数")
			}
			if anchor == nil {
				continue
			}
			a := anchorEntry(anchor, row.Model)
			switch {
			case a == nil:
				add(rp+".model", "锚 %s 那一轮没有模型 %s 的实测行", e.Anchor, row.Model)
				continue
			case a.Amount30d == nil:
				add(rp+".model", "锚行的 amount_30d 为 null（缺窗口），不能推算")
				continue
			}
			if row.Currency != a.Currency {
				add(rp+".currency", "必须与锚行相同（%s）", a.Currency)
			}
			if want := roundTo(*a.Amount30d*e.Factor, 2); factorOK && math.Abs(row.Amount30d-want) > 1e-9 {
				add(rp+".amount_30d", "与复算值 %s 不符（锚行 %s × factor %s）%s", fmtNum(want), fmtNum(*a.Amount30d), fmtNum(e.Factor), recalcHint)
			}
		}
	}
}

// planRefs 检查对其他目录的引用（第 11、12 条）：厂商、供应商存在且供应商归属与套餐相同；
// 模型引用是 models/ 中的规范 ID。
func planRefs(add func(string, string, ...any), p Plan, reg *Registry) {
	if reOwner.MatchString(p.OwnedBy) && !reg.Vendors[p.OwnedBy] {
		add("owned_by", "厂商 %s 不存在", p.OwnedBy)
	}
	if p.Provider != nil && reOwner.MatchString(*p.Provider) {
		id := *p.Provider
		if !reg.Providers[id] {
			add("provider", "供应商 %s 不存在", id)
		} else if owner, ok := reg.ProviderOwners[id]; ok && owner != p.OwnedBy {
			if owner == "" {
				owner = "null"
			}
			add("provider", "供应商 %s 的 owned_by（%s）必须与套餐的 owned_by（%s）相同", id, owner, p.OwnedBy)
		}
	}
	if reg.Names == nil {
		return
	}
	ref := func(path, id string) {
		owners := reg.Names[id]
		switch {
		case len(owners) == 0:
			add(path, "模型 %s 不存在", id)
		case !slices.Contains(owners, id):
			add(path, "%s 是别名，改用规范 ID %s", id, strings.Join(owners, "、"))
		}
	}
	if p.Models != nil {
		for i, m := range *p.Models {
			if m.Model != nil {
				ref(fmt.Sprintf("models[%d].model", i), *m.Model)
			}
		}
	}
	for i, d := range p.Deductions {
		if d.Model != nil {
			ref(fmt.Sprintf("deductions[%d].model", i), *d.Model)
		}
	}
	for i, m := range p.Measurements {
		for j, e := range m.Entries {
			ref(fmt.Sprintf("measurements[%d].entries[%d].model", i, j), e.Model)
		}
	}
}

// tierRefs 检查档位 ID 引用都在本文件。
func tierRefs(add func(string, string, ...any), path string, refs []string, tierIDs map[string]bool) {
	for i, t := range refs {
		if !tierIDs[t] {
			add(fmt.Sprintf("%s[%d]", path, i), "档位 %s 不在本文件 tiers 中", t)
		}
	}
}

func oneOf(add func(string, string, ...any), path, v string, allowed []string) {
	if !slices.Contains(allowed, v) {
		add(path, "只能是 %s", strings.Join(allowed, "、"))
	}
}

// money 检查实测金额最多两位小数（只用于 measurements 与 estimates）。
func money(add func(string, string, ...any), path string, v *float64) {
	if v != nil && !hasDecimals(*v, 2) {
		add(path, "最多两位小数")
	}
}

func strOrNull(s *string) string {
	if s == nil {
		return "\x00null"
	}
	return *s
}

func samePtr(a, b *float64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return math.Abs(*a-*b) < 1e-9
}

func fmtNum(v float64) string { return jsonx.FormatNumber(v) }
