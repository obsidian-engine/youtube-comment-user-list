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

func TestSaveConfig_SavesAndKeepsOnOff(t *testing.T) {
	uc, store := newBotSettingsFixture(t, domain.LiveState{Status: domain.StatusActive, VideoID: "v1"})
	if _, err := uc.Set(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	out, err := uc.SaveConfig(context.Background(), []string{" 一 ", "二"}, 15)
	if err != nil || !out.Enabled || out.IntervalMinutes != 15 || len(out.Messages) != 2 || out.Messages[0] != "一" {
		t.Fatalf("out=%+v err=%v", out, err)
	}
	s, _, _ := store.Load(context.Background())
	if !s.Enabled || s.ConfigSavedAt.IsZero() {
		t.Fatalf("保存先 = %+v", s)
	}
}

func TestSaveConfig_RejectsInvalid(t *testing.T) {
	uc, store := newBotSettingsFixture(t, domain.LiveState{Status: domain.StatusActive, VideoID: "v1"})
	long := make([]rune, MaxScheduledMessageRunes+1)
	for i := range long {
		long[i] = 'あ'
	}
	cases := map[string]struct {
		msgs     []string
		interval int
	}{
		"0 件":     {nil, 20},
		"6 件":     {[]string{"a", "b", "c", "d", "e", "f"}, 20},
		"空白だけ":    {[]string{"  "}, 20},
		"201 文字":  {[]string{string(long)}, 20},
		"一覧にない間隔": {[]string{"a"}, 25},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := uc.SaveConfig(context.Background(), c.msgs, c.interval)
			var apiErr *domain.APIError
			if !errors.As(err, &apiErr) || apiErr.Code != domain.ErrCodeInvalidArgument {
				t.Fatalf("err = %v, want invalid_argument", err)
			}
		})
	}
	if _, ver, _ := store.Load(context.Background()); ver != 0 {
		t.Fatal("検証に失敗したのに保存した")
	}
}

func TestSet_OffKeepsSavedConfig(t *testing.T) {
	uc, store := newBotSettingsFixture(t, domain.LiveState{Status: domain.StatusActive, VideoID: "v1"})
	ctx := context.Background()
	if _, err := uc.SaveConfig(ctx, []string{"a"}, 30); err != nil {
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
