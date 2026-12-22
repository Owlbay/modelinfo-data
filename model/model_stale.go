package model

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Owlbay/modelinfo-data/jsonx"
)

// Stale 报告模型与套餐中随日期变化的待处理项，按文件名、行号排序。
func Stale(ds *Dataset, today time.Time, days int) []StaleItem {
	out := append(StaleModels(ds, today), StalePlans(ds, today, days)...)
	slices.SortStableFunc(out, func(a, b StaleItem) int {
		if c := strings.Compare(a.File, b.File); c != 0 {
			return c
		}
		return a.Line - b.Line
	})
	return out
}

// StaleModels 报告 shutdown_date 已早于今天、但 status 仍是 active 或 deprecated 的模型。
// 它不是校验：普通 Validate 不因日期已过而报错，避免时间一到 CI 自动失败。
// 没有模型、或没有符合条件的项时返回 nil。日期按自然日比较，today 只取年月日；
// shutdown_date 当天不报。
func StaleModels(ds *Dataset, today time.Time) []StaleItem {
	if ds == nil || len(ds.Models) == 0 {
		return nil
	}
	now := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)
	var out []StaleItem
	for _, mf := range ds.Models {
		m := mf.Model
		if m.Info.Status != "active" && m.Info.Status != "deprecated" {
			continue
		}
		if m.Info.Lifecycle == nil || m.Info.Lifecycle.ShutdownDate == nil {
			continue
		}
		d, err := time.Parse("2006-01-02", *m.Info.Lifecycle.ShutdownDate)
		if err != nil || !d.Before(now) {
			continue
		}
		at := "info.lifecycle.shutdown_date"
		out = append(out, StaleItem{
			File: mf.Path,
			Line: jsonx.Locate(mf.Raw, at),
			Path: at,
			Kind: StaleShutdown,
			Msg:  fmt.Sprintf("停用日期 %s 已过，但 status 仍为 %s，去官方页面确认后更新状态", *m.Info.Lifecycle.ShutdownDate, m.Info.Status),
		})
	}
	slices.SortStableFunc(out, func(a, b StaleItem) int {
		if c := strings.Compare(a.File, b.File); c != 0 {
			return c
		}
		return a.Line - b.Line
	})
	return out
}
