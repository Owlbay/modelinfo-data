package model

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// weights 检查可省略的 weights 对象；w 为 nil 表示省略。
func weights(add func(string, string, ...any), path string, w *Weights) {
	if w == nil {
		return
	}
	if !slices.Contains(WeightStatuses, w.Status) {
		add(path+".status", "只能是 %s", strings.Join(WeightStatuses, "、"))
	}
	if w.License != nil && strings.TrimSpace(*w.License) == "" {
		add(path+".license", "不能为空，没有时写 null")
	}
	switch w.Status {
	case "open":
		// 开源但官方未写出协议名时 license 为 null，不编造协议名
	case "closed", "unknown":
		if w.License != nil {
			add(path+".license", "status 为 %s 时必须为 null", w.Status)
		}
	}
}

// lifecycle 检查模型级生命周期字段；lc 为 nil 表示省略。
func lifecycle(add func(string, string, ...any), path string, lc *Lifecycle) {
	if lc == nil {
		return
	}
	if lc.DeprecationNoticeDate == nil && lc.ShutdownDate == nil && len(lc.Replacement) == 0 && lc.Source == nil {
		add(path, "不能是空对象，没有时省略整个字段")
	}
	lifecycleFields(add, path, lc.DeprecationNoticeDate, lc.ShutdownDate, lc.Replacement, lc.Source)
}

func snapshotLifecycles(add func(string, string, ...any), path string, items []SnapshotLifecycle) {
	seen := map[string]bool{}
	for i, it := range items {
		at := fmt.Sprintf("%s[%d]", path, i)
		if strings.TrimSpace(it.ID) == "" {
			add(at+".id", "不能为空")
		} else if seen[it.ID] {
			add(at+".id", "%s 重复", it.ID)
		}
		seen[it.ID] = true
		lifecycleFields(add, at, it.DeprecationNoticeDate, it.ShutdownDate, it.Replacement, it.Source)
	}
}

func lifecycleFields(add func(string, string, ...any), path string, notice, shutdown *string, replacement []string, source *string) {
	calendarDate(add, path+".deprecation_notice_date", notice)
	calendarDate(add, path+".shutdown_date", shutdown)
	if dateOK(notice) && dateOK(shutdown) && *notice > *shutdown {
		add(path+".deprecation_notice_date", "不能晚于 shutdown_date")
	}
	unique(add, path+".replacement", replacement)
	for i, r := range replacement {
		if strings.TrimSpace(r) == "" {
			add(fmt.Sprintf("%s.replacement[%d]", path, i), "不能为空")
		}
	}
	if source != nil {
		if !isURL(*source, "http://", "https://") {
			add(path+".source", "必须是 http 或 https 网址")
		} else if why := notOfficial(*source); why != "" {
			add(path+".source", "%s，来源必须是厂商官方页面", why)
		}
	}
}

func priceDetails(add func(string, string, ...any), path string, ds []PriceDetail) {
	seen := map[string]int{}
	amounts := map[string]int{}
	for i, d := range ds {
		at := fmt.Sprintf("%s[%d]", path, i)
		priceDetail(add, at, d)
		key, err := json.Marshal(d)
		if err != nil {
			continue
		}
		k := string(key)
		if j, ok := seen[k]; ok {
			add(at, "与 %s[%d] 完全重复", path, j)
			continue
		}
		seen[k] = i
		// 除金额与备注外条件都相同的两行，读者无法判断该用哪个价
		same := d
		same.Amount, same.Note = nil, nil
		key, err = json.Marshal(same)
		if err != nil {
			continue
		}
		if j, ok := amounts[string(key)]; ok {
			add(at, "与 %s[%d] 的计价条件相同，只能保留一行", path, j)
			continue
		}
		amounts[string(key)] = i
	}
}

func priceDetail(add func(string, string, ...any), path string, d PriceDetail) {
	if !reCurrency.MatchString(d.Currency) {
		add(path+".currency", "三位大写币种代码")
	}
	if !slices.Contains(Units, d.Unit) {
		add(path+".unit", "只能是 %s", strings.Join(Units, "、"))
	}
	if d.Amount != nil && *d.Amount < 0 {
		add(path+".amount", "不能为负")
	}
	if !slices.Contains(PriceCharges, d.Charge) {
		add(path+".charge", "只能是 %s", strings.Join(PriceCharges, "、"))
	}
	if d.Modality != nil && !slices.Contains(PriceModalities, *d.Modality) {
		add(path+".modality", "只能是 %s", strings.Join(PriceModalities, "、"))
	}
	if d.Condition != nil && !reCondition.MatchString(*d.Condition) {
		add(path+".condition", "须为简短的 snake_case 标签")
	}
	for _, k := range sortedKeys(d.Dimensions) {
		if strings.TrimSpace(k) == "" {
			add(path+".dimensions", "键不能为空")
		}
	}
	if d.ServiceTier != nil && !slices.Contains(PriceServiceTiers, *d.ServiceTier) {
		add(path+".service_tier", "只能是 %s", strings.Join(PriceServiceTiers, "、"))
	}
	if d.BillingGranularity != nil && !slices.Contains(PriceBillingGranularities, *d.BillingGranularity) {
		add(path+".billing_granularity", "只能是 %s", strings.Join(PriceBillingGranularities, "、"))
	}
	calendarDate(add, path+".valid_from", d.ValidFrom)
	calendarDate(add, path+".valid_until", d.ValidUntil)
	if dateOK(d.ValidFrom) && dateOK(d.ValidUntil) && *d.ValidFrom > *d.ValidUntil {
		add(path+".valid_from", "不能晚于 valid_until")
	}
}
