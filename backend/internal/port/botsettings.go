package port

import (
	"context"

	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/domain"
)

// BotSettingsStore はオンオフの記録の読み書きを抽象化する。
// Load が返す version を Save に渡し、その後に別の保存があれば ErrConflict を返す。
// 記録が無いときは、オフの設定と version 0 を返す。
type BotSettingsStore interface {
	Load(ctx context.Context) (domain.BotSettings, int64, error)
	Save(ctx context.Context, s domain.BotSettings, version int64) error
}
