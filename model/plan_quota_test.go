package model

import (
	"bytes"
	"encoding/json"
	"math"
	"reflect"
	"strings"
	"testing"
)

func TestPlanQuota30(t *testing.T) {
	q := func(unit string, ws ...PlanWindow) *PlanQuota {
		return &PlanQuota{Unit: unit, Label: "积分", Windows: ws}
	}
	cases := []struct {
		name    string
		q       *PlanQuota
		amount  float64
		binding string
		ok      bool
	}{
		{"quota 为 null", nil, 0, "", false},
		{"5h × 144", q("credit", PlanWindow{"5h", 10}), 1440, "5h", true},
		{"day × 30", q("credit", PlanWindow{"day", 100}), 3000, "day", true},
		{"week × 30 ÷ 7", q("credit", PlanWindow{"week", 700}), 3000, "week", true},
		{"month × 1", q("credit", PlanWindow{"month", 780}), 780, "month", true},
		{"quarter ÷ 3", q("credit", PlanWindow{"quarter", 900}), 300, "quarter", true},
		{"year ÷ 12", q("credit", PlanWindow{"year", 1200}), 100, "year", true},
		{"只有 total", q("credit", PlanWindow{"total", 5000}), 0, "", false},
		{"total 不参与", q("credit", PlanWindow{"month", 780}, PlanWindow{"total", 1}), 780, "month", true},
		{"取最小值", q("request", PlanWindow{"5h", 100}, PlanWindow{"week", 1000}, PlanWindow{"month", 5000}), 30000.0 / 7, "week", true},
		{"5h × 144 与 month 并列取 month", q("credit", PlanWindow{"5h", 10}, PlanWindow{"month", 1440}), 1440, "month", true},
		{"week 与 day 并列取 week", q("credit", PlanWindow{"day", 10}, PlanWindow{"week", 70}), 300, "week", true},
		{"relative 一项", q("relative", PlanWindow{"week", 5}), 5, "week", true},
		{"relative 多项", q("relative", PlanWindow{"5h", 5}, PlanWindow{"week", 5}), 0, "", false},
		{"没有窗口", q("credit"), 0, "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			amount, binding, ok := PlanQuota30(c.q)
			if ok != c.ok || binding != c.binding || math.Abs(amount-c.amount) > 1e-9 {
				t.Errorf("得到 (%v, %q, %v)，应为 (%v, %q, %v)", amount, binding, ok, c.amount, c.binding, c.ok)
			}
		})
	}
	// 不舍入
	if a, _, _ := PlanQuota30(q("credit", PlanWindow{"week", 1})); a != 30.0/7 {
		t.Errorf("week 1 应为 30/7 不舍入，得到 %v", a)
	}
}

// editPlan 解码标准格式文档 raw、按 edit 修改后重新输出标准格式。
func editPlan(t *testing.T, raw []byte, edit func(m map[string]any)) []byte {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	edit(m)
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	out, err := Format(KindPlan, b)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// at 取 map/[]any 嵌套结构里的值，键为字符串、下标为 int。
func at(v any, keys ...any) any {
	for _, k := range keys {
		switch k := k.(type) {
		case string:
			v = v.(map[string]any)[k]
		case int:
			v = v.([]any)[k]
		}
	}
	return v
}

func TestRecalcPlanEstimates(t *testing.T) {
	base := canonicalPlan(t)
	decode := func(t *testing.T, raw []byte) Plan {
		t.Helper()
		p, err := DecodePlan(raw)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	// recalc 调用两次：第一次得到结果，第二次必须无变化
	recalc := func(t *testing.T, raw []byte) ([]byte, bool) {
		t.Helper()
		out, changed, err := RecalcPlanEstimates(raw)
		if err != nil {
			t.Fatal(err)
		}
		again, changed2, err := RecalcPlanEstimates(out)
		if err != nil || changed2 || !bytes.Equal(again, out) {
			t.Fatalf("第二次调用应无变化：changed=%v err=%v", changed2, err)
		}
		return out, changed
	}
	// mirrored 检查推算各行恰是锚那一轮第 idx 行乘 factor：其余字段相同，套数与金额各乘 factor 后两位小数
	mirrored := func(t *testing.T, p Plan, factor float64, idx ...int) {
		t.Helper()
		e := p.Estimates[0]
		if e.Factor != factor {
			t.Errorf("factor = %v，应为 %v", e.Factor, factor)
		}
		if len(e.Entries) != len(idx) {
			t.Fatalf("推算应有 %d 行，得到 %d 行：%+v", len(idx), len(e.Entries), e.Entries)
		}
		for j, k := range idx {
			a, row := p.Measurements[0].Entries[k], e.Entries[j]
			if *row.Sets30d != roundTo(*a.Sets30d*factor, 2) || *row.Amount30d != roundTo(*a.Amount30d*factor, 2) {
				t.Errorf("entries[%d] 的套数与金额应为锚行 entries[%d] 的 %v 倍：%v %v（锚 %v %v）",
					j, k, factor, *row.Sets30d, *row.Amount30d, *a.Sets30d, *a.Amount30d)
			}
			row.Sets30d, row.Amount30d = a.Sets30d, a.Amount30d
			if !reflect.DeepEqual(row, a) {
				t.Errorf("entries[%d] 除套数与金额外应与锚行 entries[%d] 相同：\n%+v\n%+v", j, k, row, a)
			}
		}
	}
	// withoutEstimates 去掉 estimates 后比较其余部分
	withoutEstimates := func(t *testing.T, raw []byte) map[string]any {
		t.Helper()
		var m map[string]any
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatal(err)
		}
		delete(m, "estimates")
		return m
	}
	policyRow := func(state string, sets, amount float64, gift bool) map[string]any {
		return map[string]any{"model": "deepseek-flash", "comparison": "matched", "state": state, "period": "全天", "basis": "policy",
			"starts": nil, "ends": nil, "gift": gift, "caveat": nil, "currency": "CNY", "sets_30d": sets, "amount_30d": amount}
	}

	t.Run("已是复算值时无变化", func(t *testing.T) {
		out, changed := recalc(t, base)
		if changed || !bytes.Equal(out, base) {
			t.Errorf("样例已是复算值，应原样返回：changed=%v", changed)
		}
	})
	t.Run("锚 4 行、factor 10：只镜像 2 行 policy", func(t *testing.T) {
		// 锚 4 行：2 行 policy、1 行含赠、1 行 comparison；Standard 的额度改为 Lite 的 10 倍，推算项写成新建的样子
		raw := editPlan(t, base, func(m map[string]any) {
			at(m, "tiers", 1, "quota", "windows", 0).(map[string]any)["amount"] = 7800.0
			e := at(m, "estimates", 0).(map[string]any)
			e["factor"], e["entries"] = 0.0, []any{}
		})
		out, changed := recalc(t, raw)
		p := decode(t, out)
		if !changed {
			t.Error("应有变化")
		}
		mirrored(t, p, 10, 0, 1)
		if _, _, err := CheckPlan(out, nil); err != nil {
			t.Errorf("重算后应通过校验：%v", err)
		}

		// 给锚加一行 conditional：重算后 3 行
		raw = editPlan(t, out, func(m map[string]any) {
			row := policyRow("夜间加赠前", 60, 44.4, false)
			row["basis"] = "conditional"
			ms := at(m, "measurements", 0).(map[string]any)
			ms["entries"] = append(ms["entries"].([]any), row)
		})
		out, changed = recalc(t, raw)
		if !changed {
			t.Error("应有变化")
		}
		mirrored(t, decode(t, out), 10, 0, 1, 4)
		if _, _, err := CheckPlan(out, nil); err != nil {
			t.Errorf("重算后应通过校验：%v", err)
		}

		// 锚只剩含赠与对照行：--fix 不动它，校验报错
		raw = editPlan(t, out, func(m map[string]any) {
			ms := at(m, "measurements", 0).(map[string]any)
			ms["entries"] = ms["entries"].([]any)[2:4]
		})
		out, changed = recalc(t, raw)
		if changed || !bytes.Equal(out, raw) {
			t.Errorf("锚没有可镜像的行时应原样保留：changed=%v", changed)
		}
		if _, _, err := CheckPlan(out, nil); err == nil || !strings.Contains(err.Error(), "没有可镜像的行") {
			t.Errorf("应报锚没有可镜像的行：%v", err)
		}
	})
	t.Run("锚行的 caveat 被推算照抄", func(t *testing.T) {
		raw := editPlan(t, base, func(m map[string]any) {
			at(m, "measurements", 0, "entries", 0).(map[string]any)["caveat"] = "env_diff"
		})
		out, changed := recalc(t, raw)
		if !changed {
			t.Error("应有变化")
		}
		p := decode(t, out)
		if c := p.Estimates[0].Entries[0].Caveat; c == nil || *c != "env_diff" {
			t.Errorf("推算第 0 行应照抄 caveat env_diff，得到 %v", c)
		}
		if c := p.Estimates[0].Entries[1].Caveat; c != nil {
			t.Errorf("推算第 1 行 caveat 应为 null，得到 %v", *c)
		}
	})
	t.Run("锚加一行 policy 后推算多一行，改成含赠后消失", func(t *testing.T) {
		raw := editPlan(t, base, func(m map[string]any) {
			ms := at(m, "measurements", 0).(map[string]any)
			ms["entries"] = append(ms["entries"].([]any), policyRow("首月", 70, 51.8, false))
		})
		out, _ := recalc(t, raw)
		mirrored(t, decode(t, out), 2, 0, 1, 4)
		raw = editPlan(t, out, func(m map[string]any) {
			at(m, "measurements", 0, "entries", 4).(map[string]any)["gift"] = true
		})
		out, changed := recalc(t, raw)
		if !changed {
			t.Error("应有变化")
		}
		mirrored(t, decode(t, out), 2, 0, 1)
		if !reflect.DeepEqual(decode(t, out).Estimates, decode(t, base).Estimates) {
			t.Error("推算应回到样例的两行")
		}
	})
	t.Run("锚额度翻倍后 factor 减半", func(t *testing.T) {
		raw := editPlan(t, base, func(m map[string]any) {
			at(m, "tiers", 0, "quota", "windows", 0).(map[string]any)["amount"] = 1560.0
		})
		out, changed := recalc(t, raw)
		if !changed {
			t.Error("应有变化")
		}
		mirrored(t, decode(t, out), 1, 0, 1)
		if _, _, err := CheckPlan(out, nil); err != nil {
			t.Errorf("重算后应通过校验：%v", err)
		}
		if fixed, _ := Format(KindPlan, out); !bytes.Equal(fixed, out) {
			t.Error("输出应是标准格式")
		}
		// 只改了推算项：其余部分与输入相同
		if !reflect.DeepEqual(withoutEstimates(t, out), withoutEstimates(t, raw)) {
			t.Errorf("除推算项外不应有改动：\n%s", out)
		}
	})
	t.Run("锚行数值与照抄字段变化后各行跟随", func(t *testing.T) {
		raw := editPlan(t, base, func(m map[string]any) {
			row := at(m, "measurements", 0, "entries", 1).(map[string]any)
			row["amount_30d"], row["sets_30d"], row["state"] = 41.37, 55.55, "常规（调价后）"
		})
		out, changed := recalc(t, raw)
		p := decode(t, out)
		if !changed {
			t.Error("应有变化")
		}
		mirrored(t, p, 2, 0, 1)
		if r := p.Estimates[0].Entries[1]; *r.Amount30d != 82.74 || *r.Sets30d != 111.1 || r.State != "常规（调价后）" {
			t.Errorf("第二行应为 111.1 套、82.74、常规（调价后）：%+v", r)
		}
		if _, _, err := CheckPlan(out, nil); err != nil {
			t.Errorf("重算后应通过校验：%v", err)
		}
	})
	t.Run("锚行 amount_30d 为 null 时推算行也为 null", func(t *testing.T) {
		raw := editPlan(t, base, func(m map[string]any) {
			row := at(m, "measurements", 0, "entries", 1).(map[string]any)
			row["comparison"], row["amount_30d"] = "sets_only", nil
		})
		out, _ := recalc(t, raw)
		if r := decode(t, out).Estimates[0].Entries[1]; r.Amount30d != nil || r.Comparison != "sets_only" || *r.Sets30d != 107.86 {
			t.Errorf("推算行应为 sets_only、金额 null、107.86 套：%+v", r)
		}
		// 写成 null 而不是省略：与锚行同形
		var m map[string]any
		if err := json.Unmarshal(out, &m); err != nil {
			t.Fatal(err)
		}
		if v, ok := at(m, "estimates", 0, "entries", 1).(map[string]any)["amount_30d"]; !ok || v != nil {
			t.Errorf("推算行应写 \"amount_30d\": null，得到 %v（有键：%v）", v, ok)
		}
		if _, _, err := CheckPlan(out, nil); err != nil {
			t.Errorf("重算后应通过校验：%v", err)
		}
	})
	t.Run("锚行没有金额时推算行没有金额", func(t *testing.T) {
		// 锚的各行都省略 amount_30d、带 usage；推算项写成新建的样子
		raw := editPlan(t, base, func(m map[string]any) {
			ms := at(m, "measurements", 0).(map[string]any)
			for _, row := range ms["entries"].([]any) {
				delete(row.(map[string]any), "amount_30d")
			}
			ms["usage"] = []any{map[string]any{"model": "deepseek-flash", "input": 230780, "cache_read": 3674134, "output": 25140}}
			e := at(m, "estimates", 0).(map[string]any)
			e["factor"], e["entries"] = 0.0, []any{}
		})
		out, changed := recalc(t, raw)
		if !changed {
			t.Error("应有变化")
		}
		var m map[string]any
		if err := json.Unmarshal(out, &m); err != nil {
			t.Fatal(err)
		}
		rows := at(m, "estimates", 0, "entries").([]any)
		if len(rows) != 2 {
			t.Fatalf("推算应有 2 行：%v", rows)
		}
		for j, row := range rows {
			if v, ok := row.(map[string]any)["amount_30d"]; ok {
				t.Errorf("推算第 %d 行不应有 amount_30d，得到 %v", j, v)
			}
		}
		if r := decode(t, out).Estimates[0].Entries; *r[0].Sets30d != 359.52 || *r[1].Sets30d != 107.86 {
			t.Errorf("套数应照常乘 factor：%v %v", *r[0].Sets30d, *r[1].Sets30d)
		}
		if !reflect.DeepEqual(decode(t, out).Measurements, decode(t, raw).Measurements) {
			t.Error("不应改动 measurements（含 usage）")
		}
		if _, _, err := CheckPlan(out, nil); err != nil {
			t.Errorf("重算后应通过校验：%v", err)
		}
	})
	t.Run("factor 四位小数、各行两位小数", func(t *testing.T) {
		raw := editPlan(t, base, func(m map[string]any) {
			at(m, "tiers", 1, "quota", "windows", 0).(map[string]any)["amount"] = 1000.0
		})
		out, _ := recalc(t, raw)
		p := decode(t, out)
		mirrored(t, p, 1.2821, 0, 1) // 1000 ÷ 780 = 1.28205…
		// 53.93 × 1.2821 = 69.1437…；39.05 × 1.2821 = 50.0660…
		if r := p.Estimates[0].Entries[1]; *r.Sets30d != 69.14 || *r.Amount30d != 50.07 {
			t.Errorf("第二行应为 69.14 套、50.07：%v %v", *r.Sets30d, *r.Amount30d)
		}
		if _, _, err := CheckPlan(out, nil); err != nil {
			t.Errorf("重算后应通过校验：%v", err)
		}
	})
	t.Run("新建项写 0 与空数组后填上", func(t *testing.T) {
		raw := editPlan(t, base, func(m map[string]any) {
			e := at(m, "estimates", 0).(map[string]any)
			e["factor"], e["entries"] = 0.0, []any{}
		})
		out, changed := recalc(t, raw)
		if !changed || !bytes.Equal(out, base) {
			t.Errorf("应还原为样例：changed=%v\n%s", changed, out)
		}
	})
	t.Run("不改 tier、anchor、basis、note 与实测", func(t *testing.T) {
		raw := editPlan(t, base, func(m map[string]any) {
			e := at(m, "estimates", 0).(map[string]any)
			e["note"], e["factor"] = "线性推算", 0.0
		})
		out, changed := recalc(t, raw)
		p, q := decode(t, out), decode(t, raw)
		e := p.Estimates[0]
		if !changed || e.Tier != q.Estimates[0].Tier || e.Anchor != q.Estimates[0].Anchor || e.Basis != "quota_ratio" || e.Note == nil || *e.Note != "线性推算" {
			t.Errorf("人写的字段应原样保留：%+v", e)
		}
		if !reflect.DeepEqual(p.Measurements, q.Measurements) {
			t.Error("不应改动 measurements")
		}
	})
	t.Run("没有推算项时原样返回", func(t *testing.T) {
		raw := editPlan(t, base, func(m map[string]any) { m["estimates"] = []any{} })
		// 非标准缩进也原样返回
		messy := bytes.ReplaceAll(raw, []byte("\n  "), []byte("\n\t"))
		out, changed := recalc(t, messy)
		if changed || !bytes.Equal(out, messy) {
			t.Errorf("没有推算项时应原样返回且无变化：changed=%v", changed)
		}
	})
	t.Run("条件不成立的项原样保留", func(t *testing.T) {
		for name, edit := range map[string]func(m map[string]any){
			"额度单位不同": func(m map[string]any) {
				at(m, "tiers", 1, "quota").(map[string]any)["label"] = "点数"
				at(m, "estimates", 0).(map[string]any)["factor"] = 5.0
			},
			"被推算的档位有了实测": func(m map[string]any) {
				ms := m["measurements"].([]any)
				var c map[string]any
				b, _ := json.Marshal(ms[0])
				_ = json.Unmarshal(b, &c)
				c["tier"] = "tencentcloud-general-token-plan-standard"
				m["measurements"] = append(ms, c)
				at(m, "estimates", 0).(map[string]any)["factor"] = 5.0
			},
			"锚档位不存在": func(m map[string]any) {
				at(m, "estimates", 0).(map[string]any)["anchor"] = "tencentcloud-general-token-plan-pro"
				at(m, "estimates", 0).(map[string]any)["factor"] = 5.0
			},
			"basis 不是 quota_ratio": func(m map[string]any) {
				at(m, "estimates", 0).(map[string]any)["basis"] = "price_ratio"
				at(m, "estimates", 0).(map[string]any)["factor"] = 5.0
			},
			"锚没有可镜像的行": func(m map[string]any) {
				for _, row := range at(m, "measurements", 0, "entries").([]any) {
					row.(map[string]any)["gift"] = true
				}
				at(m, "estimates", 0).(map[string]any)["factor"] = 5.0
			},
		} {
			t.Run(name, func(t *testing.T) {
				raw := editPlan(t, base, edit)
				out, changed := recalc(t, raw)
				if changed || !bytes.Equal(out, raw) {
					t.Errorf("应原样保留：changed=%v", changed)
				}
				if _, _, err := CheckPlan(out, nil); err == nil {
					t.Error("原样保留的项应由校验报错")
				}
			})
		}
	})
	t.Run("无法解码时报错", func(t *testing.T) {
		if _, _, err := RecalcPlanEstimates([]byte(`{"id": "x", "foo": 1}`)); err == nil {
			t.Error("未知字段应报错")
		}
	})
}
