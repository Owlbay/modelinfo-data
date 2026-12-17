package model

import (
	"slices"

	"github.com/Owlbay/modelinfo-data/jsonx"
)

// RecalcPlanEstimates 按 spec §3.7 重算套餐文档里已有 estimates[] 的 factor（四位小数）与各行 amount_30d（两位小数），
// 返回改写后的文档与是否有变化。只依赖传入的这一个文件。
//
// 不新增、不删除推算项，也不增删推算项里的行。某一项不能重算时原样保留，由 ValidatePlan 报错：
// basis 不是 quota_ratio、推算条件不成立（canEstimate）、被推算的档位已有实测、锚没有实测、
// 或任一行在锚那一轮里找不到（或锚行 amount_30d 为 null）。
// 没有变化时原样返回 raw；有变化时返回标准格式（Format）。raw 无法严格解码时返回错误。
func RecalcPlanEstimates(raw []byte) ([]byte, bool, error) {
	p, err := DecodePlan(raw)
	if err != nil {
		return nil, false, err
	}
	updates := map[int]estimateValues{}
	changed := false
	for i, e := range p.Estimates {
		u, ok := recalcEstimate(p, e)
		if !ok {
			continue
		}
		updates[i] = u
		if u.factor != e.Factor {
			changed = true
		}
		for j, a := range u.amounts {
			if a != e.Entries[j].Amount30d {
				changed = true
			}
		}
	}
	if !changed {
		return raw, false, nil
	}

	root, err := jsonx.Parse(raw)
	if err != nil {
		return nil, false, err
	}
	ests, _ := root.Get("estimates")
	items := slices.Clone(ests.Items)
	for i, u := range updates {
		est := items[i].Set("factor", jsonx.Node{Kind: jsonx.Number, N: u.factor})
		rows, _ := est.Get("entries")
		rowItems := slices.Clone(rows.Items)
		for j, a := range u.amounts {
			rowItems[j] = rowItems[j].Set("amount_30d", jsonx.Node{Kind: jsonx.Number, N: a})
		}
		rows.Items = rowItems
		items[i] = est.Set("entries", rows)
	}
	ests.Items = items
	root = root.Set("estimates", ests)
	out, err := Format(KindPlan, jsonx.Encode(root))
	if err != nil {
		return nil, false, err
	}
	return out, true, nil
}

type estimateValues struct {
	factor  float64   // 四位小数
	amounts []float64 // 与 entries 一一对应，两位小数
}

// recalcEstimate 按 §3.7 复算一项推算；不能复算时 ok 为 false。
func recalcEstimate(p Plan, e PlanEstimate) (estimateValues, bool) {
	if e.Basis != "quota_ratio" || measurementOf(p, e.Tier) != nil {
		return estimateValues{}, false
	}
	m := measurementOf(p, e.Anchor)
	if m == nil {
		return estimateValues{}, false
	}
	ratio, err := planFactor(p, e.Tier, e.Anchor)
	if err != nil {
		return estimateValues{}, false
	}
	v := estimateValues{factor: roundTo(ratio, 4)}
	for _, row := range e.Entries {
		a := anchorEntry(m, row.Model)
		if a == nil || a.Amount30d == nil {
			return estimateValues{}, false
		}
		v.amounts = append(v.amounts, roundTo(*a.Amount30d*v.factor, 2))
	}
	return v, true
}

// measurementOf 返回档位 tier 的实测；没有时返回 nil。
func measurementOf(p Plan, tier string) *PlanMeasurement {
	for i := range p.Measurements {
		if p.Measurements[i].Tier == tier {
			return &p.Measurements[i]
		}
	}
	return nil
}

// anchorEntry 返回一轮实测中模型 model 的行；没有时返回 nil。
func anchorEntry(m *PlanMeasurement, model string) *PlanEntry {
	for i := range m.Entries {
		if m.Entries[i].Model == model {
			return &m.Entries[i]
		}
	}
	return nil
}
