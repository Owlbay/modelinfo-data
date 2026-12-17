package model

import (
	"fmt"
	"math"
	"slices"
)

// planWindow30 是各额度窗口折成 30 天的系数：额度 × mul ÷ div。total 不在其中（一次性额度没有「每 30 天」）。
// 这是折算系数唯一的定义处；校验、推算重算、过期报告与应用后端都经 PlanQuota30 使用它。
var planWindow30 = map[string]struct{ mul, div float64 }{
	"5h":      {144, 1}, // 30 × 24 ÷ 5
	"day":     {30, 1},
	"week":    {30, 7},
	"month":   {1, 1},
	"quarter": {1, 3},
	"year":    {1, 12},
}

// PlanQuota30 返回档位额度的 30 天有效额度与收紧窗口（binding）。
//
//   - q 为 nil → ok 为 false。
//   - unit 为 relative：windows 恰好一项时返回它的 amount（倍数本身）与该窗口；否则 ok 为 false。
//   - 其余单位：把每个窗口折成 30 天（5h × 144、day × 30、week × 30 ÷ 7、month × 1、quarter ÷ 3、year ÷ 12），
//     取最小值；binding 是取到最小值的窗口，并列时取较长的窗口。total 不参与；没有可参与的窗口 → ok 为 false。
//
// 结果不舍入，调用方按需要舍入。这是 30 天有效额度唯一的实现。
func PlanQuota30(q *PlanQuota) (amount float64, binding string, ok bool) {
	if q == nil {
		return 0, "", false
	}
	if q.Unit == "relative" {
		if len(q.Windows) != 1 {
			return 0, "", false
		}
		return q.Windows[0].Amount, q.Windows[0].Window, true
	}
	rank := func(w string) int { return slices.Index(planWindows, w) }
	for _, w := range q.Windows {
		c, has := planWindow30[w.Window]
		if !has {
			continue
		}
		v := w.Amount * c.mul / c.div
		if !ok || v < amount || v == amount && rank(w.Window) > rank(binding) {
			amount, binding, ok = v, w.Window, true
		}
	}
	return amount, binding, ok
}

// canEstimate 检查档位 tier 能否以 anchor 为锚按额度比例推算（spec §3.7「可以推算的条件」），
// 不满足时返回原因。只看目录层：两档都在本产品、都不是 discontinued、quota 的 unit 与 label 相同、
// windows 的窗口种类相同、标价（list）币种相同、两档都能算出 30 天有效额度。
// 锚是否有实测、被推算的档位是否已有实测，由调用方另查。
func canEstimate(p Plan, tier, anchor string) error {
	if tier == anchor {
		return fmt.Errorf("不能以自身为锚")
	}
	t, a := planTier(p, tier), planTier(p, anchor)
	switch {
	case t == nil:
		return fmt.Errorf("档位 %s 不在本文件", tier)
	case a == nil:
		return fmt.Errorf("锚档位 %s 不在本文件", anchor)
	case t.Status == "discontinued":
		return fmt.Errorf("档位 %s 已停售", tier)
	case a.Status == "discontinued":
		return fmt.Errorf("锚档位 %s 已停售", anchor)
	case t.Quota == nil || a.Quota == nil:
		return fmt.Errorf("两档都要有额度")
	case t.Quota.Unit != a.Quota.Unit || t.Quota.Label != a.Quota.Label:
		return fmt.Errorf("两档的额度单位不同（%s %s 与 %s %s）", t.Quota.Unit, t.Quota.Label, a.Quota.Unit, a.Quota.Label)
	case !slices.Equal(windowKinds(t.Quota), windowKinds(a.Quota)):
		return fmt.Errorf("两档的额度窗口种类不同")
	}
	tc, ac := listCurrencies(t), listCurrencies(a)
	if len(tc) == 0 || len(ac) == 0 {
		return fmt.Errorf("两档都要有标价（list）")
	}
	if !slices.Equal(tc, ac) {
		return fmt.Errorf("两档的标价币种不同")
	}
	if _, _, ok := PlanQuota30(t.Quota); !ok {
		return fmt.Errorf("档位 %s 算不出 30 天有效额度", tier)
	}
	if _, _, ok := PlanQuota30(a.Quota); !ok {
		return fmt.Errorf("锚档位 %s 算不出 30 天有效额度", anchor)
	}
	return nil
}

// planFactor 返回 有效额度(tier) ÷ 有效额度(anchor)，不舍入；条件不成立时返回 canEstimate 的原因。
func planFactor(p Plan, tier, anchor string) (float64, error) {
	if err := canEstimate(p, tier, anchor); err != nil {
		return 0, err
	}
	t, _, _ := PlanQuota30(planTier(p, tier).Quota)
	a, _, _ := PlanQuota30(planTier(p, anchor).Quota)
	if a == 0 {
		return 0, fmt.Errorf("锚档位 %s 的 30 天有效额度为 0", anchor)
	}
	return t / a, nil
}

func planTier(p Plan, id string) *PlanTier {
	for i := range p.Tiers {
		if p.Tiers[i].ID == id {
			return &p.Tiers[i]
		}
	}
	return nil
}

// windowKinds 返回额度窗口种类（去重、排序）。
func windowKinds(q *PlanQuota) []string {
	var ws []string
	for _, w := range q.Windows {
		ws = append(ws, w.Window)
	}
	slices.Sort(ws)
	return slices.Compact(ws)
}

// listCurrencies 返回档位标价（kind = list）的币种（去重、排序）。
func listCurrencies(t *PlanTier) []string {
	var cs []string
	for _, pr := range t.Prices {
		if pr.Kind == "list" {
			cs = append(cs, pr.Currency)
		}
	}
	slices.Sort(cs)
	return slices.Compact(cs)
}

// roundTo 把 v 四舍五入到 n 位小数。
func roundTo(v float64, n int) float64 {
	p := math.Pow(10, float64(n))
	return math.Round(v*p) / p
}

// hasDecimals 判断 v 是否最多有 n 位小数。
func hasDecimals(v float64, n int) bool {
	return math.Abs(v-roundTo(v, n)) < 1e-9
}
