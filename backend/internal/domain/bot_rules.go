package domain

import (
	"slices"
	"time"
)

// AllowedPhraseIntervalMinutes は一言の間隔 (分) として受け付ける値。どれも 24 時間を割り切り、日をまたいでも区切りがずれない。
var AllowedPhraseIntervalMinutes = []int{20, 30, 60, 90, 120}

var scheduleLocation = mustLoadLocation("Asia/Tokyo")

func mustLoadLocation(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}

// IsTarget は、オンで、対象の配信が今の配信中の配信かを返す。投稿の可否はこの判定で決める。
func (s BotSettings) IsTarget(st LiveState) bool {
	return s.Enabled && st.Status == StatusActive && s.VideoID != "" && s.VideoID == st.VideoID
}

// IsReserved は、オンで、対象の配信が今予約中の配信かを返す。予約中は投稿せず、配信が始まると IsTarget が真になる。
func (s BotSettings) IsReserved(st LiveState) bool {
	return s.Enabled && st.Status == StatusReserved && s.VideoID != "" && s.VideoID == st.VideoID
}

// UsesPhrase は、一言を今の配信の投稿に使うかを返す。今回の一言は、今の配信に紐付けたときだけ使う。
func (s BotSettings) UsesPhrase(ph BotPhrase, st LiveState) bool {
	switch ph.Usage {
	case PhraseUsageAlways:
		return true
	case PhraseUsageOnce:
		return s.OnceVideoID != "" && s.OnceVideoID == st.VideoID
	}
	return false
}

// HasActivePhrase は、毎回か今回の一言が 1 件以上あるかを返す。
func (s BotSettings) HasActivePhrase() bool {
	return CountActivePhrases(s.Phrases) > 0
}

// CountActivePhrases は、毎回か今回の一言の件数を返す。紐付けの無い今回の一言も含める。
func CountActivePhrases(phrases []BotPhrase) int {
	n := 0
	for _, p := range phrases {
		if p.Usage != PhraseUsageOff {
			n++
		}
	}
	return n
}

// LatestRound は、now 以前で最も新しい回の時刻と、その回に投稿する一言の文を返す。回が無ければ zero と nil を返す。
// 回は、投稿に使う一言ごとの最新の区切りのうち最も遅い時刻で、文はその時刻が区切りに当たる一言を一覧の並び順に並べる。
// 一言ごとの区切りは、オンにした時刻・配信が始まった時刻・その一言を変えた時刻のうち最も遅い時刻より後だけを使う。
// 予約中にオンにしたときは、配信の開始の直後に投稿せず、開始の後の最初の区切りから投稿する。
// 古い項目から一言への移行は済んでいる前提で、Phrases だけを使う。
func (s BotSettings) LatestRound(st LiveState, now time.Time) (time.Time, []string) {
	base := s.EnabledAt
	if st.StartedAt.After(base) {
		base = st.StartedAt
	}
	var slot time.Time
	var texts []string
	for _, ph := range s.Phrases {
		// 間隔は入口と移行で検証するが、保存先を直接書き換えた記録で 0 による割り算を起こさないよう、受け付けない間隔の一言は使わない。
		if !s.UsesPhrase(ph, st) || !slices.Contains(AllowedPhraseIntervalMinutes, ph.IntervalMinutes) {
			continue
		}
		lowerBound := base
		if ph.ChangedAt.After(lowerBound) {
			lowerBound = ph.ChangedAt
		}
		t := LatestSlot(now, lowerBound, ph.IntervalMinutes)
		switch {
		case t.IsZero() || t.Before(slot):
		case t.After(slot):
			slot, texts = t, []string{ph.Text}
		default:
			texts = append(texts, ph.Text)
		}
	}
	return slot, texts
}

// LatestSlot は now 以前で最も新しい、JST の 0 時を起点に intervalMinutes で区切った時刻を返す。
// それが lowerBound 以前なら回は無いので zero を返す。
func LatestSlot(now, lowerBound time.Time, intervalMinutes int) time.Time {
	t := now.In(scheduleLocation)
	// 毎時 00 分を起点にすると、1 時間を割り切らない 90 分と 120 分の間隔も 1 時間ごとの区切りになるので、0 時を起点にする。
	day := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, scheduleLocation)
	minutes := int(t.Sub(day) / time.Minute)
	slot := day.Add(time.Duration(minutes/intervalMinutes*intervalMinutes) * time.Minute)
	if !slot.After(lowerBound) {
		return time.Time{}
	}
	return slot
}
