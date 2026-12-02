package usecase

import (
	"context"
	"sync"
	"time"

	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/port"
)

// PostSpacing は bot の投稿どうしの最小の間隔。
// 自動返信と定期投稿が続けて投稿すると、YouTube に連投と判定されるおそれがあるため、共通の間隔をあける。
const PostSpacing = 10 * time.Second

// PacedPoster は port.ChatPoster を包み、前の投稿から Interval たつまで次の投稿をしない。
// 自動返信の待ち行列は PostMessage (待ってから投稿)、定期投稿は TryPost (待たずに諦める) を使う。
type PacedPoster struct {
	poster   port.ChatPoster
	clock    port.Clock
	interval time.Duration
	sleep    func(ctx context.Context, d time.Duration) error

	mu       sync.Mutex
	lastPost time.Time
}

func NewPacedPoster(poster port.ChatPoster, clock port.Clock, interval time.Duration) *PacedPoster {
	return &PacedPoster{poster: poster, clock: clock, interval: interval, sleep: sleepContext}
}

func sleepContext(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// PostMessage は間隔があくまで待ってから投稿する。
// 待つ間は mutex を解放するので、待った後に別の投稿が入っていれば、もう一度待つ。
func (p *PacedPoster) PostMessage(ctx context.Context, liveChatID, text string) error {
	for {
		p.mu.Lock()
		wait := p.remaining()
		if wait <= 0 {
			err := p.post(ctx, liveChatID, text)
			p.mu.Unlock()
			return err
		}
		p.mu.Unlock()
		if err := p.sleep(ctx, wait); err != nil {
			return err
		}
	}
}

// TryPost は間隔が足りなければ投稿せずに false を返す。投稿を試みたときは true と投稿の結果を返す。
func (p *PacedPoster) TryPost(ctx context.Context, liveChatID, text string) (bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.remaining() > 0 {
		return false, nil
	}
	return true, p.post(ctx, liveChatID, text)
}

func (p *PacedPoster) remaining() time.Duration {
	if p.lastPost.IsZero() {
		return 0
	}
	return p.interval - p.clock.Now().Sub(p.lastPost)
}

// post は成功したときだけ直前の投稿時刻を更新する。失敗した投稿のやり直しを間隔で止めないため。
func (p *PacedPoster) post(ctx context.Context, liveChatID, text string) error {
	if err := p.poster.PostMessage(ctx, liveChatID, text); err != nil {
		return err
	}
	p.lastPost = p.clock.Now()
	return nil
}
