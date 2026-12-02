package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/adapter/memory"
	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/domain"
	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/port"
	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/usecase"
)

func newBotSettingsRouter(t *testing.T, st domain.LiveState) (http.Handler, *memory.BotSettingsStore) {
	t.Helper()
	state := memory.NewStateRepo()
	if err := state.Set(context.Background(), st); err != nil {
		t.Fatal(err)
	}
	store := memory.NewBotSettingsStore()
	uc := &usecase.BotSettingsUsecase{Store: store, State: state, Clock: &fakeClockForURL{}, Scheduler: &usecase.ScheduledPoster{Store: store}}
	h := &Handlers{BotSettings: uc}
	return NewRouter(h, "http://localhost:5173", ""), store
}

func putBotSettings(router http.Handler, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPut, "/bot-settings", bytes.NewReader([]byte(body)))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestBotSettings_PutWhileLiveTurnsOn(t *testing.T) {
	router, _ := newBotSettingsRouter(t, domain.LiveState{Status: domain.StatusActive, VideoID: "v1"})
	if rec := putBotSettings(router, `{"enabled":true}`); rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	get := httptest.NewRecorder()
	router.ServeHTTP(get, httptest.NewRequest(http.MethodGet, "/bot-settings", nil))
	var out usecase.BotSettingsView
	if err := json.Unmarshal(get.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if !out.Enabled || !out.Live || out.IntervalMinutes != usecase.ScheduledIntervalMinutes {
		t.Errorf("GET = %+v", out)
	}
}

func TestBotSettings_PutOnWhileNotLiveReturns409(t *testing.T) {
	router, store := newBotSettingsRouter(t, domain.LiveState{Status: domain.StatusWaiting})
	if rec := putBotSettings(router, `{"enabled":true}`); rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409", rec.Code)
	}
	s, _, _ := store.Load(context.Background())
	if s.Enabled {
		t.Errorf("store changed: %+v", s)
	}
}

func TestBotSettings_PutWithoutEnabledReturns400(t *testing.T) {
	router, _ := newBotSettingsRouter(t, domain.LiveState{Status: domain.StatusActive, VideoID: "v1"})
	if rec := putBotSettings(router, `{}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}

func TestBotSettings_GetReturnsStoredValue(t *testing.T) {
	router, store := newBotSettingsRouter(t, domain.LiveState{Status: domain.StatusActive, VideoID: "v1"})
	if err := store.Save(context.Background(), port.BotSettings{Enabled: true, VideoID: "v1"}, 0); err != nil {
		t.Fatal(err)
	}
	get := httptest.NewRecorder()
	router.ServeHTTP(get, httptest.NewRequest(http.MethodGet, "/bot-settings", nil))
	var out usecase.BotSettingsView
	if err := json.Unmarshal(get.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if !out.Enabled || !out.Available || len(out.Messages) != 2 {
		t.Errorf("GET = %+v", out)
	}
}

func TestBotSettings_PutConfigSavesAndRejectsInvalid(t *testing.T) {
	router, _ := newBotSettingsRouter(t, domain.LiveState{Status: domain.StatusWaiting})
	put := func(body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/bot-settings/config", bytes.NewReader([]byte(body))))
		return rec
	}
	if rec := put(`{"messages":["a","b","c"],"intervalMinutes":10}`); rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if rec := put(`{"messages":[],"intervalMinutes":10}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("0 件の status = %d", rec.Code)
	}
	get := httptest.NewRecorder()
	router.ServeHTTP(get, httptest.NewRequest(http.MethodGet, "/bot-settings", nil))
	var out usecase.BotSettingsView
	if err := json.Unmarshal(get.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.IntervalMinutes != 10 || len(out.Messages) != 3 {
		t.Errorf("GET = %+v", out)
	}
}
