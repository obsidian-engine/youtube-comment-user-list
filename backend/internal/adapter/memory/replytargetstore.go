package memory

import (
	"context"
	"sync"

	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/domain"
	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/port"
)

// ReplyTargetStore はメモリだけに保存する port.ReplyTargetStore 実装。
// GCS_BUCKET が未設定の環境 (ローカル開発) と test で使う。
type ReplyTargetStore struct {
	mu      sync.Mutex
	doc     domain.ReplyTargetDoc
	version int64
}

func NewReplyTargetStore() *ReplyTargetStore {
	return &ReplyTargetStore{}
}

func (s *ReplyTargetStore) Load(_ context.Context) (domain.ReplyTargetDoc, int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return copyDoc(s.doc), s.version, nil
}

func (s *ReplyTargetStore) Save(_ context.Context, doc domain.ReplyTargetDoc, version int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if version != s.version {
		return port.ErrConflict
	}
	s.doc = copyDoc(doc)
	s.version++
	return nil
}

func copyDoc(doc domain.ReplyTargetDoc) domain.ReplyTargetDoc {
	targets := make([]domain.ReplyTarget, len(doc.Targets))
	copy(targets, doc.Targets)
	return domain.ReplyTargetDoc{Targets: targets}
}
