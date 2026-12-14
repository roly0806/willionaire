package tools

import (
	"strings"
	"testing"
)

// bar 是測試用的簡便建構子，成交量直接用「股」。
func bar(date string, open, high, low, close float64, shares int64) DailyKLine {
	return DailyKLine{Date: date, StockID: "2383", Open: open, Max: high, Min: low, Close: close, TradingVolume: shares}
}

func TestSummarizeKLines_Empty(t *testing.T) {
	if _, ok := SummarizeKLines(nil); ok {
		t.Error("空資料不應產生摘要")
	}
}

func TestSummarizeKLines_AllNoPrice(t *testing.T) {
	if _, ok := SummarizeKLines([]DailyKLine{bar("2026-01-01", 0, 0, 0, 0, 0)}); ok {
		t.Error("全部沒有成交價時不應產生摘要")
	}
}

func TestSummarizeKLines_SingleBar(t *testing.T) {
	s, ok := SummarizeKLines([]DailyKLine{bar("2026-01-01", 100, 110, 90, 105, 1000)})
	if !ok {
		t.Fatal("預期產生摘要")
	}
	if s.HasPrevClose {
		t.Error("只有 1 筆資料時不應有前一交易日收盤")
	}
	if s.HasVolumeAvgShort || s.HasVolumeAvgLong {
		t.Error("資料不足時不應計算均量")
	}
	got := FormatSummaryForPrompt(s)
	if !strings.Contains(got, "單日漲跌: 資料不足") || !strings.Contains(got, "資料不足") {
		t.Errorf("預期摘要標示資料不足，實際為 %q", got)
	}
}

func TestSummarizeKLines_RealSample2383(t *testing.T) {
	// 取自 FinMind 2026-12-07 ~ 2026-12-11 的 2383 真實資料。
	klines := []DailyKLine{
		bar("2026-12-07", 4230, 4315, 4025, 4025, 5228889),
		bar("2026-12-08", 3835, 4145, 3825, 3980, 4613289),
		bar("2026-12-09", 3890, 4040, 3830, 3915, 3039935),
		bar("2026-12-10", 4165, 4215, 3945, 3970, 4151501),
		bar("2026-12-11", 3650, 3710, 3575, 3590, 2857499),
	}
	s, ok := SummarizeKLines(klines)
	if !ok {
		t.Fatal("預期產生摘要")
	}
	if s.High != 4315 || s.HighDate != "2026-12-07" {
		t.Errorf("區間最高價錯誤: %.2f %s", s.High, s.HighDate)
	}
	if s.Low != 3575 || s.LowDate != "2026-12-11" {
		t.Errorf("區間最低價錯誤: %.2f %s", s.Low, s.LowDate)
	}
	if s.DayChange != -380 || s.DayChangePct != -9.57 {
		t.Errorf("單日漲跌錯誤: %.2f %.2f", s.DayChange, s.DayChangePct)
	}
	if s.RangeChange != -435 || s.RangeChangePct != -10.81 {
		t.Errorf("區間累計漲跌錯誤: %.2f %.2f", s.RangeChange, s.RangeChangePct)
	}
	if s.LastLowIsRangeLow != true || s.LastHighIsRangeHigh != false {
		t.Errorf("最新一日是否為區間極值判斷錯誤: high=%v low=%v", s.LastHighIsRangeHigh, s.LastLowIsRangeLow)
	}
	if s.VolumeLast != 2857 {
		t.Errorf("最新一日成交量錯誤: %d", s.VolumeLast)
	}
	// 最新一日（12/11）收盤低於前一日，但 12/10 收盤高於 12/09，所以連續下跌只有 1 天。
	if s.CloseDownStreak != 1 {
		t.Errorf("收盤連續下跌天數錯誤: %d", s.CloseDownStreak)
	}
	// 量：5229, 4613, 3040, 4152, 2857。最新一日減少，但前一日增加，所以連續減少 1 天。
	if s.VolumeDownStreak != 1 {
		t.Errorf("成交量連續減少天數錯誤: %d", s.VolumeDownStreak)
	}
	// 12/11 最高價 3710 低於 12/10 最低價 3945，是向下跳空。
	if len(s.Gaps) != 1 || s.Gaps[0].Date != "2026-12-11" || s.Gaps[0].Direction != "down" || s.Gaps[0].Lower != 3710 || s.Gaps[0].Upper != 3945 {
		t.Errorf("跳空缺口判斷錯誤: %v", s.Gaps)
	}
}

func TestSummarizeKLines_VolumeAverageExcludesLatest(t *testing.T) {
	var klines []DailyKLine
	// 最新一日之前的 5 日各 1000 張，最新一日 10000 張。均量應為 1000，而不是被最新一日拉高。
	for _, d := range []string{"2026-01-01", "2026-01-02", "2026-01-03", "2026-01-04", "2026-01-05"} {
		klines = append(klines, bar(d, 100, 100, 100, 100, 1_000_000))
	}
	klines = append(klines, bar("2026-01-06", 100, 100, 100, 100, 10_000_000))
	s, _ := SummarizeKLines(klines)
	if !s.HasVolumeAvgShort || s.VolumeAvgShort != 1000 {
		t.Errorf("最新一日之前 5 個交易日的均量應為 1000，實際 ok=%v avg=%.2f", s.HasVolumeAvgShort, s.VolumeAvgShort)
	}
	if s.HasVolumeAvgLong {
		t.Error("資料不足 20 筆時不應計算 20 日均量")
	}
}

func TestSummarizeKLines_Gaps(t *testing.T) {
	klines := []DailyKLine{
		bar("2026-01-01", 100, 105, 95, 100, 1000),
		bar("2026-01-02", 110, 115, 108, 112, 1000), // 最低 108 > 前日最高 105，向上跳空
		bar("2026-01-03", 100, 104, 98, 100, 1000),  // 最高 104 < 前日最低 108，向下跳空
	}
	s, _ := SummarizeKLines(klines)
	if len(s.Gaps) != 2 {
		t.Fatalf("預期 2 個缺口，實際 %v", s.Gaps)
	}
	if s.Gaps[0].Direction != "up" || s.Gaps[0].Lower != 105 || s.Gaps[0].Upper != 108 {
		t.Errorf("向上缺口錯誤: %+v", s.Gaps[0])
	}
	if s.Gaps[1].Direction != "down" || s.Gaps[1].Lower != 104 || s.Gaps[1].Upper != 108 {
		t.Errorf("向下缺口錯誤: %+v", s.Gaps[1])
	}
}

func TestSummarizeKLines_SkipsNoPriceAndFlagsFlat(t *testing.T) {
	klines := []DailyKLine{
		bar("2026-01-01", 100, 110, 90, 105, 1000),
		bar("2026-01-02", 0, 0, 0, 0, 0), // 無成交價，不可讓最低價變成 0
		bar("2026-01-03", 108, 108, 108, 108, 100),
	}
	s, ok := SummarizeKLines(klines)
	if !ok {
		t.Fatal("預期產生摘要")
	}
	if s.Low != 90 || s.BarCount != 2 {
		t.Errorf("無成交價的資料列應被排除，實際 low=%.2f count=%d", s.Low, s.BarCount)
	}
	if len(s.NoPriceDates) != 1 || s.NoPriceDates[0] != "2026-01-02" {
		t.Errorf("應記錄無成交價日期，實際 %v", s.NoPriceDates)
	}
	if len(s.FlatDates) != 1 || s.FlatDates[0] != "2026-01-03" {
		t.Errorf("應標記開高低收相同的日期，實際 %v", s.FlatDates)
	}
}

func TestSummarizeKLines_StreakZeroWhenLatestNotDown(t *testing.T) {
	klines := []DailyKLine{
		bar("2026-01-01", 100, 100, 100, 100, 1000),
		bar("2026-01-02", 90, 90, 90, 90, 900),
		bar("2026-01-03", 95, 95, 95, 95, 950),
	}
	s, _ := SummarizeKLines(klines)
	if s.CloseDownStreak != 0 || s.VolumeDownStreak != 0 {
		t.Errorf("最新一日沒有下跌或減量時連續天數應為 0，實際 close=%d volume=%d", s.CloseDownStreak, s.VolumeDownStreak)
	}
}

func TestFormatKLineReport_Empty(t *testing.T) {
	if got := FormatKLineReport(nil); got != "（查無資料）" {
		t.Errorf("空資料應回傳查無資料，實際 %q", got)
	}
}

func TestFormatKLineReport_ContainsSummaryAndTable(t *testing.T) {
	got := FormatKLineReport([]DailyKLine{
		bar("2026-12-10", 4165, 4215, 3945, 3970, 4151501),
		bar("2026-12-11", 3650, 3710, 3575, 3590, 2857499),
	})
	for _, want := range []string{
		"【摘要】",
		"【日K】",
		"單日漲跌: -380.00 元（-9.57%）",
		"成交量(張)",
		"最新一日之前 5 個交易日的平均成交量: 資料不足",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("預期輸出包含 %q，實際為 %q", want, got)
		}
	}
}
