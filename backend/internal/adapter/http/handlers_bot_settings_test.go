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

func sendBotPhrase(router http.Handler, method, path, body string) (*httptest.ResponseRecorder, usecase.BotSettingsView) {
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(method, path, bytes.NewReader([]byte(body))))
	var out usecase.BotSettingsView
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec, out
}

func TestBotSettings_PhraseEndpoints(t *testing.T) {
	router, _ := newBotSettingsRouter(t, domain.LiveState{Status: domain.StatusWaiting})
	rec, out := sendBotPhrase(router, http.MethodPost, "/bot-settings/phrases", `{"text":"新しい一言"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("登録の status = %d, body = %s", rec.Code, rec.Body.String())
	}
	added := out.Phrases[len(out.Phrases)-1]
	if added.Text != "新しい一言" || added.Usage != port.PhraseUsageOff {
		t.Fatalf("登録した一言 = %+v", added)
	}
	if rec, _ := sendBotPhrase(router, http.MethodPost, "/bot-settings/phrases", `{"text":" "}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("空の一言の status = %d", rec.Code)
	}

	rec, out = sendBotPhrase(router, http.MethodPut, "/bot-settings/phrases", `{"id":"`+added.ID+`","intervalMinutes":90,"usage":"once"}`)
	if rec.Code != http.StatusOK || out.Phrases[len(out.Phrases)-1].IntervalMinutes != 90 || out.Phrases[len(out.Phrases)-1].Usage != port.PhraseUsageOnce {
		t.Fatalf("変更の status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if rec, _ := sendBotPhrase(router, http.MethodPut, "/bot-settings/phrases", `{"id":"`+added.ID+`"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("変える項目が無い変更の status = %d", rec.Code)
	}
	if rec, _ := sendBotPhrase(router, http.MethodPut, "/bot-settings/phrases", `{"id":"`+added.ID+`","intervalMinutes":25}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("一覧に無い間隔の status = %d", rec.Code)
	}

	before := len(out.Phrases)
	rec, out = sendBotPhrase(router, http.MethodPost, "/bot-settings/phrases/delete", `{"id":"`+added.ID+`"}`)
	if rec.Code != http.StatusOK || len(out.Phrases) != before-1 {
		t.Fatalf("削除の status = %d, 一言 = %+v", rec.Code, out.Phrases)
	}
	if rec, _ := sendBotPhrase(router, http.MethodPost, "/bot-settings/phrases/delete", `{}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("id の無い削除の status = %d", rec.Code)
	}
}

func TestBotSettings_RemovedEndpoints(t *testing.T) {
	router, _ := newBotSettingsRouter(t, domain.LiveState{Status: domain.StatusWaiting})
	for _, c := range []struct{ method, path string }{
		{http.MethodPut, "/bot-settings/config"},
		{http.MethodPut, "/bot-settings/templates"},
		{http.MethodPost, "/bot-settings/templates/delete"},
	} {
		rec, _ := sendBotPhrase(router, c.method, c.path, `{}`)
		if rec.Code != http.StatusNotFound && rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s %s の status = %d, want 404 か 405", c.method, c.path, rec.Code)
		}
	}
}

func TestBotSettings_PutOnWithoutActivePhrasesReturns409(t *testing.T) {
	router, store := newBotSettingsRouter(t, domain.LiveState{Status: domain.StatusActive, VideoID: "v1"})
	off := port.BotSettings{PhrasesMigrated: true, Phrases: []port.BotPhrase{{ID: "a", Text: "a", IntervalMinutes: 20, Usage: port.PhraseUsageOff}}}
	if err := store.Save(context.Background(), off, 0); err != nil {
		t.Fatal(err)
	}
	if rec := putBotSettings(router, `{"enabled":true}`); rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	get := httptest.NewRecorder()
	router.ServeHTTP(get, httptest.NewRequest(http.MethodGet, "/bot-settings", nil))
	var out map[string]any
	if err := json.Unmarshal(get.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out["enabled"] != false || out["noPostReason"] == "" {
		t.Fatalf("GET = %s", get.Body.String())
	}
}
