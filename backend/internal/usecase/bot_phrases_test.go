package usecase

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/domain"
	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/port"
)

type phraseWant struct {
	text  string
	usage domain.PhraseUsage
}

func phraseTexts(ps []domain.BotPhrase) []phraseWant {
	out := make([]phraseWant, 0, len(ps))
	for _, p := range ps {
		out = append(out, phraseWant{p.Text, p.Usage})
	}
	return out
}

func TestMigratePhrases(t *testing.T) {
	saved := time.Date(2026, 12, 1, 9, 0, 0, 0, jst)
	a, b := ScheduledMessageA, ScheduledMessageB
	off, always := domain.PhraseUsageOff, domain.PhraseUsageAlways
	many := make([]string, 31)
	for i := range many {
		many[i] = fmt.Sprintf("m%d", i)
	}
	cases := []struct {
		name     string
		in       domain.BotSettings
		want     []phraseWant
		interval int
	}{
		{
			name:     "テンプレートも今の文言も保存していない",
			in:       domain.BotSettings{},
			want:     []phraseWant{{a, always}, {b, always}},
			interval: 20,
		},
		{
			name:     "テンプレートは一度も操作せず今の文言だけ保存している",
			in:       domain.BotSettings{Messages: []string{"x", "y"}, IntervalMinutes: 30, ConfigSavedAt: saved},
			want:     []phraseWant{{a, off}, {b, off}, {"x", always}, {"y", always}},
			interval: 30,
		},
		{
			name:     "テンプレートを全部削除した",
			in:       domain.BotSettings{Messages: []string{"x"}, IntervalMinutes: 30, ConfigSavedAt: saved, Templates: []domain.BotTemplate{}},
			want:     []phraseWant{{"x", always}},
			interval: 30,
		},
		{
			name: "テンプレートにある今の文言はその位置で毎回、無い文言は最後で毎回",
			in: domain.BotSettings{Messages: []string{"r", "s"}, IntervalMinutes: 30, ConfigSavedAt: saved, Templates: []domain.BotTemplate{
				{Name: "t1", Messages: []string{"p", "q"}, IntervalMinutes: 60},
				{Name: "t2", Messages: []string{"q", "r"}, IntervalMinutes: 10},
			}},
			want:     []phraseWant{{"p", off}, {"q", off}, {"r", always}, {"s", always}},
			interval: 30,
		},
		{
			name: "前後の空白だけが違う文言は 1 件にまとめる",
			in: domain.BotSettings{Messages: []string{"p "}, IntervalMinutes: 20, Templates: []domain.BotTemplate{
				{Name: "t", Messages: []string{" p", "p", "  "}, IntervalMinutes: 20},
			}},
			want:     []phraseWant{{"p", always}},
			interval: 20,
		},
		{
			name:     "今の文言が 5 件なら先頭 3 件が毎回で、10 分は 20 分にする",
			in:       domain.BotSettings{Messages: []string{"1", "2", "3", "4", "5"}, IntervalMinutes: 10, Templates: []domain.BotTemplate{}},
			want:     []phraseWant{{"1", always}, {"2", always}, {"3", always}, {"4", off}, {"5", off}},
			interval: 20,
		},
		{
			name:     "15 分は 20 分にする",
			in:       domain.BotSettings{Messages: []string{"x"}, IntervalMinutes: 15, Templates: []domain.BotTemplate{}},
			want:     []phraseWant{{"x", always}},
			interval: 20,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := migratePhrases(c.in)
			if !got.PhrasesMigrated {
				t.Fatal("移行済みになっていない")
			}
			if !reflect.DeepEqual(phraseTexts(got.Phrases), c.want) {
				t.Fatalf("一言 = %v, want %v", phraseTexts(got.Phrases), c.want)
			}
			for _, p := range got.Phrases {
				if p.ID == "" || p.IntervalMinutes != c.interval || !p.ChangedAt.Equal(c.in.ConfigSavedAt) {
					t.Fatalf("一言 = %+v, want 間隔 %d", p, c.interval)
				}
			}
			if !reflect.DeepEqual(got.Messages, c.in.Messages) || !reflect.DeepEqual(got.Templates, c.in.Templates) || got.IntervalMinutes != c.in.IntervalMinutes {
				t.Fatal("古い項目が変わった")
			}
		})
	}

	t.Run("30 件を超えても全部を保つ", func(t *testing.T) {
		got := migratePhrases(domain.BotSettings{Messages: []string{"x"}, Templates: []domain.BotTemplate{{Name: "t", Messages: many, IntervalMinutes: 20}}})
		if len(got.Phrases) != 32 {
			t.Fatalf("件数 = %d, want 32", len(got.Phrases))
		}
	})
}

func TestGet_SavesMigrationOnce(t *testing.T) {
	uc, store := newBotSettingsFixture(t, domain.LiveState{Status: domain.StatusWaiting})
	ctx := context.Background()
	if err := store.Save(ctx, domain.BotSettings{Messages: []string{"x"}, IntervalMinutes: 30}, 0); err != nil {
		t.Fatal(err)
	}
	out, err := uc.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	s, ver, _ := store.Load(ctx)
	if ver != 2 || !s.PhrasesMigrated || !reflect.DeepEqual(out.Phrases, s.Phrases) {
		t.Fatalf("ver=%d 保存先=%+v 応答=%+v", ver, s.Phrases, out.Phrases)
	}
	again, err := uc.Get(ctx)
	if _, ver2, _ := store.Load(ctx); err != nil || ver2 != 2 || !reflect.DeepEqual(again.Phrases, out.Phrases) {
		t.Fatalf("2 回目の取得で移行し直した: ver=%d err=%v", ver2, err)
	}
}

func TestGet_KeepsZeroPhrasesAfterDeletingAll(t *testing.T) {
	uc, store := newBotSettingsFixture(t, domain.LiveState{Status: domain.StatusWaiting})
	ctx := context.Background()
	if err := store.Save(ctx, domain.BotSettings{PhrasesMigrated: true, Messages: []string{"x"}}, 0); err != nil {
		t.Fatal(err)
	}
	out, err := uc.Get(ctx)
	if _, ver, _ := store.Load(ctx); err != nil || out.Phrases == nil || len(out.Phrases) != 0 || ver != 1 {
		t.Fatalf("一言 = %+v ver=%d err=%v", out.Phrases, ver, err)
	}
}

func TestGet_KeepsOldFieldsForOldScreen(t *testing.T) {
	uc, store := newBotSettingsFixture(t, domain.LiveState{Status: domain.StatusActive, VideoID: "v1"})
	ctx := context.Background()
	old := domain.BotSettings{Messages: []string{"x", "y"}, IntervalMinutes: 15, ConfigSavedAt: time.Now(), Templates: []domain.BotTemplate{{Name: "t", Messages: []string{"p"}, IntervalMinutes: 30}}}
	if err := store.Save(ctx, old, 0); err != nil {
		t.Fatal(err)
	}
	before := uc.view(old, domain.LiveState{Status: domain.StatusActive, VideoID: "v1"})
	out, err := uc.Get(ctx)
	if err != nil || !reflect.DeepEqual(out.Messages, before.Messages) || out.IntervalMinutes != 15 || !reflect.DeepEqual(out.Templates, before.Templates) {
		t.Fatalf("古い項目が変わった: %+v err=%v", out, err)
	}
	if _, err := uc.Set(ctx, true); err != nil {
		t.Fatal(err)
	}
	if _, err := uc.Set(ctx, false); err != nil {
		t.Fatal(err)
	}
	s, _, _ := store.Load(ctx)
	if !reflect.DeepEqual(s.Messages, old.Messages) || s.IntervalMinutes != 15 || !reflect.DeepEqual(s.Templates, old.Templates) || len(s.Phrases) != 3 {
		t.Fatalf("オンオフで古い項目か一言が変わった: %+v", s)
	}
}

// newMigratedPhraseFixture は、移行済みで一言を usages の使い方で登録した保存先を作る。一言の文は p0, p1, ... にする。
func newMigratedPhraseFixture(t *testing.T, usages ...domain.PhraseUsage) (*BotSettingsUsecase, port.BotSettingsStore, []domain.BotPhrase) {
	t.Helper()
	uc, store := newBotSettingsFixture(t, domain.LiveState{Status: domain.StatusWaiting})
	phrases := make([]domain.BotPhrase, len(usages))
	for i, u := range usages {
		phrases[i] = domain.BotPhrase{ID: fmt.Sprintf("id%d", i), Text: fmt.Sprintf("p%d", i), IntervalMinutes: 20, Usage: u}
	}
	if err := store.Save(context.Background(), domain.BotSettings{PhrasesMigrated: true, Phrases: phrases}, 0); err != nil {
		t.Fatal(err)
	}
	return uc, store, phrases
}

func TestAddPhrase_AppendsOffWithDefaultInterval(t *testing.T) {
	uc, store, _ := newMigratedPhraseFixture(t, domain.PhraseUsageAlways)
	out, err := uc.AddPhrase(context.Background(), " 新しい一言 ")
	if err != nil {
		t.Fatal(err)
	}
	last := out.Phrases[len(out.Phrases)-1]
	if len(out.Phrases) != 2 || last.Text != "新しい一言" || last.IntervalMinutes != 20 || last.Usage != domain.PhraseUsageOff || last.ID == "" {
		t.Fatalf("一言 = %+v", out.Phrases)
	}
	if s, _, _ := store.Load(context.Background()); !reflect.DeepEqual(s.Phrases, out.Phrases) {
		t.Fatal("応答と保存先が違う")
	}
}

func TestUpdatePhrase_TextKeepsUsageAndChangedAt(t *testing.T) {
	uc, _, before := newMigratedPhraseFixture(t, domain.PhraseUsageAlways)
	uc.Clock.(*mutableClock).Advance(time.Hour)
	out, err := uc.UpdatePhrase(context.Background(), "id0", PhraseChange{Text: new("変えた文")})
	if err != nil || out.Phrases[0].Text != "変えた文" || out.Phrases[0].Usage != domain.PhraseUsageAlways || !out.Phrases[0].ChangedAt.Equal(before[0].ChangedAt) {
		t.Fatalf("一言 = %+v err=%v", out.Phrases, err)
	}
	// 間隔だけを変える画面は、変えていない文も一緒に送る
	out, err = uc.UpdatePhrase(context.Background(), "id0", PhraseChange{Text: new("変えた文"), IntervalMinutes: new(60)})
	if err != nil || out.Phrases[0].IntervalMinutes != 60 {
		t.Fatalf("自分と同じ文で保存できない: %+v err=%v", out.Phrases, err)
	}
}

func TestUpdatePhrase_IntervalAndUsageUpdateChangedAt(t *testing.T) {
	uc, _, _ := newMigratedPhraseFixture(t, domain.PhraseUsageOff, domain.PhraseUsageOff)
	clock := uc.Clock.(*mutableClock)
	clock.Advance(time.Hour)
	out, err := uc.UpdatePhrase(context.Background(), "id0", PhraseChange{IntervalMinutes: new(90)})
	if err != nil || !out.Phrases[0].ChangedAt.Equal(clock.Now()) {
		t.Fatalf("間隔の変更で変えた時刻が変わらない: %+v err=%v", out.Phrases[0], err)
	}
	clock.Advance(time.Hour)
	out, err = uc.UpdatePhrase(context.Background(), "id1", PhraseChange{Usage: new(domain.PhraseUsageOnce)})
	if err != nil || !out.Phrases[1].ChangedAt.Equal(clock.Now()) || out.Phrases[1].Usage != domain.PhraseUsageOnce {
		t.Fatalf("使い方の変更で変えた時刻が変わらない: %+v err=%v", out.Phrases[1], err)
	}
}

func TestUpdatePhrase_OnceToAlwaysKeepsThree(t *testing.T) {
	uc, _, _ := newMigratedPhraseFixture(t, domain.PhraseUsageOnce, domain.PhraseUsageOnce, domain.PhraseUsageOnce)
	out, err := uc.UpdatePhrase(context.Background(), "id1", PhraseChange{Usage: new(domain.PhraseUsageAlways)})
	if err != nil || out.Phrases[1].Usage != domain.PhraseUsageAlways {
		t.Fatalf("一言 = %+v err=%v", out.Phrases, err)
	}
}

func TestUpdatePhrase_AlwaysToOffIsNotOnce(t *testing.T) {
	uc, _, _ := newMigratedPhraseFixture(t, domain.PhraseUsageAlways)
	out, err := uc.UpdatePhrase(context.Background(), "id0", PhraseChange{Usage: new(domain.PhraseUsageOff)})
	if err != nil || out.Phrases[0].Usage != domain.PhraseUsageOff {
		t.Fatalf("一言 = %+v err=%v", out.Phrases, err)
	}
}

func TestDeletePhrase_RemovesActivePhrase(t *testing.T) {
	uc, _, _ := newMigratedPhraseFixture(t, domain.PhraseUsageAlways, domain.PhraseUsageAlways, domain.PhraseUsageAlways)
	out, err := uc.DeletePhrase(context.Background(), "id1")
	if err != nil || !reflect.DeepEqual(phraseTexts(out.Phrases), []phraseWant{{"p0", domain.PhraseUsageAlways}, {"p2", domain.PhraseUsageAlways}}) {
		t.Fatalf("一言 = %+v err=%v", out.Phrases, err)
	}
	// 使う一言が 2 件に減ったので、使わない一言を毎回にできる
	added, err := uc.AddPhrase(context.Background(), "x")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := uc.UpdatePhrase(context.Background(), added.Phrases[2].ID, PhraseChange{Usage: new(domain.PhraseUsageAlways)}); err != nil {
		t.Fatalf("削除の後も使う一言が 3 件のまま: %v", err)
	}
}

func TestAddPhrase_MigratesAndAddsInOneSave(t *testing.T) {
	uc, store := newBotSettingsFixture(t, domain.LiveState{Status: domain.StatusWaiting})
	ctx := context.Background()
	if err := store.Save(ctx, domain.BotSettings{Messages: []string{"x"}, Templates: []domain.BotTemplate{}}, 0); err != nil {
		t.Fatal(err)
	}
	out, err := uc.AddPhrase(ctx, "y")
	s, ver, _ := store.Load(ctx)
	want := []phraseWant{{"x", domain.PhraseUsageAlways}, {"y", domain.PhraseUsageOff}}
	if err != nil || ver != 2 || !s.PhrasesMigrated || !reflect.DeepEqual(phraseTexts(out.Phrases), want) {
		t.Fatalf("ver=%d 一言=%+v err=%v", ver, out.Phrases, err)
	}
}

func TestPhraseNotFound(t *testing.T) {
	uc, store, _ := newMigratedPhraseFixture(t, domain.PhraseUsageOff)
	out, err := uc.DeletePhrase(context.Background(), "none")
	if err != nil || len(out.Phrases) != 1 {
		t.Fatalf("削除: 一言=%+v err=%v", out.Phrases, err)
	}
	_, verBefore, _ := store.Load(context.Background())
	_, err = uc.UpdatePhrase(context.Background(), "none", PhraseChange{IntervalMinutes: new(30)})
	var apiErr *domain.APIError
	if !errors.As(err, &apiErr) || apiErr.Code != domain.ErrCodeInvalidArgument {
		t.Fatalf("変更: err = %v, want invalid_argument", err)
	}
	if _, ver, _ := store.Load(context.Background()); ver != verBefore {
		t.Fatal("見つからない一言の変更で保存した")
	}
}

func TestPhraseOperations_RejectInvalid(t *testing.T) {
	cases := []struct {
		name   string
		usages []domain.PhraseUsage
		op     func(*BotSettingsUsecase) error
	}{
		{"201 文字", nil, func(u *BotSettingsUsecase) error {
			_, err := u.AddPhrase(context.Background(), strings.Repeat("あ", 201))
			return err
		}},
		{"空白だけ", nil, func(u *BotSettingsUsecase) error { _, err := u.AddPhrase(context.Background(), "  "); return err }},
		{"前後の空白だけ違う同じ文", []domain.PhraseUsage{domain.PhraseUsageOff}, func(u *BotSettingsUsecase) error {
			_, err := u.AddPhrase(context.Background(), " p0 ")
			return err
		}},
		{"変更で同じ文", []domain.PhraseUsage{domain.PhraseUsageOff, domain.PhraseUsageOff}, func(u *BotSettingsUsecase) error {
			_, err := u.UpdatePhrase(context.Background(), "id1", PhraseChange{Text: new("p0")})
			return err
		}},
		{"31 件目", make([]domain.PhraseUsage, MaxBotPhrases), func(u *BotSettingsUsecase) error {
			_, err := u.AddPhrase(context.Background(), "31 件目")
			return err
		}},
		{"4 件目の使う一言", []domain.PhraseUsage{domain.PhraseUsageAlways, domain.PhraseUsageOnce, domain.PhraseUsageAlways, domain.PhraseUsageOff}, func(u *BotSettingsUsecase) error {
			_, err := u.UpdatePhrase(context.Background(), "id3", PhraseChange{Usage: new(domain.PhraseUsageOnce)})
			return err
		}},
		{"一覧に無い間隔", []domain.PhraseUsage{domain.PhraseUsageOff}, func(u *BotSettingsUsecase) error {
			_, err := u.UpdatePhrase(context.Background(), "id0", PhraseChange{IntervalMinutes: new(15)})
			return err
		}},
		{"3 値に無い使い方", []domain.PhraseUsage{domain.PhraseUsageOff}, func(u *BotSettingsUsecase) error {
			_, err := u.UpdatePhrase(context.Background(), "id0", PhraseChange{Usage: new(domain.PhraseUsage("foo"))})
			return err
		}},
		{"毎回から今回", []domain.PhraseUsage{domain.PhraseUsageAlways}, func(u *BotSettingsUsecase) error {
			_, err := u.UpdatePhrase(context.Background(), "id0", PhraseChange{Usage: new(domain.PhraseUsageOnce)})
			return err
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			usages := c.usages
			for i := range usages {
				if usages[i] == "" {
					usages[i] = domain.PhraseUsageOff
				}
			}
			uc, store, _ := newMigratedPhraseFixture(t, usages...)
			before, verBefore, _ := store.Load(context.Background())
			before.Phrases = slices.Clone(before.Phrases)
			schedBefore := uc.Scheduler.settings
			schedBefore.Phrases = slices.Clone(schedBefore.Phrases)
			err := c.op(uc)
			var apiErr *domain.APIError
			if !errors.As(err, &apiErr) || apiErr.Code != domain.ErrCodeInvalidArgument {
				t.Fatalf("err = %v, want invalid_argument", err)
			}
			after, ver, _ := store.Load(context.Background())
			if ver != verBefore || !reflect.DeepEqual(after, before) {
				t.Fatal("検証に失敗したのに保存先が変わった")
			}
			if !reflect.DeepEqual(uc.Scheduler.settings, schedBefore) {
				t.Fatal("検証に失敗したのにスケジューラへ反映した")
			}
		})
	}
}

func TestPhrases_OverLimitAfterMigrationRejectsAdd(t *testing.T) {
	uc, store := newBotSettingsFixture(t, domain.LiveState{Status: domain.StatusWaiting})
	ctx := context.Background()
	many := make([]string, 31)
	for i := range many {
		many[i] = fmt.Sprintf("m%d", i)
	}
	if err := store.Save(ctx, domain.BotSettings{Templates: []domain.BotTemplate{{Name: "t", Messages: many, IntervalMinutes: 20}}, Messages: []string{"m0"}}, 0); err != nil {
		t.Fatal(err)
	}
	out, err := uc.Get(ctx)
	if err != nil || len(out.Phrases) != 31 {
		t.Fatalf("件数 = %d err=%v", len(out.Phrases), err)
	}
	if _, err := uc.AddPhrase(ctx, "x"); err == nil {
		t.Fatal("31 件ある記録に登録できた")
	}
}

// interruptingStore は Save の直前に interrupt を呼び、読み込みと保存の間に別の保存が入った状態を作る。
type interruptingStore struct {
	port.BotSettingsStore
	saves     int
	interrupt func(n int, inner port.BotSettingsStore)
}

func (s *interruptingStore) Save(ctx context.Context, settings domain.BotSettings, version int64) error {
	s.saves++
	if s.interrupt != nil {
		s.interrupt(s.saves, s.BotSettingsStore)
	}
	return s.BotSettingsStore.Save(ctx, settings, version)
}

func TestGet_UsesOtherServersMigration(t *testing.T) {
	uc, mem := newBotSettingsFixture(t, domain.LiveState{Status: domain.StatusWaiting})
	ctx := context.Background()
	if err := mem.Save(ctx, domain.BotSettings{Messages: []string{"x"}}, 0); err != nil {
		t.Fatal(err)
	}
	var other domain.BotSettings
	uc.Store = &interruptingStore{BotSettingsStore: mem, interrupt: func(n int, inner port.BotSettingsStore) {
		if n != 1 {
			return
		}
		cur, ver, _ := inner.Load(ctx)
		other = migratePhrases(cur)
		if err := inner.Save(ctx, other, ver); err != nil {
			t.Fatal(err)
		}
	}}
	out, err := uc.Get(ctx)
	if err != nil || !reflect.DeepEqual(out.Phrases, other.Phrases) {
		t.Fatalf("相手の移行の結果を使っていない: %+v err=%v", out.Phrases, err)
	}
	if s, ver, _ := mem.Load(ctx); ver != 2 || !reflect.DeepEqual(s.Phrases, other.Phrases) {
		t.Fatalf("移行を保存し直した: ver=%d", ver)
	}
}

func TestUpdatePhrase_ConcurrentOnceRespectsLimit(t *testing.T) {
	uc, mem, _ := newMigratedPhraseFixture(t, domain.PhraseUsageAlways, domain.PhraseUsageOnce, domain.PhraseUsageOff, domain.PhraseUsageOff)
	ctx := context.Background()
	uc.Store = &interruptingStore{BotSettingsStore: mem, interrupt: func(n int, inner port.BotSettingsStore) {
		if n != 1 {
			return
		}
		// 別のタブが id2 を今回にした
		cur, ver, _ := inner.Load(ctx)
		next := cur
		next.Phrases = slices.Clone(cur.Phrases)
		next.Phrases[2].Usage = domain.PhraseUsageOnce
		if err := inner.Save(ctx, next, ver); err != nil {
			t.Fatal(err)
		}
	}}
	_, err := uc.UpdatePhrase(ctx, "id3", PhraseChange{Usage: new(domain.PhraseUsageOnce)})
	var apiErr *domain.APIError
	if !errors.As(err, &apiErr) || apiErr.Code != domain.ErrCodeInvalidArgument {
		t.Fatalf("err = %v, want invalid_argument", err)
	}
	s, _, _ := mem.Load(ctx)
	if s.Phrases[3].Usage != domain.PhraseUsageOff {
		t.Fatalf("上限を超えて保存した: %+v", s.Phrases)
	}
}

func TestUpdatePhrase_SaveFailureChangesNothing(t *testing.T) {
	uc, mem, _ := newMigratedPhraseFixture(t, domain.PhraseUsageOff)
	ctx := context.Background()
	// 毎回の保存の前に別の保存が入る。読み込んだ一覧をそのまま保存し直すので、保存先は同じ配列を参照し続ける
	uc.Store = &interruptingStore{BotSettingsStore: mem, interrupt: func(_ int, inner port.BotSettingsStore) {
		cur, ver, _ := inner.Load(ctx)
		if err := inner.Save(ctx, cur, ver); err != nil {
			t.Fatal(err)
		}
	}}
	_, err := uc.UpdatePhrase(ctx, "id0", PhraseChange{Usage: new(domain.PhraseUsageAlways)})
	if !errors.Is(err, port.ErrConflict) {
		t.Fatalf("err = %v, want ErrConflict", err)
	}
	if s, _, _ := mem.Load(ctx); s.Phrases[0].Usage != domain.PhraseUsageOff {
		t.Fatalf("保存に失敗したのに保存先の一言が変わった: %+v", s.Phrases)
	}
	for _, p := range uc.Scheduler.settings.Phrases {
		if p.Usage != domain.PhraseUsageOff {
			t.Fatal("保存に失敗したのにスケジューラへ反映した")
		}
	}
}

func TestUpdatePhrase_SameUsageWithThreeActiveSucceeds(t *testing.T) {
	uc, _, before := newMigratedPhraseFixture(t, domain.PhraseUsageAlways, domain.PhraseUsageOnce, domain.PhraseUsageAlways)
	uc.Clock.(*mutableClock).Advance(time.Hour)
	// 画面は変えていない使い方も一緒に送る
	out, err := uc.UpdatePhrase(context.Background(), "id0", PhraseChange{Text: new("p0"), Usage: new(domain.PhraseUsageAlways)})
	if err != nil || out.Phrases[0].Usage != domain.PhraseUsageAlways || !out.Phrases[0].ChangedAt.Equal(before[0].ChangedAt) {
		t.Fatalf("一言 = %+v err=%v", out.Phrases[0], err)
	}
}

func TestPhrases_NotMigratedRecord(t *testing.T) {
	ctx := context.Background()
	setup := func(t *testing.T) (*BotSettingsUsecase, port.BotSettingsStore) {
		uc, store := newBotSettingsFixture(t, domain.LiveState{Status: domain.StatusWaiting})
		if err := store.Save(ctx, domain.BotSettings{Messages: []string{"x"}, Templates: []domain.BotTemplate{}}, 0); err != nil {
			t.Fatal(err)
		}
		return uc, store
	}
	t.Run("一覧に無い一言の削除は移行を保存する", func(t *testing.T) {
		uc, store := setup(t)
		out, err := uc.DeletePhrase(ctx, "none")
		s, ver, _ := store.Load(ctx)
		if err != nil || ver != 2 || !s.PhrasesMigrated || len(out.Phrases) != 1 {
			t.Fatalf("ver=%d 一言=%+v err=%v", ver, out.Phrases, err)
		}
	})
	t.Run("一覧に無い一言の変更は移行も保存しない", func(t *testing.T) {
		uc, store := setup(t)
		_, err := uc.UpdatePhrase(ctx, "none", PhraseChange{IntervalMinutes: new(30)})
		var apiErr *domain.APIError
		if !errors.As(err, &apiErr) || apiErr.Code != domain.ErrCodeInvalidArgument {
			t.Fatalf("err = %v, want invalid_argument", err)
		}
		if s, ver, _ := store.Load(ctx); ver != 1 || s.PhrasesMigrated {
			t.Fatalf("ver=%d 移行済み=%v", ver, s.PhrasesMigrated)
		}
	})
}

func TestSyncOncePhrases(t *testing.T) {
	live := func(v string) domain.LiveState { return domain.LiveState{Status: domain.StatusActive, VideoID: v} }
	cases := []struct {
		name      string
		usage     domain.PhraseUsage
		onceVideo string
		st        domain.LiveState
		wantUsage domain.PhraseUsage
		wantVideo string
		changed   bool
	}{
		{"今回の一言が無ければ紐付けを消す", domain.PhraseUsageAlways, "v1", live("v1"), domain.PhraseUsageAlways, "", true},
		{"紐付けが無く配信中なら紐付ける", domain.PhraseUsageOnce, "", live("v1"), domain.PhraseUsageOnce, "v1", true},
		{"紐付けが無く予約中なら変えない", domain.PhraseUsageOnce, "", domain.LiveState{Status: domain.StatusReserved, VideoID: "v1"}, domain.PhraseUsageOnce, "", false},
		{"紐付けが無く待機中なら変えない", domain.PhraseUsageOnce, "", domain.LiveState{Status: domain.StatusWaiting}, domain.PhraseUsageOnce, "", false},
		{"紐付けた配信の配信中なら変えない", domain.PhraseUsageOnce, "v1", live("v1"), domain.PhraseUsageOnce, "v1", false},
		{"紐付けた配信が終わったら解除する", domain.PhraseUsageOnce, "v1", domain.LiveState{Status: domain.StatusWaiting, VideoID: "v1"}, domain.PhraseUsageOff, "", true},
		{"別の配信が始まったら解除する", domain.PhraseUsageOnce, "v1", live("v2"), domain.PhraseUsageOff, "", true},
		{"次の配信の予約で解除する", domain.PhraseUsageOnce, "v1", domain.LiveState{Status: domain.StatusReserved, VideoID: "v2"}, domain.PhraseUsageOff, "", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			changedAt := time.Date(2026, 12, 2, 10, 0, 0, 0, jst)
			phrases := []domain.BotPhrase{
				{ID: "a", Text: "a", IntervalMinutes: 20, Usage: domain.PhraseUsageAlways, ChangedAt: changedAt},
				{ID: "b", Text: "b", IntervalMinutes: 20, Usage: c.usage, ChangedAt: changedAt},
			}
			in := domain.BotSettings{PhrasesMigrated: true, Phrases: phrases, OnceVideoID: c.onceVideo}
			out, changed := syncOncePhrases(in, c.st)
			if changed != c.changed || out.OnceVideoID != c.wantVideo || out.Phrases[1].Usage != c.wantUsage {
				t.Fatalf("changed=%v video=%q usage=%q, want %v %q %q", changed, out.OnceVideoID, out.Phrases[1].Usage, c.changed, c.wantVideo, c.wantUsage)
			}
			if out.Phrases[0].Usage != domain.PhraseUsageAlways || !out.Phrases[1].ChangedAt.Equal(changedAt) {
				t.Fatalf("毎回の一言か変えた時刻が変わった: %+v", out.Phrases)
			}
			// 保存先の記録と同じ配列を書き換えると、保存に失敗しても保存先の一言が変わる
			if phrases[1].Usage != c.usage {
				t.Fatal("渡した一覧を書き換えた")
			}
		})
	}
}
