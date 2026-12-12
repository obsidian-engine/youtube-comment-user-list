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
	if err := store.Save(context.Background(), domain.BotSettings{Enabled: true, VideoID: "v1"}, 0); err != nil {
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
	if err := store.Save(ctx, domain.BotSettings{Messages: []string{"a"}, IntervalMinutes: 30, ConfigSavedAt: time.Now()}, 0); err != nil {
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

// saveMigratedPhrases は移行済みの一言の一覧を保存先に保存する。
func saveMigratedPhrases(t *testing.T, store port.BotSettingsStore, onceVideoID string, usages ...domain.PhraseUsage) {
	t.Helper()
	phrases := make([]domain.BotPhrase, len(usages))
	for i, u := range usages {
		phrases[i] = domain.BotPhrase{ID: string(rune('a' + i)), Text: string(rune('a' + i)), IntervalMinutes: 20, Usage: u}
	}
	cur, ver, _ := store.Load(context.Background())
	cur.PhrasesMigrated, cur.Phrases, cur.OnceVideoID = true, phrases, onceVideoID
	if err := store.Save(context.Background(), cur, ver); err != nil {
		t.Fatal(err)
	}
}

func TestSet_RejectsEnableWithoutActivePhrases(t *testing.T) {
	cases := []struct {
		name        string
		onceVideoID string
		usage       domain.PhraseUsage
	}{
		{"使わない一言だけ", "", domain.PhraseUsageOff},
		// 件数は前の配信の今回の一言を解除した後の一覧で集計するので、0 件になる。
		{"前の配信に紐付いた今回の一言だけ", "v0", domain.PhraseUsageOnce},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			uc, store := newBotSettingsFixture(t, domain.LiveState{Status: domain.StatusActive, VideoID: "v1"})
			saveMigratedPhrases(t, store, c.onceVideoID, c.usage)
			_, err := uc.Set(context.Background(), true)
			var apiErr *domain.APIError
			if !errors.As(err, &apiErr) || apiErr.Code != domain.ErrCodeConflict {
				t.Fatalf("err = %v, want conflict", err)
			}
			if s, ver, _ := store.Load(context.Background()); s.Enabled || ver != 1 {
				t.Fatalf("オンにできないのに保存した: ver=%d %+v", ver, s)
			}
		})
	}
}

func TestSet_EnablesWithActivePhrases(t *testing.T) {
	cases := []struct {
		name  string
		setup func(t *testing.T, store port.BotSettingsStore)
	}{
		{"紐付けの無い今回の一言 1 件", func(t *testing.T, store port.BotSettingsStore) {
			saveMigratedPhrases(t, store, "", domain.PhraseUsageOnce)
		}},
		{"移行の前の記録の、移行で毎回になる文言", func(t *testing.T, store port.BotSettingsStore) {
			if err := store.Save(context.Background(), domain.BotSettings{Messages: []string{"x"}}, 0); err != nil {
				t.Fatal(err)
			}
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			uc, store := newBotSettingsFixture(t, domain.LiveState{Status: domain.StatusReserved, VideoID: "v1"})
			c.setup(t, store)
			out, err := uc.Set(context.Background(), true)
			if err != nil || !out.Enabled {
				t.Fatalf("out=%+v err=%v", out, err)
			}
			if s, _, _ := store.Load(context.Background()); !s.Enabled || !s.PhrasesMigrated {
				t.Fatalf("保存先 = %+v", s)
			}
		})
	}
}

func TestView_NoPostReason(t *testing.T) {
	cases := []struct {
		name  string
		usage domain.PhraseUsage
		want  string
	}{
		{"使う一言が 0 件", domain.PhraseUsageOff, "使う一言が 0 件なので投稿しません。一言を毎回か今回にしてください"},
		{"使う一言が 1 件", domain.PhraseUsageAlways, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			uc, store := newBotSettingsFixture(t, domain.LiveState{Status: domain.StatusActive, VideoID: "v1"})
			saveMigratedPhrases(t, store, "", c.usage)
			out, err := uc.Get(context.Background())
			if err != nil || out.NoPostReason != c.want {
				t.Fatalf("noPostReason = %q err=%v, want %q", out.NoPostReason, err, c.want)
			}
		})
	}
}

// 配信の終了の後に画面が取得すると、今回の一言を全部使わないにして保存する。毎回の一言と間隔は変えない。
func TestGet_ReleasesOncePhrasesAfterLiveEnds(t *testing.T) {
	uc, store := newBotSettingsFixture(t, domain.LiveState{Status: domain.StatusWaiting, VideoID: "v1"})
	saveMigratedPhrases(t, store, "v1", domain.PhraseUsageOnce, domain.PhraseUsageAlways, domain.PhraseUsageOnce)
	out, err := uc.Get(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	s, _, _ := store.Load(context.Background())
	for _, ps := range [][]domain.BotPhrase{out.Phrases, s.Phrases} {
		if ps[0].Usage != domain.PhraseUsageOff || ps[1].Usage != domain.PhraseUsageAlways || ps[2].Usage != domain.PhraseUsageOff || ps[1].IntervalMinutes != 20 {
			t.Fatalf("一言 = %+v", ps)
		}
	}
	if s.OnceVideoID != "" {
		t.Fatalf("紐付けが残った: %q", s.OnceVideoID)
	}
}

// 取得で解除の保存に失敗しても、応答の今回の一言は使わないにして返す。
func TestGet_ReturnsReleasedPhrasesWhenSaveFails(t *testing.T) {
	uc, store := newBotSettingsFixture(t, domain.LiveState{Status: domain.StatusWaiting, VideoID: "v1"})
	saveMigratedPhrases(t, store, "v1", domain.PhraseUsageOnce)
	uc.Store = &failSaveStore{BotSettingsStore: store, failSave: true}
	out, err := uc.Get(context.Background())
	if err != nil || out.Phrases[0].Usage != domain.PhraseUsageOff {
		t.Fatalf("一言 = %+v err=%v", out.Phrases, err)
	}
}

// 取得の保存が重なったら、読み直した記録で移行と紐付けを判定し直し、1 回で保存する。
func TestGet_RejudgesOnceAfterConflict(t *testing.T) {
	uc, mem := newBotSettingsFixture(t, domain.LiveState{Status: domain.StatusActive, VideoID: "v1"})
	ctx := context.Background()
	if err := mem.Save(ctx, domain.BotSettings{Messages: []string{"x"}}, 0); err != nil {
		t.Fatal(err)
	}
	store := &interruptingStore{BotSettingsStore: mem, interrupt: func(n int, inner port.BotSettingsStore) {
		if n != 1 {
			return
		}
		// 別のタブが移行して、一言を今回にした
		cur, ver, _ := inner.Load(ctx)
		cur = migratePhrases(cur)
		cur.Phrases[0].Usage = domain.PhraseUsageOnce
		if err := inner.Save(ctx, cur, ver); err != nil {
			t.Fatal(err)
		}
	}}
	uc.Store = store
	out, err := uc.Get(ctx)
	s, ver, _ := mem.Load(ctx)
	if err != nil || store.saves != 2 || ver != 3 || s.OnceVideoID != "v1" || s.Phrases[0].Usage != domain.PhraseUsageOnce || out.Phrases[0].Usage != domain.PhraseUsageOnce {
		t.Fatalf("saves=%d ver=%d 保存先=%+v err=%v", store.saves, ver, s, err)
	}
}

// 配信中に一言を今回にすると、同じ保存で今の配信に紐付ける。前の配信に紐付いた今回の一言は、上限の件数に含めない。
func TestUpdatePhrase_BindsOnceAndExcludesPreviousLive(t *testing.T) {
	uc, store := newBotSettingsFixture(t, domain.LiveState{Status: domain.StatusActive, VideoID: "v2"})
	saveMigratedPhrases(t, store, "v1", domain.PhraseUsageOnce, domain.PhraseUsageOnce, domain.PhraseUsageAlways, domain.PhraseUsageOff)
	out, err := uc.UpdatePhrase(context.Background(), "d", PhraseChange{Usage: new(domain.PhraseUsageOnce)})
	if err != nil {
		t.Fatal(err)
	}
	s, _, _ := store.Load(context.Background())
	want := []domain.PhraseUsage{domain.PhraseUsageOff, domain.PhraseUsageOff, domain.PhraseUsageAlways, domain.PhraseUsageOnce}
	for i, w := range want {
		if s.Phrases[i].Usage != w || out.Phrases[i].Usage != w {
			t.Fatalf("一言 = %+v", s.Phrases)
		}
	}
	if s.OnceVideoID != "v2" {
		t.Fatalf("今の配信に紐付けなかった: %q", s.OnceVideoID)
	}
}
