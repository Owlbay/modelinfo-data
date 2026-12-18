package model

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func staleDay(s string) time.Time {
	d, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return d
}

// staleDS 用 basePlan 的样例（verified_at 与 measured_at 都是 2026-12-17，活动价的 until 是 2026-12-31；
// 实测行 entries[0] 为 policy、ends 2026-12-31T12:00，entries[2] 为含赠的 policy、ends 2026-12-31）
// 构造数据集；mod 可改套餐，models 是 models/ 里的模型（ID、别名、状态）。
func staleDS(t *testing.T, mod func(*Plan), models ...Model) *Dataset {
	t.Helper()
	p := basePlan(t)
	if mod != nil {
		mod(&p)
	}
	ds := &Dataset{Plans: []PlanFile{{File: File{Path: "plans/" + p.ID + ".json", Raw: canonicalPlan(t)}, Plan: p}}}
	for _, m := range models {
		ds.Models = append(ds.Models, ModelFile{Model: m})
	}
	return ds
}

func staleModel(id, status string, aliases ...string) Model {
	m := Model{ID: id, Aliases: aliases}
	m.Info.Status = status
	return m
}

// staleOf 返回某一类的条目路径。
func staleOf(items []StaleItem, k StaleKind) []string {
	var out []string
	for _, it := range items {
		if it.Kind == k {
			out = append(out, it.Path)
		}
	}
	return out
}

func wantPaths(t *testing.T, items []StaleItem, k StaleKind, want ...string) {
	t.Helper()
	got := staleOf(items, k)
	if !slices.Equal(got, want) {
		t.Errorf("%s = %v，应为 %v\n全部：%v", k, got, want, items)
	}
}

func TestStaleDaysBoundary(t *testing.T) {
	ds := staleDS(t, nil)
	// 2026-12-17 + 45 天 = 2027-01-31：恰好 45 天不报，46 天报
	items := StalePlans(ds, staleDay("2027-01-31"), PlanStaleDays)
	wantPaths(t, items, StaleVerify)
	wantPaths(t, items, StaleRemeasure)
	items = StalePlans(ds, staleDay("2027-02-01"), PlanStaleDays)
	wantPaths(t, items, StaleVerify, "verified_at")
	wantPaths(t, items, StaleRemeasure, "measurements[0].measured_at")
	for _, it := range items {
		if it.Kind == StaleVerify && (!strings.Contains(it.Msg, "目录层已 46 天未整份核对（2026-12-17）") || it.Line < 1) {
			t.Errorf("目录层条目 = %+v", it)
		}
		if it.Kind == StaleRemeasure && !strings.Contains(it.Msg, "实测已 46 天（2026-12-17），待复测") {
			t.Errorf("待复测条目 = %+v", it)
		}
	}
	// --days 可改；today 带时刻也只取日期
	wantPaths(t, StalePlans(ds, staleDay("2026-12-20").Add(23*time.Hour), 2), StaleVerify, "verified_at")
	wantPaths(t, StalePlans(ds, staleDay("2026-12-19"), 2), StaleVerify)
}

func TestStaleExpired(t *testing.T) {
	ds := staleDS(t, func(p *Plan) {
		d := "2026-12-20"
		p.Deductions[0].Until = &d
	})
	// until 等于今天不报（截止日含当日）
	items := StalePlans(ds, staleDay("2026-12-31"), PlanStaleDays)
	wantPaths(t, items, StaleExpired, "deductions[0].until")
	items = StalePlans(ds, staleDay("2027-01-01"), PlanStaleDays)
	wantPaths(t, items, StaleExpired, "tiers[0].prices[1].until", "deductions[0].until", "measurements[0].entries[0].ends", "measurements[0].entries[2].ends")
	items = StalePlans(ds, staleDay("2026-12-20"), PlanStaleDays)
	wantPaths(t, items, StaleExpired)
	items = StalePlans(ds, staleDay("2026-12-21"), PlanStaleDays)
	if it := items[0]; it.Kind != StaleExpired || !strings.Contains(it.Msg, "活动价已于 2026-12-20 到期，去官方页面确认后删除或改期") {
		t.Errorf("条目 = %+v", it)
	}
}

// TestStaleEntryDates：实测行的「活动到期」（spec §12.6）。
func TestStaleEntryDates(t *testing.T) {
	// entry 把样例实测的 entries[1]（常规 · 高峰，policy）改成给定的依据与起止，其余行的起止清空
	entry := func(basis string, starts, ends *string) *Dataset {
		return staleDS(t, func(p *Plan) {
			es := p.Measurements[0].Entries
			for i := range es {
				es[i].Starts, es[i].Ends = nil, nil
			}
			es[1].Basis, es[1].Starts, es[1].Ends = basis, starts, ends
		})
	}
	// expired 只看实测行的条目（样例的活动价 until 是 2026-12-31，另有测试）
	expired := func(ds *Dataset, today string) []string {
		return slices.DeleteFunc(staleOf(StalePlans(ds, staleDay(today), PlanStaleDays), StaleExpired),
			func(p string) bool { return !strings.HasPrefix(p, "measurements") })
	}
	const ends, starts = "measurements[0].entries[1].ends", "measurements[0].entries[1].starts"
	check := func(name string, got []string, want ...string) {
		t.Helper()
		if !slices.Equal(got, want) {
			t.Errorf("%s：活动到期 = %v，应为 %v", name, got, want)
		}
	}

	// policy、conditional、announced：ends 为昨天报，为今天不报
	for _, b := range []string{"policy", "conditional"} {
		check(b+" ends 为昨天", expired(entry(b, nil, ptr("2026-12-17")), "2026-12-18"), ends)
		check(b+" ends 为今天", expired(entry(b, nil, ptr("2026-12-18")), "2026-12-18"))
	}
	check("announced ends 为昨天", expired(entry("announced", ptr("2026-12-01"), ptr("2026-12-17")), "2026-12-18"), starts, ends)
	// ends 带时分时只比日期：截止当天不报，第二天报
	ds := entry("policy", nil, ptr("2026-12-31T12:00"))
	check("ends 带时分，当天", expired(ds, "2026-12-31"))
	check("ends 带时分，次日", expired(ds, "2027-01-01"), ends)
	// observed、comparison、pending：ends 已过不报
	for _, b := range []string{"observed", "comparison", "pending"} {
		check(b+" ends 已过", expired(entry(b, nil, ptr("2020-01-01")), "2026-12-18"))
	}
	// announced：starts 为今天或更早报，为明天不报；starts 带时分只比日期
	check("announced starts 为今天", expired(entry("announced", ptr("2026-12-18"), nil), "2026-12-18"), starts)
	check("announced starts 为昨天", expired(entry("announced", ptr("2026-12-17T08:00"), nil), "2026-12-18"), starts)
	check("announced starts 为今天的晚些时候", expired(entry("announced", ptr("2026-12-18T23:00"), nil), "2026-12-18"), starts)
	check("announced starts 为明天", expired(entry("announced", ptr("2026-12-19"), nil), "2026-12-18"))
	// 其他依据的 starts 已到不报
	check("policy starts 已到", expired(entry("policy", ptr("2026-12-01"), nil), "2026-12-18"))

	items := StalePlans(entry("policy", nil, ptr("2026-12-17")), staleDay("2026-12-18"), PlanStaleDays)
	if len(items) != 1 || !strings.Contains(items[0].Msg, "实测行「常规 · 高峰」的计费状态已于 2026-12-17 结束，回评测库更新计价规则后重新导出") {
		t.Errorf("条目 = %v", items)
	}
}

func TestStaleModelOffline(t *testing.T) {
	today := staleDay("2026-12-18")
	for _, st := range []string{"deprecated", "retired"} {
		ds := staleDS(t, nil, staleModel("minimax-m4-highspeed", st), staleModel("deepseek-flash", "active"))
		items := StalePlans(ds, today, PlanStaleDays)
		wantPaths(t, items, StaleModelOff, "models[1].model", "deductions[0].model")
	}
	// 实测行引用的模型
	ds := staleDS(t, nil, staleModel("deepseek-flash", "retired"))
	wantPaths(t, StalePlans(ds, today, PlanStaleDays), StaleModelOff, "models[2].model",
		"measurements[0].entries[0].model", "measurements[0].entries[1].model", "measurements[0].entries[2].model", "measurements[0].entries[3].model")
	// 没有下线的模型、models/ 里没有的模型都不报
	ds = staleDS(t, nil, staleModel("minimax-m4-highspeed", "active"), staleModel("deepseek-flash", ""))
	wantPaths(t, StalePlans(ds, today, PlanStaleDays), StaleModelOff)
	wantPaths(t, StalePlans(staleDS(t, nil), today, PlanStaleDays), StaleModelOff)
}

func TestStaleMapping(t *testing.T) {
	today := staleDay("2026-12-18")
	// models[0] 的 label 是 Auto、call_ids 是 tc-code-latest；扣费里第二行 label 是 Auto
	ds := staleDS(t, nil, staleModel("tc-code", "active", "TC-Code-Latest"))
	items := StalePlans(ds, today, PlanStaleDays)
	wantPaths(t, items, StaleMapping, "models[0].model")
	if m := items[0].Msg; !strings.Contains(m, "tc-code") {
		t.Errorf("Msg 应给出规范 ID：%s", m)
	}
	// label 对上（不区分大小写），扣费行也报
	ds = staleDS(t, nil, staleModel("auto-model", "active", "AUTO"))
	wantPaths(t, StalePlans(ds, today, PlanStaleDays), StaleMapping, "models[0].model", "deductions[1].model")
	// 对上两个模型不报
	ds = staleDS(t, nil, staleModel("a", "active", "auto"), staleModel("b", "active", "auto"))
	wantPaths(t, StalePlans(ds, today, PlanStaleDays), StaleMapping)
	// label 与 call_ids 对上同一个模型只算一个
	ds = staleDS(t, nil, staleModel("auto", "active", "tc-code-latest"))
	wantPaths(t, StalePlans(ds, today, PlanStaleDays), StaleMapping, "models[0].model", "deductions[1].model")
	// 对不上不报
	ds = staleDS(t, nil, staleModel("other", "active", "other-alias"))
	wantPaths(t, StalePlans(ds, today, PlanStaleDays), StaleMapping)
}

func addTier(p *Plan, id, status string, month float64) {
	t := p.Tiers[1]
	t.ID, t.Status = id, status
	t.Quota = &PlanQuota{Unit: "credit", Label: "积分", Windows: []PlanWindow{{Window: "month", Amount: month}}}
	p.Tiers = append(p.Tiers, t)
}

func TestStaleEstimate(t *testing.T) {
	today := staleDay("2026-12-18")
	// 样例：Standard 已有推算，不报
	wantPaths(t, StalePlans(staleDS(t, nil), today, PlanStaleDays), StaleEstimate)

	// 新档位无实测无推算，满足条件：报并给出锚（Lite 780、Standard 无实测）
	ds := staleDS(t, func(p *Plan) { addTier(p, "pro", "on_sale", 3120) })
	items := StalePlans(ds, today, PlanStaleDays)
	wantPaths(t, items, StaleEstimate, "tiers[2].id")
	if m := items[0].Msg; !strings.Contains(m, "tencentcloud-general-token-plan-lite") {
		t.Errorf("应建议 lite 为锚：%s", m)
	}

	// 两个实测档位时取有效额度最接近的一档
	ds = staleDS(t, func(p *Plan) {
		addTier(p, "pro", "on_sale", 3120)
		m := p.Measurements[0]
		m.Tier = p.Tiers[1].ID
		p.Measurements = append(p.Measurements, m)
		p.Estimates = nil
	})
	items = StalePlans(ds, today, PlanStaleDays)
	wantPaths(t, items, StaleEstimate, "tiers[2].id")
	if m := items[0].Msg; !strings.Contains(m, "建议以 tencentcloud-general-token-plan-standard 为锚") {
		t.Errorf("应建议 standard 为锚：%s", m)
	}

	// 按比值而不是差选锚：想要 400，候选 100 与 1000，差分别是 300、600，比值是 4 倍、2.5 倍，应选 1000
	ds = staleDS(t, func(p *Plan) {
		addTier(p, "pro", "on_sale", 400)
		for i, amt := range []float64{100, 1000} {
			p.Tiers[i].Quota = &PlanQuota{Unit: "credit", Label: "积分", Windows: []PlanWindow{{Window: "month", Amount: amt}}}
		}
		m := p.Measurements[0]
		m.Tier = p.Tiers[1].ID
		p.Measurements = append(p.Measurements, m)
		p.Estimates = nil
	})
	items = StalePlans(ds, today, PlanStaleDays)
	wantPaths(t, items, StaleEstimate, "tiers[2].id")
	if m := items[0].Msg; !strings.Contains(m, "建议以 tencentcloud-general-token-plan-standard 为锚") {
		t.Errorf("比值更近的应是 standard（1000）：%s", m)
	}

	// 锚那一轮没有可镜像的行（只剩含赠与对照），不报
	ds = staleDS(t, func(p *Plan) {
		addTier(p, "pro", "on_sale", 3120)
		p.Measurements[0].Entries = p.Measurements[0].Entries[2:]
	})
	wantPaths(t, StalePlans(ds, today, PlanStaleDays), StaleEstimate)
	// 两个实测档位里额度更近的那个没有可镜像的行：建议另一个
	ds = staleDS(t, func(p *Plan) {
		addTier(p, "pro", "on_sale", 3120)
		m := p.Measurements[0]
		m.Tier = p.Tiers[1].ID
		m.Entries = m.Entries[2:]
		p.Measurements = append(p.Measurements, m)
		p.Estimates = nil
	})
	items = StalePlans(ds, today, PlanStaleDays)
	wantPaths(t, items, StaleEstimate, "tiers[2].id")
	if m := items[0].Msg; !strings.Contains(m, "建议以 tencentcloud-general-token-plan-lite 为锚") {
		t.Errorf("standard 没有可镜像的行，应建议 lite：%s", m)
	}

	// 停售的档位不报
	ds = staleDS(t, func(p *Plan) { addTier(p, "pro", "discontinued", 3120) })
	wantPaths(t, StalePlans(ds, today, PlanStaleDays), StaleEstimate)

	// 只有 total 窗口的档位算不出有效额度，不报
	ds = staleDS(t, func(p *Plan) {
		addTier(p, "pro", "on_sale", 3120)
		p.Tiers[2].Quota.Windows = []PlanWindow{{Window: "total", Amount: 100}}
	})
	wantPaths(t, StalePlans(ds, today, PlanStaleDays), StaleEstimate)

	// 额度单位不同，不满足条件，不报
	ds = staleDS(t, func(p *Plan) {
		addTier(p, "pro", "on_sale", 3120)
		p.Tiers[2].Quota.Unit = "request"
	})
	wantPaths(t, StalePlans(ds, today, PlanStaleDays), StaleEstimate)
}

func TestStaleEmptyAndOrder(t *testing.T) {
	if items := StalePlans(&Dataset{}, staleDay("2099-01-01"), PlanStaleDays); len(items) != 0 {
		t.Errorf("没有 plans/ 时应为空：%v", items)
	}
	ds, issues := Load(planFS(nil))
	if issues != nil || len(StalePlans(ds, staleDay("2099-01-01"), PlanStaleDays)) != 0 {
		t.Errorf("没有 plans/ 时应为空：%v", issues)
	}

	// 经 Load 的套餐：按文件名、再按行号排序，行号与字段路径对得上
	raw := string(canonicalPlan(t))
	ds, issues = Load(planFS(map[string]string{"tencentcloud-general-token-plan.json": raw}))
	if issues != nil {
		t.Fatal(issues.Error())
	}
	items := StalePlans(ds, staleDay("2099-01-01"), PlanStaleDays)
	if len(items) < 3 {
		t.Fatalf("items = %v", items)
	}
	for i := 1; i < len(items); i++ {
		a, b := items[i-1], items[i]
		if a.File > b.File || a.File == b.File && a.Line > b.Line {
			t.Errorf("顺序不稳定：%v 在 %v 之前", a, b)
		}
	}
	lines := strings.Split(raw, "\n")
	for _, it := range items {
		if it.Path == "verified_at" && !strings.Contains(lines[it.Line-1], `"verified_at"`) {
			t.Errorf("行号 %d 不是 verified_at：%s", it.Line, lines[it.Line-1])
		}
	}
	if s := items[0].String(); !strings.HasPrefix(s, "plans/tencentcloud-general-token-plan.json:") {
		t.Errorf("String = %s", s)
	}
}
