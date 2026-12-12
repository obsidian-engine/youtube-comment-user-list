package memory

import (
	"context"
	"sync"

	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/domain"
	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/port"
)

// BotSettingsStore はメモリだけに保存する port.BotSettingsStore 実装。
// GCS_BUCKET が未設定の環境 (ローカル開発) と test で使う。
type BotSettingsStore struct {
	mu       sync.Mutex
	settings domain.BotSettings
	version  int64
}

func NewBotSettingsStore() *BotSettingsStore {
	return &BotSettingsStore{}
}

func (s *BotSettingsStore) Load(_ context.Context) (domain.BotSettings, int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.settings, s.version, nil
}

func (s *BotSettingsStore) Save(_ context.Context, settings domain.BotSettings, version int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if version != s.version {
		return port.ErrConflict
	}
	s.settings = settings
	s.version++
	return nil
}
