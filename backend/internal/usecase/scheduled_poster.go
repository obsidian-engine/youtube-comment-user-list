package usecase

import (
	"context"
	"errors"
	"log"
	"strconv"
	"sync"
	"time"

	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/domain"
	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/port"
)

// 定期投稿の文言と間隔。MVP では画面から変えないので定数で持つ。
const (
	ScheduledMessageA        = "段位戦配信につき、コメント前に概要欄をご一読ください👍"
	ScheduledMessageB        = "裏で先生に見ていただいてるので、打牌に関するアドバイスや批判等は不要です"
	ScheduledIntervalMinutes = 20
)

var scheduleLocation = mustLoadLocation("Asia/Tokyo")

// ScheduledPoster は GET /status のたびに呼ばれ、JST の毎時 00・20・40 分の回が来ていれば文言 A、B の順に 1 件ずつ投稿する。
// Cloud Run は要求が無い間 CPU を止めるので、タイマーでなく画面の定期的な要求を投稿のきっかけにする。
type ScheduledPoster struct {
	Store  port.BotSettingsStore
	Poster *PacedPoster
	Clock  port.Clock

	mu          sync.Mutex
	initialized bool
	lastStatus  domain.Status
	lastVideoID string
	settings    port.BotSettings
	progress    map[string]*slotProgress
}

type slotProgress struct {
	done  time.Time // 投稿を終えた最新の回
	aSlot time.Time // 文言 A を処理した回。B を投稿するのは、この回が今の回と同じときだけ
}

// scheduledPostTimeout は 1 回の OnStatus で保存先と YouTube を呼ぶ時間の上限。
const scheduledPostTimeout = 10 * time.Second

// Apply は画面から保存した設定を反映する。
func (p *ScheduledPoster) Apply(s port.BotSettings) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.settings = s
	if s.Enabled {
		p.ensureProgress(s, time.Time{})
	}
}

func (p *ScheduledPoster) OnStatus(ctx context.Context, st domain.LiveState) {
	p.mu.Lock()
	defer p.mu.Unlock()
	// 画面が前の /status を中断すると要求の ctx も止まる。投稿の途中で止まると文言 A を飛ばすので、要求の中断から切り離す。
	// 上限は mutex を確保した後に作り、前の呼び出しを待った時間を含めない。
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), scheduledPostTimeout)
	defer cancel()
	now := p.Clock.Now()

	if !p.initialized || st.Status != p.lastStatus || st.VideoID != p.lastVideoID {
		if err := p.reload(ctx, st, now); err != nil {
			// 控えの変数を更新しないので、次の呼び出しで読み直す。
			log.Printf("[SCHEDULED_POST] reload settings failed: %v", err)
			p.initialized = false
			return
		}
		p.initialized = true
		p.lastStatus = st.Status
		p.lastVideoID = st.VideoID
	}
	if !isBotTarget(p.settings, st) {
		return
	}
	slot := latestSlot(now, p.settings.EnabledAt)
	if slot.IsZero() {
		return
	}
	prog := p.ensureProgress(p.settings, time.Time{})
	if !slot.After(prog.done) {
		return
	}

	// 別のサーバや自動のオフで保存先が変わっていることがあるので、投稿の直前だけ読み直す。
	latest, _, err := p.Store.Load(ctx)
	if err != nil {
		log.Printf("[SCHEDULED_POST] load settings failed: %v", err)
		return
	}
	if !sameSettings(latest, p.settings) {
		p.settings = latest
		return
	}

	postB := prog.aSlot.Equal(slot)
	text := ScheduledMessageA
	if postB {
		text = ScheduledMessageB
	}
	ok, err := p.Poster.TryPost(ctx, st.LiveChatID, text)
	if !ok {
		return
	}
	if err != nil {
		log.Printf("[SCHEDULED_POST] post to video %s failed: %v", st.VideoID, err)
		if errors.Is(err, context.DeadlineExceeded) {
			// 上限切れは投稿したか分からないが、送れていない可能性が高いので、次の呼び出しで同じ文言を試す。
			return
		}
	}
	// 失敗した投稿をやり直さず、次の文言へ進む。やり直すと 1 分ごとに同じ文言の投稿を試み続けるため。
	if !postB {
		prog.aSlot = slot
		return
	}
	prog.done = slot
	prog.aSlot = time.Time{}
}

// reload は配信の状態が変わったときに保存先を読み、今の配信が対象でなければオフに上書きする。
func (p *ScheduledPoster) reload(ctx context.Context, st domain.LiveState, now time.Time) error {
	s, err := p.disableIfNotTarget(ctx, st)
	if err != nil {
		return err
	}
	p.settings = s
	if s.Enabled {
		// 起動の直後や反映の直後に、過ぎた回の文言をまとめて投稿しないよう、最新の回を投稿済みとみなす。
		p.ensureProgress(s, latestSlot(now, s.EnabledAt))
	}
	return nil
}

// disableIfNotTarget は保存先を読み、今の配信が対象でなければオフに上書きする。
// 別のサーバの保存と重なって ErrConflict になったときは、読み直して 1 回だけやり直す。
func (p *ScheduledPoster) disableIfNotTarget(ctx context.Context, st domain.LiveState) (port.BotSettings, error) {
	var err error
	for range 2 {
		var s port.BotSettings
		var ver int64
		s, ver, err = p.Store.Load(ctx)
		if err != nil {
			return port.BotSettings{}, err
		}
		if !s.Enabled || isBotTarget(s, st) {
			return s, nil
		}
		err = p.Store.Save(ctx, port.BotSettings{}, ver)
		if err == nil {
			return port.BotSettings{}, nil
		}
		if !errors.Is(err, port.ErrConflict) {
			return port.BotSettings{}, err
		}
	}
	return port.BotSettings{}, err
}

// sameSettings は 2 つの設定が同じかを返す。GCS から読み戻した時刻は location を持たないので、時刻は Equal で比べる。
func sameSettings(a, b port.BotSettings) bool {
	return a.Enabled == b.Enabled && a.VideoID == b.VideoID && a.EnabledAt.Equal(b.EnabledAt)
}

// isBotTarget は、保存先がオンで、対象の配信が今の配信中の配信かを返す。画面の表示と投稿の可否はこの 1 つの判定で決める。
func isBotTarget(s port.BotSettings, st domain.LiveState) bool {
	return s.Enabled && st.Status == domain.StatusActive && s.VideoID != "" && s.VideoID == st.VideoID
}

// ensureProgress は (配信, オンにした時刻) の組の記録を返す。記録が無いときは done を初期値にして作る。
func (p *ScheduledPoster) ensureProgress(s port.BotSettings, done time.Time) *slotProgress {
	if p.progress == nil {
		p.progress = map[string]*slotProgress{}
	}
	key := s.VideoID + "|" + strconv.FormatInt(s.EnabledAt.UnixNano(), 10)
	prog, ok := p.progress[key]
	if !ok {
		prog = &slotProgress{done: done}
		p.progress[key] = prog
	}
	return prog
}

// latestSlot は now 以前で最も新しい JST の 00・20・40 分を返す。それが enabledAt 以前なら回は無いので zero を返す。
func latestSlot(now, enabledAt time.Time) time.Time {
	t := now.In(scheduleLocation)
	slot := time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute()/ScheduledIntervalMinutes*ScheduledIntervalMinutes, 0, 0, scheduleLocation)
	if !slot.After(enabledAt) {
		return time.Time{}
	}
	return slot
}
