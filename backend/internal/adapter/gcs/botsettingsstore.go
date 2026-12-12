package gcs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"cloud.google.com/go/storage"
	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/domain"
	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/port"
	"google.golang.org/api/googleapi"
)

const botSettingsObject = "bot-settings.json"

// BotSettingsStore は GCS を使った port.BotSettingsStore 実装。
// version には GCS の object の generation を使い、Save は generation が一致するときだけ上書きする。
type BotSettingsStore struct {
	client *storage.Client
	bucket string
}

func NewBotSettingsStore(client *storage.Client, bucket string) *BotSettingsStore {
	return &BotSettingsStore{client: client, bucket: bucket}
}

func (s *BotSettingsStore) Load(ctx context.Context) (domain.BotSettings, int64, error) {
	rc, err := s.client.Bucket(s.bucket).Object(botSettingsObject).NewReader(ctx)
	if err != nil {
		if errors.Is(err, storage.ErrObjectNotExist) {
			return domain.BotSettings{}, 0, nil
		}
		return domain.BotSettings{}, 0, fmt.Errorf("gcs: open %s: %w", botSettingsObject, err)
	}
	defer func() { _ = rc.Close() }()

	data, err := io.ReadAll(rc)
	if err != nil {
		return domain.BotSettings{}, 0, fmt.Errorf("gcs: read %s: %w", botSettingsObject, err)
	}
	var doc domain.BotSettings
	if err := json.Unmarshal(data, &doc); err != nil {
		return domain.BotSettings{}, 0, fmt.Errorf("gcs: unmarshal %s: %w", botSettingsObject, err)
	}
	return doc, rc.Attrs.Generation, nil
}

func (s *BotSettingsStore) Save(ctx context.Context, doc domain.BotSettings, version int64) error {
	data, err := json.Marshal(&doc)
	if err != nil {
		return fmt.Errorf("gcs: marshal %s: %w", botSettingsObject, err)
	}

	obj := s.client.Bucket(s.bucket).Object(botSettingsObject)
	// version 0 は「まだ記録が無い」と読んだ状態なので、作成のみを許す
	if version == 0 {
		obj = obj.If(storage.Conditions{DoesNotExist: true})
	} else {
		obj = obj.If(storage.Conditions{GenerationMatch: version})
	}

	wc := obj.NewWriter(ctx)
	wc.ContentType = "application/json"
	if _, err := wc.Write(data); err != nil {
		_ = wc.Close()
		return fmt.Errorf("gcs: write %s: %w", botSettingsObject, err)
	}
	if err := wc.Close(); err != nil {
		var gerr *googleapi.Error
		if errors.As(err, &gerr) && gerr.Code == http.StatusPreconditionFailed {
			return port.ErrConflict
		}
		return fmt.Errorf("gcs: close %s writer: %w", botSettingsObject, err)
	}
	return nil
}
