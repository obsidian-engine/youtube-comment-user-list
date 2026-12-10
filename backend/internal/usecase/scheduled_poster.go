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

// 定期投稿の既定の文言と間隔。画面から保存していないときに使う。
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
	done  time.Time  // 投稿を終えた最新の回
	round *postRound // 投稿の途中の回。無ければ nil
}

// postRound は 1 つの回の途中の状態。最初の文言を投稿するときの文言を固定し、保存の変更を反映しない。
type postRound struct {
	slot     time.Time
	messages []string
	next     int // 次に投稿する文言の位置
}

// scheduleMessages は設定の文言を返す。保存していないときは既定の文言を返す。
func scheduleMessages(s port.BotSettings) []string {
	if len(s.Messages) == 0 {
		return []string{ScheduledMessageA, ScheduledMessageB}
	}
	return s.Messages
}

// scheduleInterval は設定の間隔 (分) を返す。保存していないときは既定の間隔を返す。
func scheduleInterval(s port.BotSettings) int {
	if s.IntervalMinutes == 0 {
		return ScheduledIntervalMinutes
	}
	return s.IntervalMinutes
}

// slotLowerBound は回にできる時刻の下限を返す。オンにした時刻、文言と間隔を保存した時刻、配信が始まった時刻のうち最も遅いもの。
// 予約中にオンにしたときは配信が始まった時刻が最も遅くなり、配信の開始の直後に投稿せず、開始の後の最初の区切りから投稿する。
func slotLowerBound(s port.BotSettings, st domain.LiveState) time.Time {
	lb := s.EnabledAt
	if s.ConfigSavedAt.After(lb) {
		lb = s.ConfigSavedAt
	}
	if st.StartedAt.After(lb) {
		lb = st.StartedAt
	}
	return lb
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
	slot := latestSlot(now, slotLowerBound(p.settings, st), scheduleInterval(p.settings))
	prog := p.ensureProgress(p.settings, time.Time{})
	round := prog.round
	if round != nil && !slot.IsZero() && slot.After(round.slot) {
		// 新しい回が来たので、前の回の未投稿の文言は投稿しない。
		prog.done = round.slot
		prog.round, round = nil, nil
	}
	if round == nil {
		if slot.IsZero() || !slot.After(prog.done) {
			return
		}
	}

	// 別のサーバや自動のオフで保存先が変わっていることがあるので、投稿の直前だけ読み直す。
	latest, _, err := p.Store.Load(ctx)
	if err != nil {
		log.Printf("[SCHEDULED_POST] load settings failed: %v", err)
		return
	}
	if !sameOnOff(latest, p.settings) {
		p.settings = latest
		return
	}
	// 文言と間隔は、別のサーバで保存された内容を新しい回から使うため、最新の内容を採用する。
	p.settings = latest

	if round == nil {
		round = &postRound{slot: slot, messages: append([]string(nil), scheduleMessages(p.settings)...)}
	}
	ok, err := p.Poster.TryPost(ctx, st.LiveChatID, round.messages[round.next])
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
	round.next++
	if round.next >= len(round.messages) {
		prog.done = round.slot
		prog.round = nil
		return
	}
	prog.round = round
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
		p.ensureProgress(s, latestSlot(now, slotLowerBound(s, st), scheduleInterval(s)))
	}
	return nil
}

// disableIfNotTarget は保存先を読み、オンの対象が今の配信でも予約中の配信でもなければオフに上書きする。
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
		if !s.Enabled || isBotTarget(s, st) || isBotReserved(s, st) {
			return s, nil
		}
		off := s.Off()
		err = p.Store.Save(ctx, off, ver)
		if err == nil {
			return off, nil
		}
		if !errors.Is(err, port.ErrConflict) {
			return port.BotSettings{}, err
		}
	}
	return port.BotSettings{}, err
}

// sameOnOff は 2 つの設定のオンオフの項目が同じかを返す。GCS から読み戻した時刻は location を持たないので、時刻は Equal で比べる。
// 文言と間隔は比べない。変わっていても、投稿の途中の回は固定した文言で進み、次の回から新しい内容を使う。
func sameOnOff(a, b port.BotSettings) bool {
	return a.Enabled == b.Enabled && a.VideoID == b.VideoID && a.EnabledAt.Equal(b.EnabledAt)
}

// isBotTarget は、保存先がオンで、対象の配信が今の配信中の配信かを返す。画面の表示と投稿の可否はこの 1 つの判定で決める。
func isBotTarget(s port.BotSettings, st domain.LiveState) bool {
	return s.Enabled && st.Status == domain.StatusActive && s.VideoID != "" && s.VideoID == st.VideoID
}

// isBotReserved は、保存先がオンで、対象の配信が今予約中の配信かを返す。予約中は投稿せず、配信が始まると isBotTarget が真になる。
func isBotReserved(s port.BotSettings, st domain.LiveState) bool {
	return s.Enabled && st.Status == domain.StatusReserved && s.VideoID != "" && s.VideoID == st.VideoID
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

// latestSlot は now 以前で最も新しい、JST の毎時 00 分を起点に intervalMinutes で区切った時刻を返す。
// それが lowerBound 以前なら回は無いので zero を返す。
func latestSlot(now, lowerBound time.Time, intervalMinutes int) time.Time {
	t := now.In(scheduleLocation)
	slot := time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute()/intervalMinutes*intervalMinutes, 0, 0, scheduleLocation)
	if !slot.After(lowerBound) {
		return time.Time{}
	}
	return slot
}
