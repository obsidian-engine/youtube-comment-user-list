package domain

import (
	"testing"
	"time"
)

func TestBotSettings_IsTargetAndIsReserved(t *testing.T) {
	on := BotSettings{Enabled: true, VideoID: "v1"}
	tests := []struct {
		name         string
		s            BotSettings
		st           LiveState
		wantTarget   bool
		wantReserved bool
	}{
		{name: "オンにした配信が配信中のとき、投稿の対象になる", s: on, st: LiveState{Status: StatusActive, VideoID: "v1"}, wantTarget: true},
		{name: "オンにした配信が予約中のとき、予約中と判定する", s: on, st: LiveState{Status: StatusReserved, VideoID: "v1"}, wantReserved: true},
		{name: "別の配信が配信中のとき、どちらにも当たらない", s: on, st: LiveState{Status: StatusActive, VideoID: "v2"}},
		{name: "オフのとき、どちらにも当たらない", s: BotSettings{VideoID: "v1"}, st: LiveState{Status: StatusActive, VideoID: "v1"}},
		{name: "動画 ID が空のとき、どちらにも当たらない", s: BotSettings{Enabled: true}, st: LiveState{Status: StatusActive}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.s.IsTarget(tt.st); got != tt.wantTarget {
				t.Errorf("IsTarget: got %v, want %v", got, tt.wantTarget)
			}
			if got := tt.s.IsReserved(tt.st); got != tt.wantReserved {
				t.Errorf("IsReserved: got %v, want %v", got, tt.wantReserved)
			}
		})
	}
}

func TestBotSettings_UsesPhrase(t *testing.T) {
	st := LiveState{VideoID: "v1"}
	tests := []struct {
		name  string
		s     BotSettings
		usage PhraseUsage
		want  bool
	}{
		{name: "毎回の一言は使う", usage: PhraseUsageAlways, want: true},
		{name: "使わない一言は使わない", usage: PhraseUsageOff},
		{name: "今回の一言を今の配信に紐付けたとき、使う", s: BotSettings{OnceVideoID: "v1"}, usage: PhraseUsageOnce, want: true},
		{name: "今回の一言を別の配信に紐付けたとき、使わない", s: BotSettings{OnceVideoID: "v2"}, usage: PhraseUsageOnce},
		{name: "今回の一言をどの配信にも紐付けていないとき、使わない", usage: PhraseUsageOnce},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.s.UsesPhrase(BotPhrase{Usage: tt.usage}, st); got != tt.want {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestBotSettings_HasActivePhrase(t *testing.T) {
	tests := []struct {
		name    string
		phrases []BotPhrase
		want    bool
	}{
		{name: "一言が 0 件のとき、使う一言は無い"},
		{name: "全部が使わない一言のとき、使う一言は無い", phrases: []BotPhrase{{Usage: PhraseUsageOff}}},
		{name: "今回の一言が 1 件あるとき、使う一言がある", phrases: []BotPhrase{{Usage: PhraseUsageOff}, {Usage: PhraseUsageOnce}}, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := (BotSettings{Phrases: tt.phrases}).HasActivePhrase(); got != tt.want {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestBotSettings_LatestRound(t *testing.T) {
	jst := time.FixedZone("JST", 9*3600)
	at := func(h, m int) time.Time { return time.Date(2026, 12, 1, h, m, 0, 0, jst) }
	st := LiveState{Status: StatusActive, VideoID: "v1", StartedAt: at(10, 0)}
	tests := []struct {
		name      string
		s         BotSettings
		now       time.Time
		wantSlot  time.Time
		wantTexts []string
	}{
		{
			name: "区切りが同じ一言が 2 件あるとき、一覧の並び順に両方を返す",
			s: BotSettings{EnabledAt: at(9, 0), Phrases: []BotPhrase{
				{Text: "a", IntervalMinutes: 20, Usage: PhraseUsageAlways},
				{Text: "b", IntervalMinutes: 30, Usage: PhraseUsageAlways},
			}},
			now: at(11, 5), wantSlot: at(11, 0), wantTexts: []string{"a", "b"},
		},
		{
			name: "区切りが違うとき、最も遅い区切りの一言だけを返す",
			s: BotSettings{EnabledAt: at(9, 0), Phrases: []BotPhrase{
				{Text: "a", IntervalMinutes: 20, Usage: PhraseUsageAlways},
				{Text: "b", IntervalMinutes: 60, Usage: PhraseUsageAlways},
			}},
			now: at(11, 25), wantSlot: at(11, 20), wantTexts: []string{"a"},
		},
		{
			name: "配信の開始の後に区切りが無いとき、回は無い",
			s:    BotSettings{EnabledAt: at(9, 0), Phrases: []BotPhrase{{Text: "a", IntervalMinutes: 20, Usage: PhraseUsageAlways}}},
			now:  at(10, 10),
		},
		{
			name: "受け付けない間隔の一言は使わない",
			s:    BotSettings{EnabledAt: at(9, 0), Phrases: []BotPhrase{{Text: "a", IntervalMinutes: 0, Usage: PhraseUsageAlways}}},
			now:  at(11, 5),
		},
		{
			name: "一言を変えた時刻より前の区切りは使わない",
			s:    BotSettings{EnabledAt: at(9, 0), Phrases: []BotPhrase{{Text: "a", IntervalMinutes: 60, Usage: PhraseUsageAlways, ChangedAt: at(11, 0)}}},
			now:  at(11, 30),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			slot, texts := tt.s.LatestRound(st, tt.now)
			if !slot.Equal(tt.wantSlot) {
				t.Errorf("slot: got %v, want %v", slot, tt.wantSlot)
			}
			if len(texts) != len(tt.wantTexts) {
				t.Fatalf("texts: got %v, want %v", texts, tt.wantTexts)
			}
			for i := range texts {
				if texts[i] != tt.wantTexts[i] {
					t.Errorf("texts: got %v, want %v", texts, tt.wantTexts)
				}
			}
		})
	}
}

func TestReplyRecordDoc_CountSent(t *testing.T) {
	since := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	doc := ReplyRecordDoc{Records: map[string]ReplyRecord{
		"before":  {Sent: true, At: since.Add(-time.Second)},
		"same":    {Sent: true, At: since},
		"after":   {Sent: true, At: since.Add(time.Hour)},
		"notSent": {Sent: false, At: since.Add(time.Hour)},
	}}
	if got := doc.CountSent(since); got != 2 {
		t.Errorf("since 以降に送った件数: got %d, want 2", got)
	}
}
