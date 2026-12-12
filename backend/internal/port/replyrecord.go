package port

import (
	"context"
	"time"

	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/domain"
)

// ReplyRecordStore は動画ごとの返信の記録の読み書きを抽象化する。
// version の扱いは ReplyTargetStore と同じで、記録が無いときは version 0 を返す。
type ReplyRecordStore interface {
	Load(ctx context.Context, videoID string) (domain.ReplyRecordDoc, int64, error)
	Save(ctx context.Context, videoID string, doc domain.ReplyRecordDoc, version int64) error
	// CountSentSince はすべての動画の記録から、since 以降に YouTube へ送った投稿の件数を返す。
	CountSentSince(ctx context.Context, since time.Time) (int, error)
}
