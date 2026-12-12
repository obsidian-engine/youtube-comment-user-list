package port

import (
	"context"
	"errors"

	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/domain"
)

// ErrConflict は、読んだ後に別の書き込みで記録が変わっていたため保存を拒否したことを表す。
var ErrConflict = errors.New("conflict")

// ReplyTargetStore はフラグの記録の読み書きを抽象化する。
// Load が返す version を Save に渡し、その後に別の保存があれば ErrConflict を返す。
// 記録が無いときは、対象が 0 件の doc と version 0 を返す。
type ReplyTargetStore interface {
	Load(ctx context.Context) (domain.ReplyTargetDoc, int64, error)
	Save(ctx context.Context, doc domain.ReplyTargetDoc, version int64) error
}
