package usecase

import (
	"context"
	"errors"
	"slices"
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
	s := domain.BotSettings{Enabled: true, VideoID: "v1", EnabledAt: f.clock.Now()}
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
			// 投稿の処理は、移行の前の記録にオフだけを反映して保存する。
			if s.PhrasesMigrated || len(s.Phrases) != 0 {
				t.Fatalf("投稿の処理が移行を保存した: %+v", s)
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
	if err := f.store.Save(context.Background(), domain.BotSettings{}, ver); err != nil {
		t.Fatal(err)
	}
	f.tick(time.Date(2026, 12, 2, 10, 20, 0, 0, jst))
	if len(f.poster.calls) != 0 {
		t.Fatalf("保存先がオフなのに投稿した: %v", f.poster.calls)
	}
}

func TestScheduledPoster_SkipsMissedSlotsAfterRestart(t *testing.T) {
	for _, tc := range []struct {
		name       string
		applyFirst bool
	}{
		{"最初に /status が来る", false},
		// 設定の取得が今回の一言の紐付けを保存すると、最初の /status より先に Apply が呼ばれる。
		{"最初の /status より先に Apply が呼ばれる", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newScheduleFixture(t)
			// サーバの作り直しを再現する。保存先はオンのまま、メモリは空。
			restarted := &ScheduledPoster{Store: f.store, Poster: NewPacedPoster(f.poster, f.clock, PostSpacing), Clock: f.clock}
			f.sp = restarted
			if tc.applyFirst {
				s, _, _ := f.store.Load(context.Background())
				restarted.Apply(s)
			}
			f.tick(time.Date(2026, 12, 2, 10, 45, 0, 0, jst))
			if len(f.poster.calls) != 0 {
				t.Fatalf("過ぎた回を投稿した: %v", f.poster.calls)
			}
			f.tick(time.Date(2026, 12, 2, 11, 0, 0, 0, jst))
			if len(f.poster.calls) != 1 || f.poster.calls[0] != "chat1|"+ScheduledMessageA {
				t.Fatalf("次の回で A を投稿しなかった: %v", f.poster.calls)
			}
		})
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
			if got := domain.LatestSlot(c.now, c.enabledAt, ScheduledIntervalMinutes); !got.Equal(c.want) {
				t.Errorf("LatestSlot = %v, want %v", got, c.want)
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

func (s *botConflictOnceStore) Save(ctx context.Context, b domain.BotSettings, ver int64) error {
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

func (s *flakyBotSettingsStore) Load(ctx context.Context) (domain.BotSettings, int64, error) {
	if s.failLoad > 0 {
		s.failLoad--
		return domain.BotSettings{}, 0, errors.New("load failed")
	}
	return s.BotSettingsStore.Load(ctx)
}

func TestScheduledPoster_ReloadsAfterLoadFailure(t *testing.T) {
	mem := memory.NewBotSettingsStore()
	enabledAt := time.Date(2026, 12, 2, 10, 5, 0, 0, jst)
	if err := mem.Save(context.Background(), domain.BotSettings{Enabled: true, VideoID: "v1", EnabledAt: enabledAt}, 0); err != nil {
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
		{"90 分間隔は 0 時起点", time.Date(2026, 12, 2, 11, 59, 0, 0, jst), 90, time.Date(2026, 12, 2, 10, 30, 0, 0, jst)},
		{"120 分間隔は 0 時起点", time.Date(2026, 12, 2, 13, 59, 0, 0, jst), 120, time.Date(2026, 12, 2, 12, 0, 0, 0, jst)},
		{"90 分間隔は日をまたいでも 0 時が区切り", time.Date(2026, 12, 3, 0, 10, 0, 0, jst), 90, time.Date(2026, 12, 3, 0, 0, 0, 0, jst)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := domain.LatestSlot(c.now, lower, c.interval); !got.Equal(c.want) {
				t.Errorf("LatestSlot = %v, want %v", got, c.want)
			}
		})
	}
}

// 一言の変更は、変更した後の最初の回から使う。回の途中で変えても、その回は変える前の文で終える。
func TestScheduledPoster_RoundKeepsOldTextsAfterChange(t *testing.T) {
	f := newScheduleFixture(t)
	savePhrases(t, f, "", phrase("a", 20, domain.PhraseUsageAlways, time.Time{}), phrase("b", 20, domain.PhraseUsageAlways, time.Time{}))
	f.tick(time.Date(2026, 12, 2, 10, 20, 0, 0, jst)) // a を投稿して回を固定する
	changed := time.Date(2026, 12, 2, 10, 20, 5, 0, jst)
	savePhrases(t, f, "", phrase("a2", 20, domain.PhraseUsageAlways, time.Time{}), phrase("c", 20, domain.PhraseUsageOnce, changed))
	f.tick(time.Date(2026, 12, 2, 10, 20, 10, 0, jst))
	if got := f.poster.calls; len(got) != 2 || got[1] != "chat1|b" {
		t.Fatalf("途中の回は変える前の文で終えていない: %v", got)
	}
	f.tick(time.Date(2026, 12, 2, 10, 40, 0, 0, jst))
	f.tick(time.Date(2026, 12, 2, 10, 40, 10, 0, jst))
	if got := f.poster.calls[2:]; !slices.Equal(got, []string{"chat1|a2", "chat1|c"}) {
		t.Fatalf("次の回で新しい文を使っていない: %v", got)
	}
}

// 移行の前の記録の間隔 10 分は移行で 20 分になり、保存した時刻より前の区切りは回にしない。
func TestScheduledPoster_SaveSkipsSlotsBeforeSavedAt(t *testing.T) {
	f := newScheduleFixture(t)
	saveConfig(t, f, []string{"新1"}, 10, time.Date(2026, 12, 2, 10, 25, 0, 0, jst))
	f.tick(time.Date(2026, 12, 2, 10, 26, 0, 0, jst))
	f.tick(time.Date(2026, 12, 2, 10, 30, 0, 0, jst))
	if len(f.poster.calls) != 0 {
		t.Fatalf("20 分の区切りでない 10:30 に投稿した: %v", f.poster.calls)
	}
	f.tick(time.Date(2026, 12, 2, 10, 40, 0, 0, jst))
	if got := f.poster.calls; len(got) != 1 || got[0] != "chat1|新1" {
		t.Fatalf("10:40 の回から新しい文言のはず: %v", got)
	}
}

// 新しい回が来たら、前の回の未投稿の一言は投稿せず、先頭から始める。
func TestScheduledPoster_NewRoundDropsRestOfPreviousRound(t *testing.T) {
	f := newScheduleFixture(t)
	savePhrases(t, f, "", phrase("a", 20, domain.PhraseUsageAlways, time.Time{}), phrase("b", 20, domain.PhraseUsageAlways, time.Time{}), phrase("c", 20, domain.PhraseUsageAlways, time.Time{}))
	f.tick(time.Date(2026, 12, 2, 10, 20, 0, 0, jst)) // a
	f.tick(time.Date(2026, 12, 2, 10, 40, 0, 0, jst)) // 新しい回: b と c を飛ばして a から
	if got := f.poster.calls; !slices.Equal(got, []string{"chat1|a", "chat1|a"}) {
		t.Fatalf("新しい回は先頭の一言から始めるはず: %v", got)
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

func phrase(text string, interval int, usage domain.PhraseUsage, changedAt time.Time) domain.BotPhrase {
	return domain.BotPhrase{ID: text, Text: text, IntervalMinutes: interval, Usage: usage, ChangedAt: changedAt}
}

// savePhrases は、オンオフを保ったまま移行済みの一言の一覧を保存し、画面からの操作と同じく投稿の処理の控えにも反映する。
func savePhrases(t *testing.T, f *scheduleFixture, onceVideoID string, phrases ...domain.BotPhrase) domain.BotSettings {
	t.Helper()
	cur := saveOtherServer(t, f, onceVideoID, phrases...)
	f.sp.Apply(cur)
	return cur
}

// saveOtherServer は、別のサーバの操作を再現し、保存先だけに一言の一覧を保存する。投稿の処理の控えには反映しない。
func saveOtherServer(t *testing.T, f *scheduleFixture, onceVideoID string, phrases ...domain.BotPhrase) domain.BotSettings {
	t.Helper()
	cur, ver, _ := f.store.Load(context.Background())
	cur.PhrasesMigrated, cur.Phrases, cur.OnceVideoID = true, phrases, onceVideoID
	if err := f.store.Save(context.Background(), cur, ver); err != nil {
		t.Fatal(err)
	}
	return cur
}

// tickEvery は at から投稿の間隔ごとに n 回 /status を呼ぶ。1 つの回の一言を全部投稿させるために使う。
func (f *scheduleFixture) tickEvery(at time.Time, n int) {
	for i := range n {
		f.tick(at.Add(time.Duration(i) * PostSpacing))
	}
}

func TestScheduledPoster_PostsEachPhraseAtItsInterval(t *testing.T) {
	f := newScheduleFixture(t)
	savePhrases(t, f, "", phrase("A", 20, domain.PhraseUsageAlways, time.Time{}), phrase("B", 60, domain.PhraseUsageAlways, time.Time{}), phrase("C", 90, domain.PhraseUsageAlways, time.Time{}))
	at := func(h, m int) time.Time { return time.Date(2026, 12, 2, h, m, 0, 0, jst) }
	cases := []struct {
		at   time.Time
		want []string
	}{
		{at(10, 20), []string{"A"}},
		{at(10, 30), []string{"C"}}, // 90 分の区切りは 0 時起点なので 10:30
		{at(10, 40), []string{"A"}},
		{at(11, 0), []string{"A", "B"}},
		{at(12, 0), []string{"A", "B", "C"}},
	}
	for _, c := range cases {
		before := len(f.poster.calls)
		f.tickEvery(c.at, 4)
		got := f.poster.calls[before:]
		want := make([]string, len(c.want))
		for i, w := range c.want {
			want[i] = "chat1|" + w
		}
		if !slices.Equal(got, want) {
			t.Fatalf("%s の回 = %v, want %v", c.at.Format("15:04"), got, want)
		}
	}
}

// 毎回の一言と、今の配信に紐付けた今回の一言を、同じ回で一覧の並び順に投稿する。使わない一言と、別の配信の今回の一言は投稿しない。
func TestScheduledPoster_PostsAlwaysAndBoundOncePhrases(t *testing.T) {
	f := newScheduleFixture(t)
	savePhrases(t, f, "v1",
		phrase("once1", 20, domain.PhraseUsageOnce, time.Time{}),
		phrase("always", 20, domain.PhraseUsageAlways, time.Time{}),
		phrase("off", 20, domain.PhraseUsageOff, time.Time{}),
		phrase("once2", 20, domain.PhraseUsageOnce, time.Time{}),
	)
	f.tickEvery(time.Date(2026, 12, 2, 10, 20, 0, 0, jst), 5)
	if got := f.poster.calls; !slices.Equal(got, []string{"chat1|once1", "chat1|always", "chat1|once2"}) {
		t.Fatalf("calls = %v", got)
	}
}

// 配信の途中で今回にした一言は、変えた時刻より後の区切りから投稿する。ほかの一言の回は変わらない。
func TestScheduledPoster_PhraseChangedMidLiveWaitsForNextSlot(t *testing.T) {
	f := newScheduleFixture(t)
	a, b := phrase("A", 20, domain.PhraseUsageAlways, time.Time{}), phrase("B", 120, domain.PhraseUsageAlways, time.Time{})
	savePhrases(t, f, "v1", a, b)
	f.tick(time.Date(2026, 12, 2, 11, 59, 0, 0, jst)) // 11:40 の回の A
	savePhrases(t, f, "v1", a, b, phrase("C", 20, domain.PhraseUsageOnce, time.Date(2026, 12, 2, 12, 0, 30, 0, jst)))
	f.tickEvery(time.Date(2026, 12, 2, 12, 0, 40, 0, jst), 4)
	if got := f.poster.calls[1:]; !slices.Equal(got, []string{"chat1|A", "chat1|B"}) {
		t.Fatalf("12:00 の回 = %v, want A と B", got)
	}
	f.tickEvery(time.Date(2026, 12, 2, 12, 20, 0, 0, jst), 4)
	if got := f.poster.calls[3:]; !slices.Equal(got, []string{"chat1|A", "chat1|C"}) {
		t.Fatalf("12:20 の回 = %v, want A と C", got)
	}
}

// 間隔を変えた一言は、変えた時刻より後の、新しい間隔の区切りから投稿する。
func TestScheduledPoster_IntervalChangeWaitsForNewInterval(t *testing.T) {
	f := newScheduleFixture(t)
	savePhrases(t, f, "", phrase("A", 20, domain.PhraseUsageAlways, time.Time{}))
	f.tick(time.Date(2026, 12, 2, 12, 0, 0, 0, jst))
	savePhrases(t, f, "", phrase("A", 60, domain.PhraseUsageAlways, time.Date(2026, 12, 2, 12, 5, 0, 0, jst)))
	f.tick(time.Date(2026, 12, 2, 12, 20, 0, 0, jst))
	f.tick(time.Date(2026, 12, 2, 12, 40, 0, 0, jst))
	if len(f.poster.calls) != 1 {
		t.Fatalf("新しい間隔の区切りより前に投稿した: %v", f.poster.calls)
	}
	f.tick(time.Date(2026, 12, 2, 13, 0, 0, 0, jst))
	if len(f.poster.calls) != 2 {
		t.Fatalf("13:00 に投稿しなかった: %v", f.poster.calls)
	}
}

// 別のサーバで一言を毎回にすると、控えの使う一言が 0 件でも、次の 10 分の区切りで読み直して投稿を再開する。
func TestScheduledPoster_RereadsStoreEveryTenMinutes(t *testing.T) {
	f := newScheduleFixture(t)
	savePhrases(t, f, "", phrase("A", 20, domain.PhraseUsageOff, time.Time{}))
	f.tick(time.Date(2026, 12, 2, 10, 9, 0, 0, jst))
	saveOtherServer(t, f, "", phrase("A", 20, domain.PhraseUsageAlways, time.Date(2026, 12, 2, 10, 9, 30, 0, jst)))
	f.tick(time.Date(2026, 12, 2, 10, 20, 0, 0, jst))
	if got := f.poster.calls; len(got) != 1 || got[0] != "chat1|A" {
		t.Fatalf("別のサーバで毎回にした一言を投稿しなかった: %v", got)
	}
}

// 使う一言が 0 件の間は、オンのままでも回が来ても投稿しない。一言を全部削除した後に古い文言も投稿しない。
func TestScheduledPoster_NoPostWithoutActivePhrases(t *testing.T) {
	f := newScheduleFixture(t)
	saveConfig(t, f, []string{"古い文言"}, 20, time.Time{})
	savePhrases(t, f, "")
	f.tick(time.Date(2026, 12, 2, 10, 20, 0, 0, jst))
	savePhrases(t, f, "", phrase("A", 20, domain.PhraseUsageOff, time.Time{}))
	f.tick(time.Date(2026, 12, 2, 10, 40, 0, 0, jst))
	if len(f.poster.calls) != 0 {
		t.Fatalf("使う一言が 0 件なのに投稿した: %v", f.poster.calls)
	}
}

// 使う一言を削除すると、次の回からその一言を投稿しない。
func TestScheduledPoster_DeletedPhraseLeavesNextRound(t *testing.T) {
	f := newScheduleFixture(t)
	a, b := phrase("a", 20, domain.PhraseUsageAlways, time.Time{}), phrase("b", 20, domain.PhraseUsageAlways, time.Time{})
	savePhrases(t, f, "", a, b)
	f.tickEvery(time.Date(2026, 12, 2, 10, 20, 0, 0, jst), 2)
	savePhrases(t, f, "", a)
	f.tickEvery(time.Date(2026, 12, 2, 10, 40, 0, 0, jst), 2)
	if got := f.poster.calls; !slices.Equal(got, []string{"chat1|a", "chat1|b", "chat1|a"}) {
		t.Fatalf("calls = %v", got)
	}
}

// failSaveStore は failSave が真の間、Save で失敗を返す。
type failSaveStore struct {
	*memory.BotSettingsStore
	failSave bool
}

func (s *failSaveStore) Save(ctx context.Context, b domain.BotSettings, ver int64) error {
	if s.failSave {
		return errors.New("save failed")
	}
	return s.BotSettingsStore.Save(ctx, b, ver)
}

// 予約中に今回にした一言は紐付けないまま残り、配信が始まると紐付けを保存して、開始の後の最初の区切りから投稿する。
func TestScheduledPoster_BindsOncePhraseWhenLiveStarts(t *testing.T) {
	f := newReservedFixture(t)
	savePhrases(t, f, "", phrase("X", 20, domain.PhraseUsageOnce, time.Time{}))
	f.tick(time.Date(2026, 12, 2, 9, 50, 0, 0, jst))
	if s, _, _ := f.store.Load(context.Background()); s.OnceVideoID != "" || s.Phrases[0].Usage != domain.PhraseUsageOnce {
		t.Fatalf("予約中に紐付けたか解除した: %+v", s)
	}
	started := time.Date(2026, 12, 2, 10, 2, 0, 0, jst)
	f.live = domain.LiveState{Status: domain.StatusActive, VideoID: "v1", LiveChatID: "chat1", StartedAt: started}
	f.tick(started.Add(30 * time.Second))
	if s, _, _ := f.store.Load(context.Background()); s.OnceVideoID != "v1" {
		t.Fatalf("配信の開始で紐付けを保存しなかった: %+v", s)
	}
	f.tick(time.Date(2026, 12, 2, 10, 20, 0, 0, jst))
	if got := f.poster.calls; len(got) != 1 || got[0] != "chat1|X" {
		t.Fatalf("calls = %v", got)
	}
}

// 予約中に今回にした一言は、別の配信の予約に作り直しても使わないにならず、その配信が始まると紐付いて投稿される。
func TestScheduledPoster_KeepsOncePhraseWhenReservationChanges(t *testing.T) {
	f := newReservedFixture(t)
	savePhrases(t, f, "", phrase("X", 20, domain.PhraseUsageOnce, time.Time{}))
	f.tick(time.Date(2026, 12, 2, 9, 50, 0, 0, jst))
	f.live = domain.LiveState{Status: domain.StatusReserved, VideoID: "v2", LiveChatID: "chat2"}
	f.tick(time.Date(2026, 12, 2, 9, 55, 0, 0, jst))
	cur, ver, _ := f.store.Load(context.Background())
	if cur.OnceVideoID != "" || cur.Phrases[0].Usage != domain.PhraseUsageOnce {
		t.Fatalf("予約の作り直しで紐付けたか解除した: %+v", cur)
	}
	// 予約の作り直しで bot はオフになるので、新しい予約でオンにし直す。
	cur.Enabled, cur.VideoID, cur.EnabledAt = true, "v2", f.clock.Now()
	if err := f.store.Save(context.Background(), cur, ver); err != nil {
		t.Fatal(err)
	}
	f.sp.Apply(cur)
	started := time.Date(2026, 12, 2, 10, 2, 0, 0, jst)
	f.live = domain.LiveState{Status: domain.StatusActive, VideoID: "v2", LiveChatID: "chat2", StartedAt: started}
	f.tick(started.Add(30 * time.Second))
	f.tick(time.Date(2026, 12, 2, 10, 20, 0, 0, jst))
	if s, _, _ := f.store.Load(context.Background()); s.OnceVideoID != "v2" {
		t.Fatalf("新しい予約の配信に紐付けなかった: %+v", s)
	}
	if got := f.poster.calls; len(got) != 1 || got[0] != "chat2|X" {
		t.Fatalf("calls = %v", got)
	}
}

// 紐付けの保存に失敗しても、その読み込みでは今の配信に紐付けたものとして投稿し、次の /status で保存をやり直す。
func TestScheduledPoster_PostsOncePhraseWhenBindingSaveFails(t *testing.T) {
	f := newReservedFixture(t)
	savePhrases(t, f, "", phrase("X", 20, domain.PhraseUsageOnce, time.Time{}), phrase("Y", 20, domain.PhraseUsageAlways, time.Time{}))
	store := &failSaveStore{BotSettingsStore: f.store, failSave: true}
	f.sp.Store = store
	started := time.Date(2026, 12, 2, 10, 2, 0, 0, jst)
	f.live = domain.LiveState{Status: domain.StatusActive, VideoID: "v1", LiveChatID: "chat1", StartedAt: started}
	f.tick(started.Add(30 * time.Second))
	f.tickEvery(time.Date(2026, 12, 2, 10, 20, 0, 0, jst), 3)
	if got := f.poster.calls; !slices.Equal(got, []string{"chat1|X", "chat1|Y"}) {
		t.Fatalf("calls = %v, want X と Y", got)
	}
	store.failSave = false
	f.tick(time.Date(2026, 12, 2, 10, 21, 0, 0, jst))
	if s, _, _ := f.store.Load(context.Background()); s.OnceVideoID != "v1" {
		t.Fatalf("保存に成功する状態になっても紐付けを保存し直さなかった: %+v", s)
	}
}

// 解除の保存に失敗して紐付けが前の配信のまま残っても、別の配信では前の配信の今回の一言を投稿しない。
func TestScheduledPoster_SkipsPreviousLivesOncePhraseWhenReleaseFails(t *testing.T) {
	f := newScheduleFixture(t)
	saveOtherServer(t, f, "v0", phrase("X", 20, domain.PhraseUsageOnce, time.Time{}), phrase("Y", 20, domain.PhraseUsageAlways, time.Time{}))
	// サーバの作り直しを再現し、配信の状態を初めて知った読み込みで、前の配信の紐付けを解除する保存を失敗させる。
	f.sp = &ScheduledPoster{Store: &failSaveStore{BotSettingsStore: f.store, failSave: true}, Poster: NewPacedPoster(f.poster, f.clock, PostSpacing), Clock: f.clock}
	f.tick(time.Date(2026, 12, 2, 10, 15, 0, 0, jst))
	f.tickEvery(time.Date(2026, 12, 2, 10, 20, 0, 0, jst), 3)
	if got := f.poster.calls; !slices.Equal(got, []string{"chat1|Y"}) {
		t.Fatalf("calls = %v, want Y だけ", got)
	}
}

// 配信が終わると、投稿の処理はオフと今回の一言の解除を保存する。毎回の一言と間隔は変えない。
func TestScheduledPoster_ReleasesOncePhrasesWhenLiveEnds(t *testing.T) {
	f := newScheduleFixture(t)
	savePhrases(t, f, "v1", phrase("X", 20, domain.PhraseUsageOnce, time.Time{}), phrase("Y", 60, domain.PhraseUsageAlways, time.Time{}))
	f.live = domain.LiveState{Status: domain.StatusWaiting, VideoID: "v1"}
	f.tick(time.Date(2026, 12, 2, 10, 30, 0, 0, jst))
	s, _, _ := f.store.Load(context.Background())
	if s.Enabled || s.OnceVideoID != "" || s.Phrases[0].Usage != domain.PhraseUsageOff || s.Phrases[1].Usage != domain.PhraseUsageAlways || s.Phrases[1].IntervalMinutes != 60 {
		t.Fatalf("保存先 = %+v", s)
	}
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

// 保存先を直接書き換えて間隔が 0 になった一言は、0 による割り算を起こさず、投稿にも使わない。
func TestScheduledPoster_SkipsPhraseWithInvalidInterval(t *testing.T) {
	f := newScheduleFixture(t)
	savePhrases(t, f, "", phrase("X", 0, domain.PhraseUsageAlways, time.Time{}), phrase("Y", 20, domain.PhraseUsageAlways, time.Time{}))
	f.tick(time.Date(2026, 12, 2, 10, 20, 0, 0, jst))
	if got := f.poster.calls; !slices.Equal(got, []string{"chat1|Y"}) {
		t.Fatalf("calls = %v, want Y だけ", got)
	}
}
