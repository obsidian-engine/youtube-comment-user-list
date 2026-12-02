package usecase

import (
	"context"
	"errors"

	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/domain"
	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/port"
)

// BotSettingsView は画面に返す定期投稿の設定。
type BotSettingsView struct {
	Enabled         bool     `json:"enabled"`
	Live            bool     `json:"live"`
	Available       bool     `json:"available"` // bot アカウントが設定され、投稿できるか
	IntervalMinutes int      `json:"intervalMinutes"`
	Messages        []string `json:"messages"`
}

// BotSettingsUsecase は定期投稿のオンオフを読み書きする。
type BotSettingsUsecase struct {
	Store     port.BotSettingsStore
	State     port.StateRepo
	Clock     port.Clock
	Scheduler *ScheduledPoster
}

// Get は、保存先がオンで、対象の配信が今の配信中の配信のときだけオンを返す。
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

// Set はオンオフを保存する。配信中でないときにオンにしようとしたら conflict を返し、何も保存しない。
func (u *BotSettingsUsecase) Set(ctx context.Context, enabled bool) (BotSettingsView, error) {
	st, err := u.State.Get(ctx)
	if err != nil {
		return BotSettingsView{}, err
	}
	next := port.BotSettings{}
	if enabled {
		if u.Scheduler == nil {
			return BotSettingsView{}, &domain.APIError{Code: domain.ErrCodeConflict, Message: "bot アカウントが設定されていないので、定期投稿をオンにできません"}
		}
		if st.Status != domain.StatusActive {
			return BotSettingsView{}, &domain.APIError{Code: domain.ErrCodeConflict, Message: "定期投稿は配信中だけオンにできます"}
		}
		next = port.BotSettings{Enabled: true, VideoID: st.VideoID, EnabledAt: u.Clock.Now()}
	}
	// 自動のオフと同時に保存したときは、読み直して 1 回だけやり直す。
	for attempt := 0; ; attempt++ {
		_, ver, err := u.Store.Load(ctx)
		if err != nil {
			return BotSettingsView{}, err
		}
		err = u.Store.Save(ctx, next, ver)
		if err == nil {
			break
		}
		if !errors.Is(err, port.ErrConflict) || attempt > 0 {
			return BotSettingsView{}, err
		}
	}
	if u.Scheduler != nil {
		u.Scheduler.Apply(next)
	}
	return u.view(next, st), nil
}

func (u *BotSettingsUsecase) view(s port.BotSettings, st domain.LiveState) BotSettingsView {
	return BotSettingsView{
		Enabled:         isBotTarget(s, st),
		Live:            st.Status == domain.StatusActive,
		Available:       u.Scheduler != nil,
		IntervalMinutes: ScheduledIntervalMinutes,
		Messages:        []string{ScheduledMessageA, ScheduledMessageB},
	}
}
