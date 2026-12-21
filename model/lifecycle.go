package model

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// lifecycle 检查模型级生命周期字段；lc 为 nil 表示省略。
func lifecycle(add func(string, string, ...any), path string, lc *Lifecycle) {
	if lc == nil {
		return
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
	if source != nil && !isURL(*source, "http://", "https://") {
		add(path+".source", "必须是 http 或 https 网址")
	}
}

func priceDetails(add func(string, string, ...any), path string, ds []PriceDetail) {
	seen := map[string]int{}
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
	if d.Modality != "" && !slices.Contains(PriceModalities, d.Modality) {
		add(path+".modality", "只能是 %s", strings.Join(PriceModalities, "、"))
	}
	if d.Condition != "" && !reCondition.MatchString(d.Condition) {
		add(path+".condition", "须为简短的 snake_case 标签")
	}
	for _, k := range sortedKeys(d.Dimensions) {
		if strings.TrimSpace(k) == "" {
			add(path+".dimensions", "键不能为空")
		}
	}
	if d.ServiceTier != "" && !slices.Contains(PriceServiceTiers, d.ServiceTier) {
		add(path+".service_tier", "只能是 %s", strings.Join(PriceServiceTiers, "、"))
	}
	if d.BillingGranularity != "" && !slices.Contains(PriceBillingGranularities, d.BillingGranularity) {
		add(path+".billing_granularity", "只能是 %s", strings.Join(PriceBillingGranularities, "、"))
	}
	calendarDate(add, path+".valid_from", d.ValidFrom)
	calendarDate(add, path+".valid_until", d.ValidUntil)
	if dateOK(d.ValidFrom) && dateOK(d.ValidUntil) && *d.ValidFrom > *d.ValidUntil {
		add(path+".valid_from", "不能晚于 valid_until")
	}
}
