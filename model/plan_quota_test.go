package model

import (
	"bytes"
	"encoding/json"
	"math"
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
	estimate := func(t *testing.T, raw []byte) (factor, amount float64) {
		t.Helper()
		p, err := DecodePlan(raw)
		if err != nil {
			t.Fatal(err)
		}
		return p.Estimates[0].Factor, p.Estimates[0].Entries[0].Amount30d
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

	t.Run("已是复算值时无变化", func(t *testing.T) {
		out, changed := recalc(t, base)
		if changed || !bytes.Equal(out, base) {
			t.Errorf("样例已是复算值，应原样返回：changed=%v", changed)
		}
	})
	t.Run("锚额度翻倍后 factor 减半", func(t *testing.T) {
		raw := editPlan(t, base, func(m map[string]any) {
			at(m, "tiers", 0, "quota", "windows", 0).(map[string]any)["amount"] = 1560.0
		})
		out, changed := recalc(t, raw)
		f, a := estimate(t, out)
		if !changed || f != 1 || a != 39 {
			t.Errorf("应为 factor 1、金额 39：changed=%v factor=%v amount=%v", changed, f, a)
		}
		if _, _, err := CheckPlan(out, nil); err != nil {
			t.Errorf("重算后应通过校验：%v", err)
		}
		if fixed, _ := Format(KindPlan, out); !bytes.Equal(fixed, out) {
			t.Error("输出应是标准格式")
		}
		// 只改了推算项：其余部分与输入相同
		if strings.Replace(strings.Replace(string(out), `"factor": 1,`, `"factor": 2,`, 1), `"amount_30d": 39
        }`, `"amount_30d": 78
        }`, 1) != string(raw) {
			t.Errorf("除推算项外不应有改动：\n%s", out)
		}
	})
	t.Run("锚金额变化后各行跟随", func(t *testing.T) {
		raw := editPlan(t, base, func(m map[string]any) {
			at(m, "measurements", 0, "entries", 0).(map[string]any)["amount_30d"] = 41.37
			at(m, "measurements", 0, "entries", 0, "windows", 0).(map[string]any)["amount_30d"] = 41.37
		})
		out, changed := recalc(t, raw)
		f, a := estimate(t, out)
		if !changed || f != 2 || a != 82.74 {
			t.Errorf("应为 factor 2、金额 82.74：changed=%v factor=%v amount=%v", changed, f, a)
		}
		if _, _, err := CheckPlan(out, nil); err != nil {
			t.Errorf("重算后应通过校验：%v", err)
		}
	})
	t.Run("factor 四位小数、金额两位小数", func(t *testing.T) {
		raw := editPlan(t, base, func(m map[string]any) {
			at(m, "tiers", 1, "quota", "windows", 0).(map[string]any)["amount"] = 1000.0
		})
		out, _ := recalc(t, raw)
		f, a := estimate(t, out)
		if f != 1.2821 || a != 50 { // 1000 ÷ 780 = 1.28205…；39 × 1.2821 = 50.0019
			t.Errorf("应为 factor 1.2821、金额 50：factor=%v amount=%v", f, a)
		}
		if _, _, err := CheckPlan(out, nil); err != nil {
			t.Errorf("重算后应通过校验：%v", err)
		}
	})
	t.Run("新建项写 0 后填上", func(t *testing.T) {
		raw := editPlan(t, base, func(m map[string]any) {
			e := at(m, "estimates", 0).(map[string]any)
			e["factor"] = 0.0
			at(e, "entries", 0).(map[string]any)["amount_30d"] = 0.0
		})
		out, changed := recalc(t, raw)
		if f, a := estimate(t, out); !changed || f != 2 || a != 78 || !bytes.Equal(out, base) {
			t.Errorf("应还原为样例：changed=%v factor=%v amount=%v", changed, f, a)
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
			"锚行缺失": func(m map[string]any) {
				at(m, "estimates", 0, "entries", 0).(map[string]any)["model"] = "minimax-m4-highspeed"
				at(m, "estimates", 0).(map[string]any)["factor"] = 5.0
			},
			"锚档位不存在": func(m map[string]any) {
				at(m, "estimates", 0).(map[string]any)["anchor"] = "tencentcloud-general-token-plan-pro"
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
