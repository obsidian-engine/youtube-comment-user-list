package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/adapter/memory"
	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/adapter/system"
	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/domain"
	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/port"
	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/usecase"
)

// liveNowYouTube はアップロード一覧の ID を "PL-" + チャンネル ID にし、uploadsErr があれば全員のアップロード一覧の取得を失敗させる代役。
type liveNowYouTube struct {
	uploads    map[string][]string
	videos     map[string]port.UploadedVideo
	uploadsErr error
}

func (f *liveNowYouTube) GetUploadsPlaylistIDs(_ context.Context, channelIDs []string) (map[string]string, error) {
	result := map[string]string{}
	for _, id := range channelIDs {
		result[id] = "PL-" + id
	}
	return result, nil
}

func (f *liveNowYouTube) ListUploadVideoIDs(_ context.Context, playlistID string, _ int64) ([]string, error) {
	if f.uploadsErr != nil {
		return nil, f.uploadsErr
	}
	return f.uploads[playlistID[len("PL-"):]], nil
}

func (f *liveNowYouTube) GetUploadedVideos(_ context.Context, videoIDs []string) ([]port.UploadedVideo, error) {
	var result []port.UploadedVideo
	for _, id := range videoIDs {
		if v, ok := f.videos[id]; ok {
			result = append(result, v)
		}
	}
	return result, nil
}

// loadFailingStore はフラグの一覧の読み込みだけを失敗させる代役。
type loadFailingStore struct{ port.ReplyTargetStore }

func (s *loadFailingStore) Load(context.Context) (domain.ReplyTargetDoc, int64, error) {
	return domain.ReplyTargetDoc{}, 0, errors.New("gcs unavailable")
}

func newLiveNowRouter(t *testing.T, yt *liveNowYouTube, channelIDs ...string) http.Handler {
	t.Helper()
	store := memory.NewReplyTargetStore()
	doc := domain.ReplyTargetDoc{}
	for _, id := range channelIDs {
		doc.Targets = append(doc.Targets, domain.ReplyTarget{ChannelID: id})
	}
	if err := store.Save(context.Background(), doc, 0); err != nil {
		t.Fatal(err)
	}
	h := &Handlers{LiveNow: &usecase.LiveNow{Targets: store, YouTube: yt, Clock: system.NewSystemClock()}}
	return NewRouter(h, "http://localhost:5173", "")
}

func getLiveNow(router http.Handler) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/live-now", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestLiveNow_ReturnsStreams(t *testing.T) {
	start := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	viewers := uint64(42)
	yt := &liveNowYouTube{
		uploads: map[string][]string{"UCa": {"v1"}, "UCb": {"v2"}},
		videos: map[string]port.UploadedVideo{
			"v1": {VideoID: "v1", ChannelTitle: "A", Title: "配信 1", ActualStartTime: start, ConcurrentViewers: &viewers},
			"v2": {VideoID: "v2", ChannelTitle: "B", Title: "配信 2", ActualStartTime: start},
		},
	}
	rec := getLiveNow(newLiveNowRouter(t, yt, "UCa", "UCb"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}

	var body struct {
		Streams          []map[string]any `json:"streams"`
		UnconfirmedCount *int             `json:"unconfirmedCount"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.UnconfirmedCount == nil || *body.UnconfirmedCount != 0 {
		t.Fatalf("unconfirmedCount = %v", body.UnconfirmedCount)
	}
	if len(body.Streams) != 2 {
		t.Fatalf("streams = %v", body.Streams)
	}
	want := map[string]any{
		"channelId":         "UCa",
		"channelName":       "A",
		"title":             "配信 1",
		"url":               "https://www.youtube.com/watch?v=v1",
		"startedAt":         "2026-12-06T10:00:00Z",
		"concurrentViewers": float64(42),
	}
	for k, v := range want {
		if body.Streams[0][k] != v {
			t.Errorf("streams[0].%s = %v, want %v", k, body.Streams[0][k], v)
		}
	}
	if _, ok := body.Streams[1]["concurrentViewers"]; ok {
		t.Errorf("人数が値なしの配信に concurrentViewers がある: %v", body.Streams[1])
	}
}

func TestLiveNow_QuotaExceededReturns429(t *testing.T) {
	yt := &liveNowYouTube{uploadsErr: &domain.APIError{Code: domain.ErrCodeQuotaExceeded, Message: "quota"}}
	rec := getLiveNow(newLiveNowRouter(t, yt, "UCa"))
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Code != string(domain.ErrCodeQuotaExceeded) {
		t.Fatalf("code = %q", body.Code)
	}
}

func TestLiveNow_NoChannelCheckedReturns502(t *testing.T) {
	yt := &liveNowYouTube{uploadsErr: errors.New("network error")}
	rec := getLiveNow(newLiveNowRouter(t, yt, "UCa"))
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
}

func TestLiveNow_TargetsLoadFailureReturns500(t *testing.T) {
	store := &loadFailingStore{ReplyTargetStore: memory.NewReplyTargetStore()}
	h := &Handlers{LiveNow: &usecase.LiveNow{Targets: store, YouTube: &liveNowYouTube{}, Clock: system.NewSystemClock()}}
	rec := getLiveNow(NewRouter(h, "http://localhost:5173", ""))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
}
