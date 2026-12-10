package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/adapter/memory"
	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/domain"
	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/port"
)

func newBotSettingsFixture(t *testing.T, st domain.LiveState) (*BotSettingsUsecase, *memory.BotSettingsStore) {
	t.Helper()
	state := memory.NewStateRepo()
	if err := state.Set(context.Background(), st); err != nil {
		t.Fatal(err)
	}
	store := memory.NewBotSettingsStore()
	clock := &mutableClock{t: time.Date(2026, 12, 2, 10, 5, 0, 0, jst)}
	sched := &ScheduledPoster{Store: store, Poster: NewPacedPoster(&fakePoster{}, clock, PostSpacing), Clock: clock}
	return &BotSettingsUsecase{Store: store, State: state, Clock: clock, Scheduler: sched}, store
}

func TestBotSettings_EnableWhileLive(t *testing.T) {
	uc, store := newBotSettingsFixture(t, domain.LiveState{Status: domain.StatusActive, VideoID: "v1"})
	out, err := uc.Set(context.Background(), true)
	if err != nil || !out.Enabled || !out.Live {
		t.Fatalf("out=%+v err=%v", out, err)
	}
	s, _, _ := store.Load(context.Background())
	if !s.Enabled || s.VideoID != "v1" || s.EnabledAt.IsZero() {
		t.Fatalf("保存先 = %+v", s)
	}
}

func TestBotSettings_EnableRejectedWhenNotLive(t *testing.T) {
	uc, store := newBotSettingsFixture(t, domain.LiveState{Status: domain.StatusWaiting})
	_, err := uc.Set(context.Background(), true)
	var apiErr *domain.APIError
	if !errors.As(err, &apiErr) || apiErr.Code != domain.ErrCodeConflict {
		t.Fatalf("err = %v, want conflict", err)
	}
	_, ver, _ := store.Load(context.Background())
	if ver != 0 {
		t.Fatal("保存先が変わった")
	}
}

func TestBotSettings_DisableAlwaysSaves(t *testing.T) {
	uc, store := newBotSettingsFixture(t, domain.LiveState{Status: domain.StatusWaiting})
	if _, err := uc.Set(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	_, ver, _ := store.Load(context.Background())
	if ver != 1 {
		t.Fatalf("version = %d, want 1", ver)
	}
}

func TestBotSettings_GetOffForOtherVideo(t *testing.T) {
	uc, store := newBotSettingsFixture(t, domain.LiveState{Status: domain.StatusActive, VideoID: "v2"})
	if err := store.Save(context.Background(), port.BotSettings{Enabled: true, VideoID: "v1"}, 0); err != nil {
		t.Fatal(err)
	}
	out, err := uc.Get(context.Background())
	if err != nil || out.Enabled || !out.Live {
		t.Fatalf("out=%+v err=%v", out, err)
	}
}

func TestBotSettings_GetOffWithoutRecord(t *testing.T) {
	uc, _ := newBotSettingsFixture(t, domain.LiveState{Status: domain.StatusActive, VideoID: "v1"})
	out, err := uc.Get(context.Background())
	if err != nil || out.Enabled {
		t.Fatalf("out=%+v err=%v", out, err)
	}
}

func TestBotSettings_GetKeepsValueAcrossNewUsecase(t *testing.T) {
	uc, store := newBotSettingsFixture(t, domain.LiveState{Status: domain.StatusActive, VideoID: "v1"})
	if _, err := uc.Set(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	// 反映でサーバが入れ替わった場面: 保存先だけを引き継いで usecase を作り直す。
	next := &BotSettingsUsecase{Store: store, State: uc.State, Clock: uc.Clock, Scheduler: &ScheduledPoster{Store: store}}
	out, err := next.Get(context.Background())
	if err != nil || !out.Enabled {
		t.Fatalf("out=%+v err=%v", out, err)
	}
}

func TestBotSettings_EnableRejectedWithoutBotAccount(t *testing.T) {
	uc, store := newBotSettingsFixture(t, domain.LiveState{Status: domain.StatusActive, VideoID: "v1"})
	uc.Scheduler = nil
	_, err := uc.Set(context.Background(), true)
	var apiErr *domain.APIError
	if !errors.As(err, &apiErr) || apiErr.Code != domain.ErrCodeConflict {
		t.Fatalf("err = %v, want conflict", err)
	}
	if _, ver, _ := store.Load(context.Background()); ver != 0 {
		t.Fatal("保存先が変わった")
	}
	if out, _ := uc.Get(context.Background()); out.Available {
		t.Errorf("Available = true, want false")
	}
}

func TestSet_OffKeepsSavedConfig(t *testing.T) {
	uc, store := newBotSettingsFixture(t, domain.LiveState{Status: domain.StatusActive, VideoID: "v1"})
	ctx := context.Background()
	if err := store.Save(ctx, port.BotSettings{Messages: []string{"a"}, IntervalMinutes: 30, ConfigSavedAt: time.Now()}, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := uc.Set(ctx, true); err != nil {
		t.Fatal(err)
	}
	if _, err := uc.Set(ctx, false); err != nil {
		t.Fatal(err)
	}
	s, _, _ := store.Load(ctx)
	if s.Enabled || s.VideoID != "" || len(s.Messages) != 1 || s.IntervalMinutes != 30 || s.ConfigSavedAt.IsZero() {
		t.Fatalf("オフにしたら文言と間隔は残すはず: %+v", s)
	}
}

func TestGet_ShowsDefaultTemplateBeforeAnyChange(t *testing.T) {
	uc, _ := newBotSettingsFixture(t, domain.LiveState{Status: domain.StatusActive, VideoID: "v1"})
	out, err := uc.Get(context.Background())
	if err != nil || len(out.Templates) != 1 || out.Templates[0].Name != DefaultBotTemplateName ||
		out.Templates[0].Messages[0] != ScheduledMessageA || out.Templates[0].IntervalMinutes != ScheduledIntervalMinutes {
		t.Fatalf("out=%+v err=%v", out.Templates, err)
	}
}

func TestBotSettings_EnableWhileReserved(t *testing.T) {
	uc, store := newBotSettingsFixture(t, domain.LiveState{Status: domain.StatusReserved, VideoID: "v1"})
	out, err := uc.Set(context.Background(), true)
	if err != nil || !out.Enabled || out.Live || !out.Reserved {
		t.Fatalf("out=%+v err=%v", out, err)
	}
	s, _, _ := store.Load(context.Background())
	if !s.Enabled || s.VideoID != "v1" {
		t.Fatalf("保存先 = %+v", s)
	}
}
