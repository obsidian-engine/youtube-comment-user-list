package domain

import (
	"encoding/json"
	"testing"
	"time"
)

func TestBotRecordsJSONCompatibility(t *testing.T) {
	at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	tests := []struct {
		name string
		got  any
		want string
	}{
		{
			name: "オンにした設定と一言を保存したとき、項目名と値が変わらない",
			got: BotSettings{
				Enabled: true, VideoID: "v1", EnabledAt: at,
				Messages: []string{"hi"}, IntervalMinutes: 15, ConfigSavedAt: at,
				Templates:       []BotTemplate{{Name: "t", Messages: []string{"m"}, IntervalMinutes: 10}},
				Phrases:         []BotPhrase{{ID: "p1", Text: "x", IntervalMinutes: 20, Usage: PhraseUsageOnce, ChangedAt: at}},
				PhrasesMigrated: true, OnceVideoID: "v1",
			},
			want: `{"enabled":true,"videoId":"v1","enabledAt":"2026-12-01T09:00:00Z","messages":["hi"],"intervalMinutes":15,"configSavedAt":"2026-12-01T09:00:00Z","templates":[{"name":"t","messages":["m"],"intervalMinutes":10}],"phrases":[{"id":"p1","text":"x","intervalMinutes":20,"usage":"once","changedAt":"2026-12-01T09:00:00Z"}],"phrasesMigrated":true,"onceVideoId":"v1"}`,
		},
		{
			name: "テンプレートを全部削除した設定を保存したとき、空の一覧が残る",
			got:  BotSettings{Templates: []BotTemplate{}},
			want: `{"enabled":false,"videoId":"","enabledAt":"0001-01-01T00:00:00Z","configSavedAt":"0001-01-01T00:00:00Z","templates":[]}`,
		},
		{
			name: "返信の対象を保存したとき、項目名と値が変わらない",
			got:  ReplyTargetDoc{Targets: []ReplyTarget{{ChannelID: "c1", SetAt: at}}},
			want: `{"targets":[{"channelId":"c1","setAt":"2026-12-01T09:00:00Z"}]}`,
		},
		{
			name: "返信の記録を保存したとき、項目名と値が変わらない",
			got:  ReplyRecordDoc{Records: map[string]ReplyRecord{"c1": {State: ReplyDone, At: at, Sent: true}}},
			want: `{"records":{"c1":{"state":"done","at":"2026-12-01T09:00:00Z","sent":true}}}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, err := json.Marshal(tt.got)
			if err != nil {
				t.Fatal(err)
			}
			if string(b) != tt.want {
				t.Errorf("got  %s\nwant %s", b, tt.want)
			}
		})
	}
}
