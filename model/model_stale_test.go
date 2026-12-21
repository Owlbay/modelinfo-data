package model

import (
	"strings"
	"testing"
)

func TestStaleShutdownDate(t *testing.T) {
	raw := withNewFields(t, "")
	m, n, err := CheckModel(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	mf := ModelFile{File: File{Path: "models/qwen3.8-max.json", Raw: raw, Node: n}, Model: m}
	ds := &Dataset{Models: []ModelFile{mf}}

	// shutdown_date 为 2027-06-01：当天与之前都不报
	if items := StaleModels(ds, staleDay("2027-06-01")); len(items) != 0 {
		t.Errorf("停用当天不应报：%v", items)
	}
	if items := StaleModels(ds, staleDay("2027-05-31")); len(items) != 0 {
		t.Errorf("停用日前不应报：%v", items)
	}

	items := StaleModels(ds, staleDay("2027-06-02"))
	if len(items) != 1 || items[0].Path != "info.lifecycle.shutdown_date" || items[0].Kind != StaleShutdown {
		t.Fatalf("过期后应报告：%v", items)
	}
	if !strings.Contains(items[0].Msg, "2027-06-01") || !strings.Contains(items[0].Msg, "active") {
		t.Errorf("说明 = %s", items[0].Msg)
	}
	if items[0].Line < 1 {
		t.Errorf("应定位到行号：%+v", items[0])
	}

	// deprecated 同样报告
	m.Info.Status = "deprecated"
	ds.Models[0].Model = m
	if items := StaleModels(ds, staleDay("2027-06-02")); len(items) != 1 {
		t.Errorf("deprecated 过期也应报：%v", items)
	}

	// retired、preview 不报
	m.Info.Status = "retired"
	ds.Models[0].Model = m
	if items := StaleModels(ds, staleDay("2027-06-02")); len(items) != 0 {
		t.Errorf("retired 不应报：%v", items)
	}

	// 普通校验不因日期已过而失败
	if err := Validate(mf.Model, nil); err != nil {
		t.Errorf("过期 shutdown_date 不应使 Validate 失败：%v", err)
	}

	if items := Stale(&Dataset{}, staleDay("2099-01-01"), PlanStaleDays); len(items) != 0 {
		t.Errorf("空数据集应为空：%v", items)
	}
}
