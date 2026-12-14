// 2026-12-14：日 K 摘要。真實測試發現模型會算錯或誇大可由資料直接判定的事實
// （例如把反彈高點說成「創高」、引用不存在的日期）。這類事實改由程式計算，
// 以【摘要】區塊附在日 K 資料前面交給模型，模型只需引用，不必自行估算。
//
// 摘要只放「事實」，不放「判斷」：不輸出「爆量」「偏空」這類詞，
// 只輸出成交量倍數、連續天數等可驗證的數字。判斷仍由模型負責，
// 但 system prompt 要求使用這類詞時必須附上摘要中的依據數字。
package tools

import (
	"fmt"
	"math"
	"strings"
)

const (
	volumeAvgShortWindow = 5
	volumeAvgLongWindow  = 20
)

// PriceGap 代表一個跳空缺口。
//
// 定義（只看相鄰兩個有成交價的交易日）：
//   - 向上跳空：今日最低價 > 前一日最高價。缺口區間為 [前一日最高價, 今日最低價]。
//   - 向下跳空：今日最高價 < 前一日最低價。缺口區間為 [今日最高價, 前一日最低價]。
//
// 只記錄事實，不判斷缺口是否會回補。
type PriceGap struct {
	Date      string
	Direction string // "up" 或 "down"
	Lower     float64
	Upper     float64
}

// KLineSummary 是由日 K 資料計算出的事實摘要。
//
// 計算前會先排除 Close <= 0 的資料列：FinMind 文件說明，當日無公告成交價時
// 開高低收皆為 0（不是資料錯誤），若納入計算會讓最低價變成 0。
type KLineSummary struct {
	StockID   string
	StartDate string
	EndDate   string
	BarCount  int // 納入計算的資料筆數（已排除無成交價的日子）

	High     float64
	HighDate string // 多日同價時取最近的一日
	Low      float64
	LowDate  string

	FirstClose float64
	LastClose  float64

	// 只有 1 筆資料時沒有前一交易日，HasPrevClose 為 false。
	HasPrevClose bool
	PrevClose    float64
	DayChange    float64 // LastClose - PrevClose
	DayChangePct float64

	RangeChange    float64 // LastClose - FirstClose
	RangeChangePct float64

	LastHighIsRangeHigh bool
	LastLowIsRangeLow   bool

	VolumeLast int64 // 張

	// 均量不包含最新一日，否則「今日量 / 均量」會被今日自己影響。
	// 最新一日之前的資料不足 N 筆時，對應的 Has 欄位為 false。
	HasVolumeAvgShort bool
	VolumeAvgShort    float64
	HasVolumeAvgLong  bool
	VolumeAvgLong     float64
	VolumeVsAvgLong   float64 // VolumeLast / VolumeAvgLong

	CloseDownStreak  int // 從最新一日往回，收盤價連續低於前一日的天數
	VolumeDownStreak int // 從最新一日往回，成交量連續低於前一日的天數

	Gaps []PriceGap

	NoPriceDates []string // Close <= 0、未納入計算的日期
	FlatDates    []string // 開=高=低=收 的日期（可能是資料異常或特殊交易日）
}

// SummarizeKLines 由日 K 資料計算摘要。資料為空、或全部都沒有成交價時，
// 第二個回傳值為 false。
func SummarizeKLines(klines []DailyKLine) (KLineSummary, bool) {
	var s KLineSummary
	bars := make([]DailyKLine, 0, len(klines))
	for _, k := range klines {
		if k.Close <= 0 {
			s.NoPriceDates = append(s.NoPriceDates, k.Date)
			continue
		}
		bars = append(bars, k)
		if k.Open == k.Max && k.Max == k.Min && k.Min == k.Close {
			s.FlatDates = append(s.FlatDates, k.Date)
		}
	}
	if len(bars) == 0 {
		return KLineSummary{}, false
	}

	first, last := bars[0], bars[len(bars)-1]
	s.StockID = last.StockID
	s.StartDate, s.EndDate = first.Date, last.Date
	s.BarCount = len(bars)
	s.FirstClose, s.LastClose = first.Close, last.Close

	s.High, s.HighDate = last.Max, last.Date
	s.Low, s.LowDate = last.Min, last.Date
	for i := len(bars) - 1; i >= 0; i-- {
		if bars[i].Max > s.High {
			s.High, s.HighDate = bars[i].Max, bars[i].Date
		}
		if bars[i].Min < s.Low {
			s.Low, s.LowDate = bars[i].Min, bars[i].Date
		}
	}
	s.LastHighIsRangeHigh = last.Max == s.High
	s.LastLowIsRangeLow = last.Min == s.Low

	if len(bars) >= 2 {
		prev := bars[len(bars)-2]
		s.HasPrevClose = true
		s.PrevClose = prev.Close
		s.DayChange = last.Close - prev.Close
		s.DayChangePct = pctChange(s.DayChange, prev.Close)
	}
	s.RangeChange = last.Close - first.Close
	s.RangeChangePct = pctChange(s.RangeChange, first.Close)

	s.VolumeLast = sharesToLots(last.TradingVolume)
	if avg, ok := avgLotsBefore(bars, volumeAvgShortWindow); ok {
		s.HasVolumeAvgShort, s.VolumeAvgShort = true, avg
	}
	if avg, ok := avgLotsBefore(bars, volumeAvgLongWindow); ok && avg > 0 {
		s.HasVolumeAvgLong, s.VolumeAvgLong = true, avg
		s.VolumeVsAvgLong = round2(float64(s.VolumeLast) / avg)
	}

	s.CloseDownStreak = streak(bars, func(cur, prev DailyKLine) bool { return cur.Close < prev.Close })
	s.VolumeDownStreak = streak(bars, func(cur, prev DailyKLine) bool {
		return sharesToLots(cur.TradingVolume) < sharesToLots(prev.TradingVolume)
	})

	for i := 1; i < len(bars); i++ {
		prev, cur := bars[i-1], bars[i]
		switch {
		case cur.Min > prev.Max:
			s.Gaps = append(s.Gaps, PriceGap{Date: cur.Date, Direction: "up", Lower: prev.Max, Upper: cur.Min})
		case cur.Max < prev.Min:
			s.Gaps = append(s.Gaps, PriceGap{Date: cur.Date, Direction: "down", Lower: cur.Max, Upper: prev.Min})
		}
	}

	return s, true
}

// pctChange 回傳 change 相對 base 的百分比，四捨五入到小數點後 2 位。
func pctChange(change, base float64) float64 {
	if base == 0 {
		return 0
	}
	return round2(change / base * 100)
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

// avgLotsBefore 計算最新一日之前 n 筆的平均成交量（張）。資料不足時回傳 false。
func avgLotsBefore(bars []DailyKLine, n int) (float64, bool) {
	if len(bars)-1 < n {
		return 0, false
	}
	var sum int64
	for _, b := range bars[len(bars)-1-n : len(bars)-1] {
		sum += sharesToLots(b.TradingVolume)
	}
	return round2(float64(sum) / float64(n)), true
}

// streak 從最新一日往回，計算連續滿足 cond(當日, 前一日) 的天數。
func streak(bars []DailyKLine, cond func(cur, prev DailyKLine) bool) int {
	n := 0
	for i := len(bars) - 1; i >= 1; i-- {
		if !cond(bars[i], bars[i-1]) {
			break
		}
		n++
	}
	return n
}

// FormatSummaryForPrompt 把摘要整理成【摘要】區塊的文字。
func FormatSummaryForPrompt(s KLineSummary) string {
	var sb strings.Builder
	sb.WriteString("【摘要】（以下數字由程式依日 K 資料計算）\n")
	fmt.Fprintf(&sb, "股票代號: %s\n", s.StockID)
	fmt.Fprintf(&sb, "資料區間: %s ~ %s（%d 筆）\n", s.StartDate, s.EndDate, s.BarCount)
	fmt.Fprintf(&sb, "區間最高價: %.2f 元（%s）\n", s.High, s.HighDate)
	fmt.Fprintf(&sb, "區間最低價: %.2f 元（%s）\n", s.Low, s.LowDate)
	fmt.Fprintf(&sb, "最新收盤: %.2f 元（%s）\n", s.LastClose, s.EndDate)
	if s.HasPrevClose {
		fmt.Fprintf(&sb, "前一交易日收盤: %.2f 元\n", s.PrevClose)
		fmt.Fprintf(&sb, "單日漲跌: %+.2f 元（%+.2f%%）\n", s.DayChange, s.DayChangePct)
	} else {
		sb.WriteString("單日漲跌: 資料不足（只有 1 筆資料，沒有前一交易日收盤）\n")
	}
	fmt.Fprintf(&sb, "區間第一日收盤: %.2f 元\n", s.FirstClose)
	fmt.Fprintf(&sb, "區間累計漲跌: %+.2f 元（%+.2f%%）\n", s.RangeChange, s.RangeChangePct)
	fmt.Fprintf(&sb, "最新一日最高價是否等於區間最高價: %s\n", yesNo(s.LastHighIsRangeHigh))
	fmt.Fprintf(&sb, "最新一日最低價是否等於區間最低價: %s\n", yesNo(s.LastLowIsRangeLow))
	fmt.Fprintf(&sb, "最新一日成交量: %d 張\n", s.VolumeLast)
	// 「最新一日之前 N 個交易日」避免「前 N 日」被理解成區間開頭的 N 天。
	fmt.Fprintf(&sb, "最新一日之前 %d 個交易日的平均成交量: %s\n", volumeAvgShortWindow, avgText(s.HasVolumeAvgShort, s.VolumeAvgShort))
	fmt.Fprintf(&sb, "最新一日之前 %d 個交易日的平均成交量: %s\n", volumeAvgLongWindow, avgText(s.HasVolumeAvgLong, s.VolumeAvgLong))
	if s.HasVolumeAvgLong {
		fmt.Fprintf(&sb, "最新一日成交量 / 其前 %d 個交易日平均: %.2f 倍\n", volumeAvgLongWindow, s.VolumeVsAvgLong)
	}
	fmt.Fprintf(&sb, "收盤價連續下跌天數（自最新一日往回）: %d\n", s.CloseDownStreak)
	fmt.Fprintf(&sb, "成交量連續減少天數（自最新一日往回）: %d\n", s.VolumeDownStreak)

	if len(s.Gaps) == 0 {
		sb.WriteString("跳空缺口: 無\n")
	} else {
		sb.WriteString("跳空缺口:\n")
		for _, g := range s.Gaps {
			dir := "向上"
			if g.Direction == "down" {
				dir = "向下"
			}
			fmt.Fprintf(&sb, "- %s %s跳空，缺口區間 %.2f ~ %.2f 元\n", g.Date, dir, g.Lower, g.Upper)
		}
	}

	fmt.Fprintf(&sb, "無成交價、未納入計算的日期: %s\n", dateList(s.NoPriceDates))
	fmt.Fprintf(&sb, "開=高=低=收的日期: %s\n", dateList(s.FlatDates))
	return sb.String()
}

// FormatKLineReport 組合工具回傳給模型的完整內容：【摘要】+【日K】。
// 沒有任何資料時只回傳「（查無資料）」，不產生摘要。
func FormatKLineReport(klines []DailyKLine) string {
	if len(klines) == 0 {
		return "（查無資料）"
	}
	var sb strings.Builder
	if s, ok := SummarizeKLines(klines); ok {
		sb.WriteString(FormatSummaryForPrompt(s))
	} else {
		sb.WriteString("【摘要】所有資料列都沒有成交價，無法計算摘要。\n")
	}
	sb.WriteString("\n【日K】\n")
	sb.WriteString(FormatKLinesForPrompt(klines))
	return sb.String()
}

func yesNo(b bool) string {
	if b {
		return "是"
	}
	return "否"
}

func avgText(ok bool, v float64) string {
	if !ok {
		return "資料不足"
	}
	return fmt.Sprintf("%.2f 張", v)
}

func dateList(dates []string) string {
	if len(dates) == 0 {
		return "無"
	}
	return strings.Join(dates, ", ")
}
