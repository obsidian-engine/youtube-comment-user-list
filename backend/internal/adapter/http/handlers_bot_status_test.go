package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/adapter/memory"
	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/domain"
	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/port"
	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/usecase"
)

type recordingChatPoster struct{ calls []string }

func (p *recordingChatPoster) PostMessage(_ context.Context, _, text string) error {
	p.calls = append(p.calls, text)
	return nil
}

type fixedClock struct{ t time.Time }

func (c fixedClock) Now() time.Time { return c.t }

// 予約中にオンにした bot が、/status で配信の開始を知った直後に投稿しないことを、画面からの要求の経路で確かめる
func TestStatus_DoesNotPostRightAfterReservedLiveStarts(t *testing.T) {
	jst := time.FixedZone("JST", 9*60*60)
	started := time.Date(2026, 12, 2, 10, 2, 0, 0, jst)
	state := memory.NewStateRepo()
	if err := state.Set(context.Background(), domain.LiveState{Status: domain.StatusActive, VideoID: "v1", LiveChatID: "chat1", StartedAt: started}); err != nil {
		t.Fatal(err)
	}
	store := memory.NewBotSettingsStore()
	reserved := port.BotSettings{Enabled: true, VideoID: "v1", EnabledAt: time.Date(2026, 12, 2, 9, 40, 0, 0, jst)}
	if err := store.Save(context.Background(), reserved, 0); err != nil {
		t.Fatal(err)
	}
	clock := fixedClock{t: started.Add(30 * time.Second)}
	poster := &recordingChatPoster{}
	sched := &usecase.ScheduledPoster{Store: store, Poster: usecase.NewPacedPoster(poster, clock, usecase.PostSpacing), Clock: clock}
	// 予約中にオンにしたときと同じく、保存した設定を反映した状態から始める
	sched.Apply(reserved)
	h := &Handlers{Status: &usecase.Status{Users: memory.NewUserRepo(), State: state}, Scheduler: sched}
	router := NewRouter(h, "http://localhost:5173", "")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/status", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if len(poster.calls) != 0 {
		t.Fatalf("配信の開始の直後に投稿した: %v", poster.calls)
	}
}

// 予約中に今回にした一言が、/status で配信の開始を知ったときに今の配信へ紐付けて保存され、開始の後の最初の区切りで投稿されることを、画面からの要求の経路で確かめる
func TestStatus_BindsOncePhraseWhenReservedLiveStarts(t *testing.T) {
	jst := time.FixedZone("JST", 9*60*60)
	started := time.Date(2026, 12, 2, 10, 2, 0, 0, jst)
	state := memory.NewStateRepo()
	if err := state.Set(context.Background(), domain.LiveState{Status: domain.StatusActive, VideoID: "v1", LiveChatID: "chat1", StartedAt: started}); err != nil {
		t.Fatal(err)
	}
	store := memory.NewBotSettingsStore()
	reserved := port.BotSettings{
		Enabled: true, VideoID: "v1", EnabledAt: time.Date(2026, 12, 2, 9, 40, 0, 0, jst), PhrasesMigrated: true,
		Phrases: []port.BotPhrase{{ID: "x", Text: "今回の一言", IntervalMinutes: 20, Usage: port.PhraseUsageOnce}},
	}
	if err := store.Save(context.Background(), reserved, 0); err != nil {
		t.Fatal(err)
	}
	clock := &stepClock{t: started.Add(30 * time.Second)}
	poster := &recordingChatPoster{}
	sched := &usecase.ScheduledPoster{Store: store, Poster: usecase.NewPacedPoster(poster, clock, usecase.PostSpacing), Clock: clock}
	sched.Apply(reserved)
	h := &Handlers{Status: &usecase.Status{Users: memory.NewUserRepo(), State: state}, Scheduler: sched}
	router := NewRouter(h, "http://localhost:5173", "")
	get := func() {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/status", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}
	}

	get()
	if s, _, _ := store.Load(context.Background()); s.OnceVideoID != "v1" {
		t.Fatalf("配信の開始で紐付けを保存しなかった: %+v", s)
	}
	if len(poster.calls) != 0 {
		t.Fatalf("配信の開始の直後に投稿した: %v", poster.calls)
	}
	clock.t = time.Date(2026, 12, 2, 10, 20, 0, 0, jst)
	get()
	if len(poster.calls) != 1 || poster.calls[0] != "今回の一言" {
		t.Fatalf("開始の後の最初の区切りで投稿しなかった: %v", poster.calls)
	}
}

type stepClock struct{ t time.Time }

func (c *stepClock) Now() time.Time { return c.t }
