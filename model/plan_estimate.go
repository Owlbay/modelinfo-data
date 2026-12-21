package model

import (
	"encoding/json"
	"reflect"
	"slices"

	"github.com/Owlbay/modelinfo-data/jsonx"
)

// RecalcPlanEstimates 按 spec §3.7 重算套餐文档里已有 estimates[] 的 factor（四位小数），并整体重新生成各项的
// entries：镜像锚那一轮 basis 为 policy、observed、conditional 且 gift 为 false 的行（按原顺序），
// 照抄 model、comparison、state、period、basis、starts、ends、gift、caveat、currency，sets_30d 乘 factor 后
// 舍入到两位小数。amount_30d 是可省略的遗留字段：锚行有值时同样乘 factor；锚行为 null 时推算行写 null，
// 锚行省略时推算行也省略。返回改写后的文档与是否有变化。只依赖传入的这一个文件。
//
// 不新增、不删除推算项，不改 tier、anchor、basis、note，也不碰 measurements[]。某一项不能重算时原样保留，
// 由 ValidatePlan 报错：basis 不是 quota_ratio、推算条件不成立（canEstimate）、被推算的档位已有实测、
// 锚没有实测、或锚那一轮没有可镜像的行。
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
		if u.factor != e.Factor || !reflect.DeepEqual(u.entries, e.Entries) {
			changed = true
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
	mss, _ := root.Get("measurements")
	for i, u := range updates {
		b, err := json.Marshal(u.entries)
		if err != nil {
			return nil, false, err
		}
		rows, err := jsonx.Parse(b)
		if err != nil {
			return nil, false, err
		}
		// json.Marshal 省略了为 nil 的 amount_30d；锚行写的是 null 时推算行也写 null
		anchorRows, _ := mss.Items[u.anchor].Get("entries")
		for j, k := range u.mirror {
			if v, ok := anchorRows.Items[k].Get("amount_30d"); ok && v.Kind == jsonx.Null {
				rows.Items[j] = rows.Items[j].Set("amount_30d", v)
			}
		}
		items[i] = items[i].Set("factor", jsonx.Node{Kind: jsonx.Number, N: u.factor}).Set("entries", rows)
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
	factor  float64             // 四位小数
	entries []PlanEstimateEntry // 由锚生成的各行
	anchor  int                 // 锚那一轮在 measurements 里的下标
	mirror  []int               // entries 各行对应的锚行下标
}

// recalcEstimate 按 §3.7 复算一项推算；不能复算时 ok 为 false。
func recalcEstimate(p Plan, e PlanEstimate) (estimateValues, bool) {
	if !slices.Contains(PlanEstimateBases, e.Basis) || measurementOf(p, e.Tier) != nil {
		return estimateValues{}, false
	}
	idx := slices.IndexFunc(p.Measurements, func(m PlanMeasurement) bool { return m.Tier == e.Anchor })
	if idx < 0 {
		return estimateValues{}, false
	}
	m := &p.Measurements[idx]
	mirror := mirrorRows(m)
	if len(mirror) == 0 {
		return estimateValues{}, false
	}
	ratio, err := planFactor(p, e.Tier, e.Anchor)
	if err != nil {
		return estimateValues{}, false
	}
	v := estimateValues{factor: roundTo(ratio, 4), entries: []PlanEstimateEntry{}, anchor: idx, mirror: mirror}
	for _, j := range mirror {
		v.entries = append(v.entries, scaleRow(m.Entries[j], v.factor))
	}
	return v, true
}

// mirrorRows 返回一轮实测里推算要镜像的行的下标（spec §3.7 第 1 句）：basis 为 policy、observed、conditional
// 且 gift 为 false，按原顺序。规则不看日期。
func mirrorRows(m *PlanMeasurement) []int {
	var out []int
	for j, e := range m.Entries {
		if mirrorable(e) {
			out = append(out, j)
		}
	}
	return out
}

// mirrorable 判断一行是否属于推算镜像的范围。
func mirrorable(e PlanEntry) bool {
	return !e.Gift && slices.Contains(planMirrorBases, e.Basis)
}

// scaleRow 按 §3.7 第 2、3 句由锚行生成推算的一行：其余字段照抄，sets_30d 与 amount_30d 乘 factor 后
// 舍入到两位小数（锚行没有值时仍没有值）。
func scaleRow(a PlanEntry, factor float64) PlanEstimateEntry {
	scale := func(v *float64) *float64 {
		if v == nil {
			return nil
		}
		r := roundTo(*v*factor, 2)
		return &r
	}
	row := a
	row.Sets30d, row.Amount30d = scale(a.Sets30d), scale(a.Amount30d)
	return row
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

// hasModel 判断一轮实测里是否有模型 model 的行。
func hasModel(m PlanMeasurement, model string) bool {
	return slices.ContainsFunc(m.Entries, func(e PlanEntry) bool { return e.Model == model })
}
