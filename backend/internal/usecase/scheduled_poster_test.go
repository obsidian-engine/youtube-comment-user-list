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

var jst = mustLoadLocation("Asia/Tokyo")

type scheduleFixture struct {
	sp     *ScheduledPoster
	store  *memory.BotSettingsStore
	poster *fakePoster
	clock  *mutableClock
	live   domain.LiveState
}

// newScheduleFixture は 10:05 (JST) に v1 の配信中でオンにした状態を作る。
func newScheduleFixture(t *testing.T) *scheduleFixture {
	t.Helper()
	f := &scheduleFixture{
		store:  memory.NewBotSettingsStore(),
		poster: &fakePoster{},
		clock:  &mutableClock{t: time.Date(2026, 12, 2, 10, 5, 0, 0, jst)},
		live:   domain.LiveState{Status: domain.StatusActive, VideoID: "v1", LiveChatID: "chat1"},
	}
	paced := NewPacedPoster(f.poster, f.clock, PostSpacing)
	f.sp = &ScheduledPoster{Store: f.store, Poster: paced, Clock: f.clock}
	f.sp.OnStatus(context.Background(), f.live)
	f.enable(t)
	return f
}

func (f *scheduleFixture) enable(t *testing.T) {
	t.Helper()
	s := port.BotSettings{Enabled: true, VideoID: "v1", EnabledAt: f.clock.Now()}
	_, ver, _ := f.store.Load(context.Background())
	if err := f.store.Save(context.Background(), s, ver); err != nil {
		t.Fatal(err)
	}
	f.sp.Apply(s)
}

func (f *scheduleFixture) tick(at time.Time) {
	f.clock.mu.Lock()
	f.clock.t = at
	f.clock.mu.Unlock()
	f.sp.OnStatus(context.Background(), f.live)
}

func TestScheduledPoster_PostsAThenBAtSlot(t *testing.T) {
	f := newScheduleFixture(t)
	f.tick(time.Date(2026, 12, 2, 10, 19, 0, 0, jst))
	if len(f.poster.calls) != 0 {
		t.Fatalf("予定の時刻より前に投稿した: %v", f.poster.calls)
	}
	f.tick(time.Date(2026, 12, 2, 10, 20, 30, 0, jst))
	f.tick(time.Date(2026, 12, 2, 10, 21, 30, 0, jst))
	f.tick(time.Date(2026, 12, 2, 10, 22, 30, 0, jst))
	want := []string{"chat1|" + ScheduledMessageA, "chat1|" + ScheduledMessageB}
	if len(f.poster.calls) != 2 || f.poster.calls[0] != want[0] || f.poster.calls[1] != want[1] {
		t.Fatalf("calls = %v, want %v", f.poster.calls, want)
	}
}

func TestScheduledPoster_DoesNotPostRightAfterEnable(t *testing.T) {
	f := newScheduleFixture(t)
	f.tick(time.Date(2026, 12, 2, 10, 5, 30, 0, jst))
	if len(f.poster.calls) != 0 {
		t.Fatalf("オンにした直後に投稿した: %v", f.poster.calls)
	}
}

func TestScheduledPoster_WaitsForSpacingBeforeB(t *testing.T) {
	f := newScheduleFixture(t)
	f.tick(time.Date(2026, 12, 2, 10, 20, 0, 0, jst))
	f.tick(time.Date(2026, 12, 2, 10, 20, 5, 0, jst))
	if len(f.poster.calls) != 1 {
		t.Fatalf("10 秒たつ前に B を投稿した: %v", f.poster.calls)
	}
	f.tick(time.Date(2026, 12, 2, 10, 20, 10, 0, jst))
	if len(f.poster.calls) != 2 {
		t.Fatalf("10 秒後に B を投稿しなかった: %v", f.poster.calls)
	}
}

func TestScheduledPoster_DisablesWhenLiveEnds(t *testing.T) {
	for _, tc := range []struct {
		name string
		next domain.LiveState
	}{
		{"配信の終了", domain.LiveState{Status: domain.StatusWaiting, VideoID: "v1"}},
		{"別の配信", domain.LiveState{Status: domain.StatusActive, VideoID: "v2", LiveChatID: "chat2"}},
		{"リセット", domain.LiveState{Status: domain.StatusWaiting}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newScheduleFixture(t)
			f.live = tc.next
			f.tick(time.Date(2026, 12, 2, 10, 20, 0, 0, jst))
			s, _, _ := f.store.Load(context.Background())
			if s.Enabled {
				t.Fatal("保存先がオンのまま")
			}
			if len(f.poster.calls) != 0 {
				t.Fatalf("投稿した: %v", f.poster.calls)
			}
		})
	}
}

func TestScheduledPoster_RechecksStoreBeforePosting(t *testing.T) {
	f := newScheduleFixture(t)
	_, ver, _ := f.store.Load(context.Background())
	if err := f.store.Save(context.Background(), port.BotSettings{}, ver); err != nil {
		t.Fatal(err)
	}
	f.tick(time.Date(2026, 12, 2, 10, 20, 0, 0, jst))
	if len(f.poster.calls) != 0 {
		t.Fatalf("保存先がオフなのに投稿した: %v", f.poster.calls)
	}
}

func TestScheduledPoster_SkipsMissedSlotsAfterRestart(t *testing.T) {
	f := newScheduleFixture(t)
	// サーバの作り直しを再現する。保存先はオンのまま、メモリは空。
	restarted := &ScheduledPoster{Store: f.store, Poster: NewPacedPoster(f.poster, f.clock, PostSpacing), Clock: f.clock}
	f.sp = restarted
	f.tick(time.Date(2026, 12, 2, 10, 45, 0, 0, jst))
	if len(f.poster.calls) != 0 {
		t.Fatalf("過ぎた回を投稿した: %v", f.poster.calls)
	}
	f.tick(time.Date(2026, 12, 2, 11, 0, 0, 0, jst))
	if len(f.poster.calls) != 1 || f.poster.calls[0] != "chat1|"+ScheduledMessageA {
		t.Fatalf("次の回で A を投稿しなかった: %v", f.poster.calls)
	}
}

func TestScheduledPoster_NoPostWithoutRecord(t *testing.T) {
	clock := &mutableClock{t: time.Date(2026, 12, 2, 10, 20, 0, 0, jst)}
	poster := &fakePoster{}
	sp := &ScheduledPoster{Store: memory.NewBotSettingsStore(), Poster: NewPacedPoster(poster, clock, PostSpacing), Clock: clock}
	sp.OnStatus(context.Background(), domain.LiveState{Status: domain.StatusActive, VideoID: "v1", LiveChatID: "chat1"})
	if len(poster.calls) != 0 {
		t.Fatalf("記録が無いのに投稿した: %v", poster.calls)
	}
}

func TestScheduledIntervalAtLeast20Minutes(t *testing.T) {
	if ScheduledIntervalMinutes < 20 {
		t.Fatalf("ScheduledIntervalMinutes = %d", ScheduledIntervalMinutes)
	}
}

func TestLatestSlot(t *testing.T) {
	enabledAt := time.Date(2026, 12, 2, 10, 5, 0, 0, jst)
	cases := []struct {
		name      string
		now       time.Time
		enabledAt time.Time
		want      time.Time
	}{
		{"1 回目の予定の時刻より前は回が無い", time.Date(2026, 12, 2, 10, 19, 59, 0, jst), enabledAt, time.Time{}},
		{"予定の時刻を過ぎたらその回", time.Date(2026, 12, 2, 10, 20, 0, 0, jst), enabledAt, time.Date(2026, 12, 2, 10, 20, 0, 0, jst)},
		{"予定の時刻ちょうどにオンにした回は含めない", time.Date(2026, 12, 2, 10, 39, 0, 0, jst), time.Date(2026, 12, 2, 10, 20, 0, 0, jst), time.Time{}},
		{"2 回分遅れても最新の 1 回だけ", time.Date(2026, 12, 2, 11, 1, 0, 0, jst), enabledAt, time.Date(2026, 12, 2, 11, 0, 0, 0, jst)},
		{"UTC の時刻を渡しても JST で判定する", time.Date(2026, 12, 2, 1, 41, 0, 0, time.UTC), enabledAt.UTC(), time.Date(2026, 12, 2, 10, 40, 0, 0, jst)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := latestSlot(c.now, c.enabledAt, ScheduledIntervalMinutes); !got.Equal(c.want) {
				t.Errorf("latestSlot = %v, want %v", got, c.want)
			}
		})
	}
}

func TestScheduledPoster_MovesToBAfterAFails(t *testing.T) {
	f := newScheduleFixture(t)
	f.poster.failTimes = 1
	f.tick(time.Date(2026, 12, 2, 10, 20, 30, 0, jst))
	f.tick(time.Date(2026, 12, 2, 10, 21, 30, 0, jst))
	f.tick(time.Date(2026, 12, 2, 10, 22, 30, 0, jst))
	want := []string{"chat1|" + ScheduledMessageA, "chat1|" + ScheduledMessageB}
	if len(f.poster.calls) != 2 || f.poster.calls[0] != want[0] || f.poster.calls[1] != want[1] {
		t.Fatalf("calls = %v, want %v (A を再投稿しない)", f.poster.calls, want)
	}
}

// botConflictOnceStore は最初の Save だけ ErrConflict を返す。
type botConflictOnceStore struct {
	*memory.BotSettingsStore
	conflicted bool
}

func (s *botConflictOnceStore) Save(ctx context.Context, b port.BotSettings, ver int64) error {
	if !s.conflicted {
		s.conflicted = true
		return port.ErrConflict
	}
	return s.BotSettingsStore.Save(ctx, b, ver)
}

func TestScheduledPoster_RetriesDisableOnConflict(t *testing.T) {
	f := newScheduleFixture(t)
	store := &botConflictOnceStore{BotSettingsStore: f.store}
	f.sp.Store = store
	f.live = domain.LiveState{Status: domain.StatusWaiting}
	f.tick(time.Date(2026, 12, 2, 10, 20, 30, 0, jst))
	s, _, _ := f.store.Load(context.Background())
	if !store.conflicted || s.Enabled {
		t.Fatalf("conflicted = %v, settings = %+v (やり直して保存先をオフにする)", store.conflicted, s)
	}
	if len(f.poster.calls) != 0 {
		t.Fatalf("配信終了後に投稿した: %v", f.poster.calls)
	}
}

func TestScheduledPoster_RestartsFromAWhenSlotChangesAfterA(t *testing.T) {
	f := newScheduleFixture(t)
	f.tick(time.Date(2026, 12, 2, 10, 20, 30, 0, jst)) // 10:20 の回の A
	f.tick(time.Date(2026, 12, 2, 10, 40, 30, 0, jst)) // B の前に次の回が来た
	want := []string{"chat1|" + ScheduledMessageA, "chat1|" + ScheduledMessageA}
	if len(f.poster.calls) != 2 || f.poster.calls[0] != want[0] || f.poster.calls[1] != want[1] {
		t.Fatalf("calls = %v, want %v", f.poster.calls, want)
	}
}

type flakyBotSettingsStore struct {
	*memory.BotSettingsStore
	failLoad int
}

func (s *flakyBotSettingsStore) Load(ctx context.Context) (port.BotSettings, int64, error) {
	if s.failLoad > 0 {
		s.failLoad--
		return port.BotSettings{}, 0, errors.New("load failed")
	}
	return s.BotSettingsStore.Load(ctx)
}

func TestScheduledPoster_ReloadsAfterLoadFailure(t *testing.T) {
	mem := memory.NewBotSettingsStore()
	enabledAt := time.Date(2026, 12, 2, 10, 5, 0, 0, jst)
	if err := mem.Save(context.Background(), port.BotSettings{Enabled: true, VideoID: "v1", EnabledAt: enabledAt}, 0); err != nil {
		t.Fatal(err)
	}
	store := &flakyBotSettingsStore{BotSettingsStore: mem, failLoad: 1}
	poster := &fakePoster{}
	clock := &mutableClock{t: enabledAt.Add(time.Minute)}
	sp := &ScheduledPoster{Store: store, Poster: NewPacedPoster(poster, clock, PostSpacing), Clock: clock}
	live := domain.LiveState{Status: domain.StatusActive, VideoID: "v1", LiveChatID: "chat1"}

	sp.OnStatus(context.Background(), live) // 起動直後の読み込みが失敗する
	sp.OnStatus(context.Background(), live) // 配信の状態は同じでも読み直す
	clock.mu.Lock()
	clock.t = time.Date(2026, 12, 2, 10, 20, 30, 0, jst)
	clock.mu.Unlock()
	sp.OnStatus(context.Background(), live)
	if len(poster.calls) != 1 || poster.calls[0] != "chat1|"+ScheduledMessageA {
		t.Fatalf("calls = %v, want A を 1 件", poster.calls)
	}
}

func TestLatestSlot_Intervals(t *testing.T) {
	lower := time.Date(2026, 12, 2, 10, 0, 0, 0, jst)
	cases := []struct {
		name     string
		now      time.Time
		interval int
		want     time.Time
	}{
		{"10 分間隔", time.Date(2026, 12, 2, 10, 29, 0, 0, jst), 10, time.Date(2026, 12, 2, 10, 20, 0, 0, jst)},
		{"15 分間隔", time.Date(2026, 12, 2, 10, 44, 0, 0, jst), 15, time.Date(2026, 12, 2, 10, 30, 0, 0, jst)},
		{"60 分間隔", time.Date(2026, 12, 2, 11, 59, 0, 0, jst), 60, time.Date(2026, 12, 2, 11, 0, 0, 0, jst)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := latestSlot(c.now, lower, c.interval); !got.Equal(c.want) {
				t.Errorf("latestSlot = %v, want %v", got, c.want)
			}
		})
	}
}

// 保存した内容は、保存した後の最初の回から使う。回の途中で保存しても、その回は変更前の文言で終える。
func TestScheduledPoster_RoundKeepsOldMessagesAfterSave(t *testing.T) {
	f := newScheduleFixture(t)
	f.tick(time.Date(2026, 12, 2, 10, 20, 0, 0, jst)) // A を投稿して回を固定する
	saveConfig(t, f, []string{"新1", "新2", "新3"}, 20, time.Date(2026, 12, 2, 10, 20, 30, 0, jst))
	f.tick(time.Date(2026, 12, 2, 10, 21, 0, 0, jst))
	if got := f.poster.calls; len(got) != 2 || got[1] != "chat1|"+ScheduledMessageB {
		t.Fatalf("途中の回は変更前の文言で終えるはず: %v", got)
	}
	f.tick(time.Date(2026, 12, 2, 10, 40, 0, 0, jst))
	if got := f.poster.calls; len(got) != 3 || got[2] != "chat1|"+"新1" {
		t.Fatalf("次の回は新しい文言のはず: %v", got)
	}
}

// 保存した時刻以前の予定の時刻は、新しい間隔の回に含めない。
func TestScheduledPoster_SaveSkipsSlotsBeforeSavedAt(t *testing.T) {
	f := newScheduleFixture(t)
	saveConfig(t, f, []string{"新1"}, 10, time.Date(2026, 12, 2, 10, 25, 0, 0, jst))
	f.tick(time.Date(2026, 12, 2, 10, 26, 0, 0, jst))
	if len(f.poster.calls) != 0 {
		t.Fatalf("保存前の回の分を投稿した: %v", f.poster.calls)
	}
	f.tick(time.Date(2026, 12, 2, 10, 30, 0, 0, jst))
	if got := f.poster.calls; len(got) != 1 || got[0] != "chat1|"+"新1" {
		t.Fatalf("10:30 の回から新しい文言のはず: %v", got)
	}
}

// 新しい回が来たら、前の回の未投稿の文言は投稿せず、先頭から始める。
func TestScheduledPoster_NewRoundDropsRestOfPreviousRound(t *testing.T) {
	f := newScheduleFixture(t)
	saveConfig(t, f, []string{"a", "b", "c"}, 10, time.Date(2026, 12, 2, 10, 5, 0, 0, jst))
	f.tick(time.Date(2026, 12, 2, 10, 10, 0, 0, jst)) // a
	f.tick(time.Date(2026, 12, 2, 10, 20, 0, 0, jst)) // 新しい回: b を飛ばして a から
	if got := f.poster.calls; len(got) != 2 || got[1] != "chat1|"+"a" {
		t.Fatalf("新しい回は先頭の文言から始めるはず: %v", got)
	}
}

func saveConfig(t *testing.T, f *scheduleFixture, msgs []string, interval int, at time.Time) {
	t.Helper()
	cur, ver, _ := f.store.Load(context.Background())
	cur.Messages, cur.IntervalMinutes, cur.ConfigSavedAt = msgs, interval, at
	if err := f.store.Save(context.Background(), cur, ver); err != nil {
		t.Fatal(err)
	}
	f.sp.Apply(cur)
}

// newReservedFixture は 9:40 (JST) に v1 の予約中でオンにした状態を作る。
func newReservedFixture(t *testing.T) *scheduleFixture {
	t.Helper()
	f := &scheduleFixture{
		store:  memory.NewBotSettingsStore(),
		poster: &fakePoster{},
		clock:  &mutableClock{t: time.Date(2026, 12, 2, 9, 40, 0, 0, jst)},
		live:   domain.LiveState{Status: domain.StatusReserved, VideoID: "v1", LiveChatID: "chat1"},
	}
	f.sp = &ScheduledPoster{Store: f.store, Poster: NewPacedPoster(f.poster, f.clock, PostSpacing), Clock: f.clock}
	f.sp.OnStatus(context.Background(), f.live)
	f.enable(t)
	return f
}

func TestScheduledPoster_ReservedWaitsUntilLiveStarts(t *testing.T) {
	f := newReservedFixture(t)
	f.tick(time.Date(2026, 12, 2, 10, 0, 30, 0, jst))
	if len(f.poster.calls) != 0 {
		t.Fatalf("予約中に投稿した: %v", f.poster.calls)
	}
	s, _, _ := f.store.Load(context.Background())
	if !s.Enabled {
		t.Fatal("予約中に保存先がオフになった")
	}

	started := time.Date(2026, 12, 2, 10, 2, 0, 0, jst)
	f.live = domain.LiveState{Status: domain.StatusActive, VideoID: "v1", LiveChatID: "chat1", StartedAt: started}
	f.tick(started.Add(30 * time.Second))
	f.tick(time.Date(2026, 12, 2, 10, 9, 0, 0, jst))
	if len(f.poster.calls) != 0 {
		t.Fatalf("配信が始まった後の最初の区切りより前に投稿した: %v", f.poster.calls)
	}
	f.tick(time.Date(2026, 12, 2, 10, 20, 30, 0, jst))
	if len(f.poster.calls) != 1 || f.poster.calls[0] != "chat1|"+ScheduledMessageA {
		t.Fatalf("配信が始まった後の最初の区切りで投稿しなかった: %v", f.poster.calls)
	}
}

func TestScheduledPoster_ReservedDisablesWhenReservationChanges(t *testing.T) {
	for _, tc := range []struct {
		name string
		next domain.LiveState
	}{
		{"別の配信の予約", domain.LiveState{Status: domain.StatusReserved, VideoID: "v2"}},
		{"別の配信が始まった", domain.LiveState{Status: domain.StatusActive, VideoID: "v2", LiveChatID: "chat2"}},
		{"リセット", domain.LiveState{Status: domain.StatusWaiting}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newReservedFixture(t)
			f.live = tc.next
			f.tick(time.Date(2026, 12, 2, 10, 0, 0, 0, jst))
			s, _, _ := f.store.Load(context.Background())
			if s.Enabled {
				t.Fatal("保存先がオンのまま")
			}
		})
	}
}

func TestScheduledPoster_ReservedKeepsOnAfterRestart(t *testing.T) {
	f := newReservedFixture(t)
	f.sp = &ScheduledPoster{Store: f.store, Poster: NewPacedPoster(f.poster, f.clock, PostSpacing), Clock: f.clock}
	f.tick(time.Date(2026, 12, 2, 9, 50, 0, 0, jst))
	s, _, _ := f.store.Load(context.Background())
	if !s.Enabled {
		t.Fatal("予約中に再起動すると保存先がオフになった")
	}
}
