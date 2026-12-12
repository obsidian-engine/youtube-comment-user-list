package usecase

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/domain"
	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/logging"
	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/port"
)

// BotSettingsView は画面に返す定期投稿の設定。
type BotSettingsView struct {
	Enabled         bool                 `json:"enabled"`
	Live            bool                 `json:"live"`
	Reserved        bool                 `json:"reserved"`  // 配信の予約中か。予約中もオンにでき、配信が始まると投稿を始める
	Available       bool                 `json:"available"` // bot アカウントが設定され、投稿できるか
	IntervalMinutes int                  `json:"intervalMinutes"`
	Messages        []string             `json:"messages"`
	Templates       []domain.BotTemplate `json:"templates"`
	// Phrases は登録した一言の一覧。Messages・IntervalMinutes・Templates は古い画面のために、保存した古い項目から計算して返す
	Phrases []domain.BotPhrase `json:"phrases"`
	// NoPostReason は、オンにしても投稿しない理由。投稿できる状態なら空にする
	NoPostReason string `json:"noPostReason"`
}

// MaxScheduledMessageRunes は一言 1 件の文字数の上限。
const MaxScheduledMessageRunes = 200

// BotSettingsUsecase は定期投稿のオンオフを読み書きする。
type BotSettingsUsecase struct {
	Store     port.BotSettingsStore
	State     port.StateRepo
	Clock     port.Clock
	Scheduler *ScheduledPoster
}

// Get は、保存先がオンで、対象の配信が今の配信中か予約中の配信のときだけオンを返す。
// 移行していない記録の移行と、今回の一言の紐付けと解除を保存してから返す。
// 移行の保存に失敗したときは失敗を返し、紐付けと解除だけの保存に失敗したときは反映した記録を返す。
func (u *BotSettingsUsecase) Get(ctx context.Context) (BotSettingsView, error) {
	st, err := u.State.Get(ctx)
	if err != nil {
		return BotSettingsView{}, err
	}
	s, err := u.saveSynced(ctx, st)
	if err != nil {
		return BotSettingsView{}, err
	}
	return u.view(s, st), nil
}

// Set はオンオフを保存する。配信中でも予約中でもないときと、使う一言が 0 件のときにオンにしようとしたら conflict を返し、何も保存しない。
func (u *BotSettingsUsecase) Set(ctx context.Context, enabled bool) (BotSettingsView, error) {
	st, err := u.State.Get(ctx)
	if err != nil {
		return BotSettingsView{}, err
	}
	if enabled {
		if u.Scheduler == nil {
			return BotSettingsView{}, &domain.APIError{Code: domain.ErrCodeConflict, Message: "bot アカウントが設定されていないので、定期投稿をオンにできません"}
		}
		if st.Status != domain.StatusActive && st.Status != domain.StatusReserved {
			return BotSettingsView{}, &domain.APIError{Code: domain.ErrCodeConflict, Message: "定期投稿は配信中か予約中だけオンにできます"}
		}
	}
	next, err := u.update(ctx, func(cur domain.BotSettings) (domain.BotSettings, error) {
		cur, _ = syncOncePhrases(migratePhrases(cur), st)
		if !enabled {
			return cur.Off(), nil
		}
		// 解除する前の一覧で件数を集計すると、前の配信の今回の一言も使う一言に含め、何も投稿しない状態でオンにできるので、解除した後の一覧で集計する。
		if countActivePhrases(cur.Phrases) == 0 {
			return domain.BotSettings{}, &domain.APIError{Code: domain.ErrCodeConflict, Message: "使う一言が 0 件なので、定期投稿をオンにできません"}
		}
		cur.Enabled, cur.VideoID, cur.EnabledAt = true, st.VideoID, u.Clock.Now()
		return cur, nil
	})
	if err != nil {
		return BotSettingsView{}, err
	}
	return u.view(next, st), nil
}

// PhraseChange は一言の変更で送られた項目。nil の項目は変えない。
type PhraseChange struct {
	Text            *string
	IntervalMinutes *int
	Usage           *domain.PhraseUsage
}

// AddPhrase は一言を一覧の最後に登録する。間隔は 20 分、使い方は使わないにする。
// 条件に合わないときは何も保存せず invalid_argument を返す。
func (u *BotSettingsUsecase) AddPhrase(ctx context.Context, text string) (BotSettingsView, error) {
	t, err := cleanPhraseText(text)
	if err != nil {
		return BotSettingsView{}, err
	}
	return u.changePhrases(ctx, func(cur []domain.BotPhrase) ([]domain.BotPhrase, error) {
		if len(cur) >= MaxBotPhrases {
			return nil, invalidPhrase(fmt.Sprintf("一言は %d 件まで登録できます。不要な一言を削除してください", MaxBotPhrases))
		}
		if err := checkSameText(cur, t, ""); err != nil {
			return nil, err
		}
		return append(cur, domain.BotPhrase{
			ID: newPhraseID(), Text: t, IntervalMinutes: DefaultPhraseIntervalMinutes, Usage: domain.PhraseUsageOff, ChangedAt: u.Clock.Now(),
		}), nil
	})
}

// UpdatePhrase は一言の文・間隔・使い方のうち、送られた項目だけを変える。
// 変えた時刻は、使い方か間隔が実際に変わったときだけ更新し、文の変更では更新しない。
// 一言が無いときと条件に合わないときは、何も保存せず invalid_argument を返す。
func (u *BotSettingsUsecase) UpdatePhrase(ctx context.Context, id string, c PhraseChange) (BotSettingsView, error) {
	c, err := c.clean()
	if err != nil {
		return BotSettingsView{}, err
	}
	return u.changePhrases(ctx, func(cur []domain.BotPhrase) ([]domain.BotPhrase, error) {
		i := slices.IndexFunc(cur, func(p domain.BotPhrase) bool { return p.ID == id })
		if i < 0 {
			return nil, invalidPhrase("指定した一言が見つかりません。画面を開き直してください")
		}
		p := cur[i]
		if c.Text != nil {
			p.Text = *c.Text
		}
		if err := checkSameText(cur, p.Text, id); err != nil {
			return nil, err
		}
		usage := p.Usage
		if c.Usage != nil {
			usage = *c.Usage
		}
		if err := checkUsageChange(cur, p.Usage, usage); err != nil {
			return nil, err
		}
		changed := usage != p.Usage
		p.Usage = usage
		if c.IntervalMinutes != nil && *c.IntervalMinutes != p.IntervalMinutes {
			p.IntervalMinutes, changed = *c.IntervalMinutes, true
		}
		if changed {
			p.ChangedAt = u.Clock.Now()
		}
		cur[i] = p
		return cur, nil
	})
}

// DeletePhrase は識別子が一致する一言を削除する。無いときも一覧を変えずに保存し、今の設定を返す。
func (u *BotSettingsUsecase) DeletePhrase(ctx context.Context, id string) (BotSettingsView, error) {
	return u.changePhrases(ctx, func(cur []domain.BotPhrase) ([]domain.BotPhrase, error) {
		return slices.DeleteFunc(cur, func(p domain.BotPhrase) bool { return p.ID == id }), nil
	})
}

// changePhrases は保存先の最新の一言の一覧を change で書き換えて保存する。保存が重なったら読み直した一覧で判定し直す。
// 移行していない記録は、書き換えの前に移行し、移行と操作を 1 回の保存にまとめる。
func (u *BotSettingsUsecase) changePhrases(ctx context.Context, change func([]domain.BotPhrase) ([]domain.BotPhrase, error)) (BotSettingsView, error) {
	st, err := u.State.Get(ctx)
	if err != nil {
		return BotSettingsView{}, err
	}
	next, err := u.update(ctx, func(cur domain.BotSettings) (domain.BotSettings, error) {
		// 前の配信の今回の一言を解除せずに書き換えると、その一言を使う一言の上限の件数に含めてしまうので、書き換えの前に解除する。
		cur, _ = syncOncePhrases(migratePhrases(cur), st)
		// メモリの保存先は読み出した一覧と同じ配列を参照しているので、複製してから書き換える。
		p, err := change(slices.Clone(cur.Phrases))
		if err != nil {
			return domain.BotSettings{}, err
		}
		cur.Phrases = p
		// 書き換えで今回にした一言は、書き換えの前の判定では今の配信に紐付かないので、書き換えた後にも今回の一言の紐付けと解除を判定し直す。
		cur, _ = syncOncePhrases(cur, st)
		return cur, nil
	})
	if err != nil {
		return BotSettingsView{}, err
	}
	return u.view(next, st), nil
}

// saveSynced は保存先を読み、移行と今回の一言の紐付けと解除を反映した記録を返す。記録が変わるときは 1 回の保存にまとめる。
// 別の保存と重なったら、読み直した記録で判定し直す (1 回まで)。
func (u *BotSettingsUsecase) saveSynced(ctx context.Context, st domain.LiveState) (domain.BotSettings, error) {
	for attempt := 0; ; attempt++ {
		cur, ver, err := u.Store.Load(ctx)
		if err != nil {
			return domain.BotSettings{}, err
		}
		next, changed := syncOncePhrases(migratePhrases(cur), st)
		if !changed && cur.PhrasesMigrated {
			return next, nil
		}
		err = u.Store.Save(ctx, next, ver)
		if err == nil {
			if u.Scheduler != nil {
				u.Scheduler.Apply(next)
			}
			return next, nil
		}
		if errors.Is(err, port.ErrConflict) && attempt == 0 {
			continue
		}
		// 保存していない移行の識別子を画面へ返すと、次の取得で移行し直して識別子が変わり、画面から変更・削除できなくなるので、移行を保存できなかったときは失敗を返す。
		if !cur.PhrasesMigrated {
			return domain.BotSettings{}, err
		}
		// 紐付けと解除だけの保存の失敗は、投稿の処理と次の取得が保存をやり直すので、反映した記録を返す。
		logging.Log(ctx, "warn", "BOT_SETTINGS", "save once phrases failed: %v", err)
		return next, nil
	}
}

// update は保存先を読み、change で書き換えて保存し、スケジューラへ反映する。change が error を返したら何も保存せずにその error を返す。
// 同時に保存されて ErrConflict になったときは、読み直して 1 回だけやり直す (後から保存した内容が有効になる)。
func (u *BotSettingsUsecase) update(ctx context.Context, change func(domain.BotSettings) (domain.BotSettings, error)) (domain.BotSettings, error) {
	for attempt := 0; ; attempt++ {
		cur, ver, err := u.Store.Load(ctx)
		if err != nil {
			return domain.BotSettings{}, err
		}
		next, err := change(cur)
		if err != nil {
			return domain.BotSettings{}, err
		}
		err = u.Store.Save(ctx, next, ver)
		if err == nil {
			if u.Scheduler != nil {
				u.Scheduler.Apply(next)
			}
			return next, nil
		}
		if !errors.Is(err, port.ErrConflict) || attempt > 0 {
			return domain.BotSettings{}, err
		}
	}
}

func (u *BotSettingsUsecase) view(s domain.BotSettings, st domain.LiveState) BotSettingsView {
	return BotSettingsView{
		Enabled:         isBotTarget(s, st) || isBotReserved(s, st),
		Live:            st.Status == domain.StatusActive,
		Reserved:        st.Status == domain.StatusReserved,
		Available:       u.Scheduler != nil,
		IntervalMinutes: scheduleInterval(s),
		Messages:        scheduleMessages(s),
		Templates:       templatesOrDefault(s.Templates),
		Phrases:         phrasesOrEmpty(s.Phrases),
		NoPostReason:    noPostReason(s),
	}
}

// noPostReason は、使う一言が 0 件なら投稿しない理由を返す。それ以外は空を返す。
func noPostReason(s domain.BotSettings) string {
	if countActivePhrases(s.Phrases) == 0 {
		return "使う一言が 0 件なので投稿しません。一言を毎回か今回にしてください"
	}
	return ""
}

// DefaultBotTemplateName は、一度も登録していないときに一覧へ表示するテンプレートの名前。
const DefaultBotTemplateName = "麻雀配信用"

// templatesOrDefault は、一度も登録も削除もしていない (nil) ときは、今までの既定の文言と間隔を
// 「麻雀配信用」として返す。全部削除した後の空の一覧はそのまま返す。
func templatesOrDefault(t []domain.BotTemplate) []domain.BotTemplate {
	if t == nil {
		return []domain.BotTemplate{{
			Name:            DefaultBotTemplateName,
			Messages:        []string{ScheduledMessageA, ScheduledMessageB},
			IntervalMinutes: ScheduledIntervalMinutes,
		}}
	}
	return t
}

// phrasesOrEmpty は、一言が 0 件の記録でも応答の phrases を null でなく空の一覧にする。
// 空の一覧を保存すると記録から項目が消え、読み込みで nil になるため。
func phrasesOrEmpty(ps []domain.BotPhrase) []domain.BotPhrase {
	if ps == nil {
		return []domain.BotPhrase{}
	}
	return ps
}
