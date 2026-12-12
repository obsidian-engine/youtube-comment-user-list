package usecase

import (
	"context"
	"errors"
	"log"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/domain"
	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/port"
)

// 定期投稿の既定の文言と間隔。移行の前の記録に文言と間隔を保存していないときに、移行の元と、取得の応答の文言と間隔に使う。
const (
	ScheduledMessageA        = "段位戦配信につき、コメント前に概要欄をご一読ください👍"
	ScheduledMessageB        = "裏で先生に見ていただいてるので、打牌に関するアドバイスや批判等は不要です"
	ScheduledIntervalMinutes = 20
)

var scheduleLocation = mustLoadLocation("Asia/Tokyo")

// ScheduledPoster は GET /status のたびに呼ばれ、回が来ていれば、その回の一言を一覧の並び順に 1 件ずつ投稿する。
// 回は、投稿に使う一言ごとに JST の 0 時から間隔で区切った時刻のうち、今の時刻以前で最も遅い時刻。
// Cloud Run は要求が無い間 CPU を止めるので、タイマーでなく画面の定期的な要求を投稿のきっかけにする。
type ScheduledPoster struct {
	Store  port.BotSettingsStore
	Poster *PacedPoster
	Clock  port.Clock

	mu          sync.Mutex
	initialized bool
	lastStatus  domain.Status
	lastVideoID string
	settings    domain.BotSettings
	progress    map[string]*slotProgress
	checkedAt   time.Time // 回の判定のために保存先を最後に読み直した 10 分の区切り
}

type slotProgress struct {
	done  time.Time  // 投稿を終えた最新の回
	round *postRound // 投稿の途中の回。無ければ nil
}

// postRound は 1 つの回の途中の状態。回の最初の投稿で投稿する一言の文を固定し、保存の変更を反映しない。
type postRound struct {
	slot     time.Time
	messages []string
	next     int // 次に投稿する一言の位置
}

// scheduleMessages は設定の文言を返す。保存していないときは既定の文言を返す。
func scheduleMessages(s domain.BotSettings) []string {
	if len(s.Messages) == 0 {
		return []string{ScheduledMessageA, ScheduledMessageB}
	}
	return s.Messages
}

// scheduleInterval は設定の間隔 (分) を返す。保存していないときは既定の間隔を返す。
func scheduleInterval(s domain.BotSettings) int {
	if s.IntervalMinutes == 0 {
		return ScheduledIntervalMinutes
	}
	return s.IntervalMinutes
}

// settingsCheckMinutes は、回の判定のために保存先を読み直す区切り (分)。一言に指定できる間隔の区切りは、どれもこの区切りに当たる。
const settingsCheckMinutes = 10

// isPostingPhrase は、一言を今の配信の投稿に使うかを返す。今回の一言は、今の配信に紐付けたときだけ使う。
func isPostingPhrase(s domain.BotSettings, ph domain.BotPhrase, st domain.LiveState) bool {
	switch ph.Usage {
	case domain.PhraseUsageAlways:
		return true
	case domain.PhraseUsageOnce:
		return s.OnceVideoID != "" && s.OnceVideoID == st.VideoID
	}
	return false
}

// latestRound は、now 以前で最も新しい回の時刻と、その回に投稿する一言の文を返す。回が無ければ zero と nil を返す。
// 回は、投稿に使う一言ごとの最新の区切りのうち最も遅い時刻で、文はその時刻が区切りに当たる一言を一覧の並び順に並べる。
// 一言ごとの区切りは、オンにした時刻・配信が始まった時刻・その一言を変えた時刻のうち最も遅い時刻より後だけを使う。
// 予約中にオンにしたときは、配信の開始の直後に投稿せず、開始の後の最初の区切りから投稿する。
func latestRound(s domain.BotSettings, st domain.LiveState, now time.Time) (time.Time, []string) {
	s = migratePhrases(s)
	base := s.EnabledAt
	if st.StartedAt.After(base) {
		base = st.StartedAt
	}
	var slot time.Time
	var texts []string
	for _, ph := range s.Phrases {
		// 間隔は入口と移行で検証するが、保存先を直接書き換えた記録で 0 による割り算を起こさないよう、受け付けない間隔の一言は使わない。
		if !isPostingPhrase(s, ph, st) || !slices.Contains(allowedPhraseIntervalMinutes, ph.IntervalMinutes) {
			continue
		}
		lowerBound := base
		if ph.ChangedAt.After(lowerBound) {
			lowerBound = ph.ChangedAt
		}
		t := latestSlot(now, lowerBound, ph.IntervalMinutes)
		switch {
		case t.IsZero() || t.Before(slot):
		case t.After(slot):
			slot, texts = t, []string{ph.Text}
		default:
			texts = append(texts, ph.Text)
		}
	}
	return slot, texts
}

// scheduledPostTimeout は 1 回の OnStatus で保存先と YouTube を呼ぶ時間の上限。
const scheduledPostTimeout = 10 * time.Second

// Apply は画面から保存した設定を反映する。
func (p *ScheduledPoster) Apply(s domain.BotSettings) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.settings = s
	// サーバの起動の直後と、紐付けか自動のオフの保存に失敗した後は、次の /status で最新の回を投稿済みにしてから進み具合を作る。
	// ここで先に作ると、投稿済みの印の無い進み具合が残り、過ぎた回を投稿するので、作らない。
	if s.Enabled && p.initialized {
		p.ensureProgress(s, time.Time{})
	}
}

func (p *ScheduledPoster) OnStatus(ctx context.Context, st domain.LiveState) {
	p.mu.Lock()
	defer p.mu.Unlock()
	// 画面が前の /status を中断すると要求の ctx も止まる。投稿の途中で止まると、その一言を投稿せずに次の一言へ進むので、要求の中断から切り離す。
	// 上限は mutex を確保した後に作り、前の呼び出しを待った時間を含めない。
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), scheduledPostTimeout)
	defer cancel()
	now := p.Clock.Now()

	if !p.initialized || st.Status != p.lastStatus || st.VideoID != p.lastVideoID {
		saved, err := p.reload(ctx, st, now)
		if err != nil {
			// 控えの変数を更新しないので、次の呼び出しで読み直す。
			log.Printf("[SCHEDULED_POST] reload settings failed: %v", err)
			p.initialized = false
			return
		}
		// 紐付けや自動のオフの保存に失敗したときは、次の呼び出しで読み直して保存をやり直す。
		p.initialized = saved
		p.lastStatus = st.Status
		p.lastVideoID = st.VideoID
	}
	if !isBotTarget(p.settings, st) {
		return
	}
	// 別のサーバで一言を変えると控えが古くなり、控えで使う一言が 0 件なら回が求まらず投稿を再開しない。10 分の区切りごとに読み直す。
	if tick := latestSlot(now, time.Time{}, settingsCheckMinutes); tick.After(p.checkedAt) {
		s, err := p.loadSynced(ctx, st)
		if err != nil {
			log.Printf("[SCHEDULED_POST] load settings failed: %v", err)
			return
		}
		p.settings, p.checkedAt = s, tick
		if !isBotTarget(s, st) {
			return
		}
	}
	slot, _ := latestRound(p.settings, st, now)
	prog := p.ensureProgress(p.settings, time.Time{})
	round := prog.round
	if round != nil && !slot.IsZero() && slot.After(round.slot) {
		// 新しい回が来たので、前の回の未投稿の一言は投稿しない。
		prog.done = round.slot
		prog.round, round = nil, nil
	}
	if round == nil {
		if slot.IsZero() || !slot.After(prog.done) {
			return
		}
	}

	// 別のサーバや自動のオフで保存先が変わっていることがあるので、投稿の直前にも読み直す。
	latest, err := p.loadSynced(ctx, st)
	if err != nil {
		log.Printf("[SCHEDULED_POST] load settings failed: %v", err)
		return
	}
	if !sameOnOff(latest, p.settings) {
		p.settings = latest
		return
	}
	// 一言は、別のサーバで保存された内容を新しい回から使うため、最新の内容を採用する。
	p.settings = latest

	if round == nil {
		// 読み直す前の控えで回と文を決めると、別のサーバで使わないにした一言や変える前の文を投稿することがあるので、読み直した記録で決め直す。
		slot, texts := latestRound(latest, st, now)
		if slot.IsZero() || !slot.After(prog.done) || len(texts) == 0 {
			return
		}
		round = &postRound{slot: slot, messages: texts}
	}
	ok, err := p.Poster.TryPost(ctx, st.LiveChatID, round.messages[round.next])
	if !ok {
		return
	}
	if err != nil {
		log.Printf("[SCHEDULED_POST] post to video %s failed: %v", st.VideoID, err)
		if errors.Is(err, context.DeadlineExceeded) {
			// 上限切れは投稿したか分からないが、送れていない可能性が高いので、次の呼び出しで同じ一言を試す。
			return
		}
	}
	// 失敗した投稿をやり直さず、次の一言へ進む。やり直すと 1 分ごとに同じ一言の投稿を試み続けるため。
	round.next++
	if round.next >= len(round.messages) {
		prog.done = round.slot
		prog.round = nil
		return
	}
	prog.round = round
}

// reload は配信の状態が変わったときに保存先を読み、今の配信に合わせた記録を控えにする。
// 記録を保存し直す必要があって保存に失敗したときは、saved を false で返す。
func (p *ScheduledPoster) reload(ctx context.Context, st domain.LiveState, now time.Time) (saved bool, err error) {
	s, saved, err := p.syncWithLive(ctx, st)
	if err != nil {
		return false, err
	}
	p.settings = s
	p.checkedAt = latestSlot(now, time.Time{}, settingsCheckMinutes)
	if s.Enabled {
		// 起動の直後や反映の直後に、過ぎた回の一言をまとめて投稿しないよう、最新の回を投稿済みとみなす。
		slot, _ := latestRound(s, st, now)
		p.ensureProgress(s, slot)
	}
	return saved, nil
}

// syncWithLive は保存先を読み、今の配信に合わせた記録を返す。今回の一言の紐付けと解除、自動のオフが必要なら保存する。
// 別のサーバの保存と重なって ErrConflict になったときは、読み直して 1 回だけやり直す。
// 保存に失敗しても、合わせた記録と saved=false を返す。前の配信の今回の一言を、保存の成否と関係なく投稿しないため。
func (p *ScheduledPoster) syncWithLive(ctx context.Context, st domain.LiveState) (s domain.BotSettings, saved bool, err error) {
	for range 2 {
		var raw, next domain.BotSettings
		var ver int64
		var changed bool
		raw, ver, err = p.Store.Load(ctx)
		if err != nil {
			return domain.BotSettings{}, false, err
		}
		s, next, changed = syncForPoster(raw, st)
		if !changed {
			return s, true, nil
		}
		err = p.Store.Save(ctx, next, ver)
		if err == nil {
			return s, true, nil
		}
		if !errors.Is(err, port.ErrConflict) {
			break
		}
	}
	log.Printf("[SCHEDULED_POST] save settings failed: %v", err)
	return s, false, nil
}

// loadSynced は保存先を読み、今の配信に合わせた記録を返す。保存はしない。
func (p *ScheduledPoster) loadSynced(ctx context.Context, st domain.LiveState) (domain.BotSettings, error) {
	raw, _, err := p.Store.Load(ctx)
	if err != nil {
		return domain.BotSettings{}, err
	}
	s, _, _ := syncForPoster(raw, st)
	return s, nil
}

// syncForPoster は、読んだ記録 raw から、投稿に使う記録 s と、保存し直す記録 next と、保存し直す必要があるかを返す。
// オンの対象が今の配信でも予約中の配信でもなければ、s と next をオフにする。
func syncForPoster(raw domain.BotSettings, st domain.LiveState) (s, next domain.BotSettings, changed bool) {
	s, changed = syncOncePhrases(migratePhrases(raw), st)
	next = s
	if !raw.PhrasesMigrated {
		// 移行は設定の取得と一言の操作で保存する。投稿の処理は、移行の前の記録にオフだけを反映して保存する。
		next, changed = raw, false
	}
	if s.Enabled && !isBotTarget(s, st) && !isBotReserved(s, st) {
		s, next, changed = s.Off(), next.Off(), true
	}
	return s, next, changed
}

// sameOnOff は 2 つの設定のオンオフの項目が同じかを返す。GCS から読み戻した時刻は location を持たないので、時刻は Equal で比べる。
// 一言は比べない。変わっていても、投稿の途中の回は固定した文で進み、次の回から新しい内容を使う。
func sameOnOff(a, b domain.BotSettings) bool {
	return a.Enabled == b.Enabled && a.VideoID == b.VideoID && a.EnabledAt.Equal(b.EnabledAt)
}

// isBotTarget は、保存先がオンで、対象の配信が今の配信中の配信かを返す。投稿の可否はこの判定で決める。
func isBotTarget(s domain.BotSettings, st domain.LiveState) bool {
	return s.Enabled && st.Status == domain.StatusActive && s.VideoID != "" && s.VideoID == st.VideoID
}

// isBotReserved は、保存先がオンで、対象の配信が今予約中の配信かを返す。予約中は投稿せず、配信が始まると isBotTarget が真になる。
func isBotReserved(s domain.BotSettings, st domain.LiveState) bool {
	return s.Enabled && st.Status == domain.StatusReserved && s.VideoID != "" && s.VideoID == st.VideoID
}

// ensureProgress は (配信, オンにした時刻) の組の記録を返す。記録が無いときは done を初期値にして作る。
func (p *ScheduledPoster) ensureProgress(s domain.BotSettings, done time.Time) *slotProgress {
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

// latestSlot は now 以前で最も新しい、JST の 0 時を起点に intervalMinutes で区切った時刻を返す。
// それが lowerBound 以前なら回は無いので zero を返す。
func latestSlot(now, lowerBound time.Time, intervalMinutes int) time.Time {
	t := now.In(scheduleLocation)
	// 毎時 00 分を起点にすると、1 時間を割り切らない 90 分と 120 分の間隔も 1 時間ごとの区切りになるので、0 時を起点にする。
	day := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, scheduleLocation)
	minutes := int(t.Sub(day) / time.Minute)
	slot := day.Add(time.Duration(minutes/intervalMinutes*intervalMinutes) * time.Minute)
	if !slot.After(lowerBound) {
		return time.Time{}
	}
	return slot
}
