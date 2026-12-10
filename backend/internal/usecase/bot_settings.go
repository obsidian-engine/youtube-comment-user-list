package usecase

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/domain"
	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/port"
)

// BotSettingsView は画面に返す定期投稿の設定。
type BotSettingsView struct {
	Enabled         bool               `json:"enabled"`
	Live            bool               `json:"live"`
	Reserved        bool               `json:"reserved"`  // 配信の予約中か。予約中もオンにでき、配信が始まると投稿を始める
	Available       bool               `json:"available"` // bot アカウントが設定され、投稿できるか
	IntervalMinutes int                `json:"intervalMinutes"`
	Messages        []string           `json:"messages"`
	Templates       []port.BotTemplate `json:"templates"`
}

// 保存できる文言の件数・1 件の文字数・間隔の範囲。
const (
	MaxScheduledMessages     = 5
	MaxScheduledMessageRunes = 200
	MaxBotTemplates          = 20
	MaxBotTemplateNameRunes  = 30
)

var allowedIntervalMinutes = []int{10, 15, 20, 30, 60}

// BotSettingsUsecase は定期投稿のオンオフを読み書きする。
type BotSettingsUsecase struct {
	Store     port.BotSettingsStore
	State     port.StateRepo
	Clock     port.Clock
	Scheduler *ScheduledPoster
}

// Get は、保存先がオンで、対象の配信が今の配信中か予約中の配信のときだけオンを返す。
func (u *BotSettingsUsecase) Get(ctx context.Context) (BotSettingsView, error) {
	st, err := u.State.Get(ctx)
	if err != nil {
		return BotSettingsView{}, err
	}
	s, _, err := u.Store.Load(ctx)
	if err != nil {
		return BotSettingsView{}, err
	}
	return u.view(s, st), nil
}

// Set はオンオフを保存する。配信中でも予約中でもないときにオンにしようとしたら conflict を返し、何も保存しない。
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
	next, err := u.update(ctx, func(cur port.BotSettings) port.BotSettings {
		if !enabled {
			return cur.Off()
		}
		cur.Enabled, cur.VideoID, cur.EnabledAt = true, st.VideoID, u.Clock.Now()
		return cur
	})
	if err != nil {
		return BotSettingsView{}, err
	}
	return u.view(next, st), nil
}

// SaveConfig は定期投稿の文言と間隔を保存する。オンオフは変えない。条件に合わないときは何も保存せず invalid_argument を返す。
func (u *BotSettingsUsecase) SaveConfig(ctx context.Context, messages []string, intervalMinutes int) (BotSettingsView, error) {
	cleaned, err := validateScheduleConfig(messages, intervalMinutes)
	if err != nil {
		return BotSettingsView{}, err
	}
	st, err := u.State.Get(ctx)
	if err != nil {
		return BotSettingsView{}, err
	}
	next, err := u.update(ctx, func(cur port.BotSettings) port.BotSettings {
		cur.Messages, cur.IntervalMinutes, cur.ConfigSavedAt = cleaned, intervalMinutes, u.Clock.Now()
		return cur
	})
	if err != nil {
		return BotSettingsView{}, err
	}
	return u.view(next, st), nil
}

// SaveTemplate はテンプレートを 1 件登録する。同じ名前があれば上書きする。オンオフと今の文言・間隔は変えない。
// 保存先の最新の一覧に対して追加するので、別のタブで登録した分を消さない。
// 条件に合わないときは何も保存せず invalid_argument を返す。
func (u *BotSettingsUsecase) SaveTemplate(ctx context.Context, t port.BotTemplate) (BotSettingsView, error) {
	cleaned, err := validateTemplate(t)
	if err != nil {
		return BotSettingsView{}, err
	}
	return u.changeTemplates(ctx, func(cur []port.BotTemplate) ([]port.BotTemplate, error) {
		if i := slices.IndexFunc(cur, func(x port.BotTemplate) bool { return x.Name == cleaned.Name }); i >= 0 {
			next := slices.Clone(cur)
			next[i] = cleaned
			return next, nil
		}
		if len(cur) >= MaxBotTemplates {
			return nil, &domain.APIError{Code: domain.ErrCodeInvalidArgument, Message: fmt.Sprintf("テンプレートは %d 件までです。不要なテンプレートを削除してください", MaxBotTemplates)}
		}
		return append(slices.Clone(cur), cleaned), nil
	})
}

// DeleteTemplate は名前が一致するテンプレートを削除する。無いときは何もせず今の設定を返す。
func (u *BotSettingsUsecase) DeleteTemplate(ctx context.Context, name string) (BotSettingsView, error) {
	name = strings.TrimSpace(name)
	return u.changeTemplates(ctx, func(cur []port.BotTemplate) ([]port.BotTemplate, error) {
		return slices.DeleteFunc(slices.Clone(cur), func(x port.BotTemplate) bool { return x.Name == name }), nil
	})
}

func (u *BotSettingsUsecase) changeTemplates(ctx context.Context, change func([]port.BotTemplate) ([]port.BotTemplate, error)) (BotSettingsView, error) {
	st, err := u.State.Get(ctx)
	if err != nil {
		return BotSettingsView{}, err
	}
	next, err := u.updateE(ctx, func(cur port.BotSettings) (port.BotSettings, error) {
		t, err := change(templatesOrDefault(cur.Templates))
		if err != nil {
			return port.BotSettings{}, err
		}
		cur.Templates = t
		return cur, nil
	})
	if err != nil {
		return BotSettingsView{}, err
	}
	return u.view(next, st), nil
}

func validateTemplate(t port.BotTemplate) (port.BotTemplate, error) {
	invalid := func(msg string) error {
		return &domain.APIError{Code: domain.ErrCodeInvalidArgument, Message: msg}
	}
	name := strings.TrimSpace(t.Name)
	if name == "" {
		return port.BotTemplate{}, invalid("テンプレートの名前が空です")
	}
	if utf8.RuneCountInString(name) > MaxBotTemplateNameRunes {
		return port.BotTemplate{}, invalid(fmt.Sprintf("テンプレートの名前は %d 文字以内にしてください", MaxBotTemplateNameRunes))
	}
	msgs, err := validateScheduleConfig(t.Messages, t.IntervalMinutes)
	if err != nil {
		return port.BotTemplate{}, err
	}
	return port.BotTemplate{Name: name, Messages: msgs, IntervalMinutes: t.IntervalMinutes}, nil
}

func validateScheduleConfig(messages []string, intervalMinutes int) ([]string, error) {
	invalid := func(msg string) error {
		return &domain.APIError{Code: domain.ErrCodeInvalidArgument, Message: msg}
	}
	if len(messages) < 1 || len(messages) > MaxScheduledMessages {
		return nil, invalid("文言は 1〜5 件にしてください")
	}
	cleaned := make([]string, 0, len(messages))
	for i, m := range messages {
		m = strings.TrimSpace(m)
		if m == "" {
			return nil, invalid(fmt.Sprintf("%d 件目の文言が空です", i+1))
		}
		if utf8.RuneCountInString(m) > MaxScheduledMessageRunes {
			return nil, invalid(fmt.Sprintf("%d 件目の文言は %d 文字以内にしてください", i+1, MaxScheduledMessageRunes))
		}
		cleaned = append(cleaned, m)
	}
	if !slices.Contains(allowedIntervalMinutes, intervalMinutes) {
		return nil, invalid("間隔は 10・15・20・30・60 分のどれかにしてください")
	}
	return cleaned, nil
}

// update は保存先を読み、change で書き換えて保存し、スケジューラへ反映する。
// 同時に保存されて ErrConflict になったときは、読み直して 1 回だけやり直す (後から保存した内容が有効になる)。
func (u *BotSettingsUsecase) update(ctx context.Context, change func(port.BotSettings) port.BotSettings) (port.BotSettings, error) {
	return u.updateE(ctx, func(cur port.BotSettings) (port.BotSettings, error) { return change(cur), nil })
}

// updateE は update と同じで、change が error を返したら何も保存せずにその error を返す。
func (u *BotSettingsUsecase) updateE(ctx context.Context, change func(port.BotSettings) (port.BotSettings, error)) (port.BotSettings, error) {
	for attempt := 0; ; attempt++ {
		cur, ver, err := u.Store.Load(ctx)
		if err != nil {
			return port.BotSettings{}, err
		}
		next, err := change(cur)
		if err != nil {
			return port.BotSettings{}, err
		}
		err = u.Store.Save(ctx, next, ver)
		if err == nil {
			if u.Scheduler != nil {
				u.Scheduler.Apply(next)
			}
			return next, nil
		}
		if !errors.Is(err, port.ErrConflict) || attempt > 0 {
			return port.BotSettings{}, err
		}
	}
}

func (u *BotSettingsUsecase) view(s port.BotSettings, st domain.LiveState) BotSettingsView {
	return BotSettingsView{
		Enabled:         isBotTarget(s, st) || isBotReserved(s, st),
		Live:            st.Status == domain.StatusActive,
		Reserved:        st.Status == domain.StatusReserved,
		Available:       u.Scheduler != nil,
		IntervalMinutes: scheduleInterval(s),
		Messages:        scheduleMessages(s),
		Templates:       templatesOrDefault(s.Templates),
	}
}

// DefaultBotTemplateName は、一度も登録していないときに一覧へ表示するテンプレートの名前。
const DefaultBotTemplateName = "麻雀配信用"

// templatesOrDefault は、一度も登録も削除もしていない (nil) ときは、今までの既定の文言と間隔を
// 「麻雀配信用」として返す。全部削除した後の空の一覧はそのまま返す。
func templatesOrDefault(t []port.BotTemplate) []port.BotTemplate {
	if t == nil {
		return []port.BotTemplate{{
			Name:            DefaultBotTemplateName,
			Messages:        []string{ScheduledMessageA, ScheduledMessageB},
			IntervalMinutes: ScheduledIntervalMinutes,
		}}
	}
	return t
}
