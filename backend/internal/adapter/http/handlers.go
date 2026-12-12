package http

import (
	"encoding/json"
	"errors"
	"log"
	stdhttp "net/http"
	"regexp"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/render"
	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/domain"
	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/logging"
	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/port"
	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/usecase"
	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/usecase/snapshot"
)

type Handlers struct {
	Status         *usecase.Status
	Pull           *usecase.Pull
	Reset          *usecase.Reset
	Reserve        *usecase.Reserve
	CancelReserve  *usecase.CancelReserve
	StartOrReserve *usecase.StartOrReserve
	Users          port.UserRepo
	Comments       port.CommentRepo
	Coord          snapshot.Coordinator
	ListHistory    *usecase.ListHistorySnapshots
	GetHistory     *usecase.GetHistorySnapshot
	ReplyTargets   *usecase.ReplyTargets
	LiveNow        *usecase.LiveNow
	BotSettings    *usecase.BotSettingsUsecase
	Scheduler      *usecase.ScheduledPoster
}

// channelIDPattern は YouTube のチャンネル ID として受け付ける形式。path に使うので記号を制限する。
var channelIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// ReplyTargetResponse は自動返信のフラグ 1 件の応答。
type ReplyTargetResponse struct {
	ChannelID string    `json:"channelId"`
	SetAt     time.Time `json:"setAt"`
}

// ReplyTargetListResponse は GET /reply-targets の応答。
type ReplyTargetListResponse struct {
	Targets []ReplyTargetResponse `json:"targets"`
}

// LiveStreamResponse は配信中の配信 1 件の応答。人数を非公開にした配信と 0 人の配信では concurrentViewers を省く。
type LiveStreamResponse struct {
	ChannelID         string    `json:"channelId"`
	ChannelName       string    `json:"channelName"`
	Title             string    `json:"title"`
	URL               string    `json:"url"`
	StartedAt         time.Time `json:"startedAt"`
	ConcurrentViewers *uint64   `json:"concurrentViewers,omitempty"`
}

// LiveNowResponse は GET /live-now の応答。
type LiveNowResponse struct {
	Streams          []LiveStreamResponse `json:"streams"`
	UnconfirmedCount int                  `json:"unconfirmedCount"`
}

// StatusResponse represents the response for /status endpoint
type StatusResponse struct {
	Status               string      `json:"status"`
	Count                int         `json:"count"`
	VideoID              string      `json:"videoId"`
	LiveChatID           string      `json:"liveChatId"`
	StartedAt            any         `json:"startedAt"`
	EndedAt              any         `json:"endedAt"`
	LastPulledAt         any         `json:"lastPulledAt"`
	ReservedAt           any         `json:"reservedAt"`
	ScheduledStartTime   any         `json:"scheduledStartTime"`
	AutonomousMonitoring bool        `json:"autonomousMonitoring"`
	SnapshotSavedAt      *time.Time  `json:"snapshotSavedAt,omitempty"`
	Logs                 []LogDetail `json:"logs,omitempty"`
}

// SwitchVideoResponse represents the response for /switch-video endpoint
type SwitchVideoResponse struct {
	Status             string      `json:"status"`
	VideoID            string      `json:"videoId"`
	LiveChatID         string      `json:"liveChatId"`
	StartedAt          any         `json:"startedAt"`
	ScheduledStartTime any         `json:"scheduledStartTime,omitempty"`
	ReservedAt         any         `json:"reservedAt,omitempty"`
	Logs               []LogDetail `json:"logs,omitempty"`
}

// LogDetail represents a single log entry in the response
type LogDetail struct {
	Level   string `json:"level"`
	Source  string `json:"source"`
	Message string `json:"message"`
}

// PullResponse represents the response for /pull endpoint
type PullResponse struct {
	AddedCount            int         `json:"addedCount"`
	SkippedCount          int         `json:"skippedCount"`
	AutoReset             bool        `json:"autoReset"`
	PollingIntervalMillis int64       `json:"pollingIntervalMillis"`
	Logs                  []LogDetail `json:"logs,omitempty"`
}

// ResetResponse represents the response for /reset endpoint
type ResetResponse struct {
	Status string      `json:"status"`
	Logs   []LogDetail `json:"logs,omitempty"`
}

// ReserveResponse represents the response for /reserve endpoint
type ReserveResponse struct {
	Status             string      `json:"status"`
	VideoID            string      `json:"videoId"`
	LiveChatID         string      `json:"liveChatId,omitempty"`
	ScheduledStartTime any         `json:"scheduledStartTime"`
	ReservedAt         any         `json:"reservedAt"`
	Logs               []LogDetail `json:"logs,omitempty"`
}

// CancelReserveResponse represents the response for /cancel-reserve endpoint
type CancelReserveResponse struct {
	Status string      `json:"status"`
	Logs   []LogDetail `json:"logs,omitempty"`
}

func collectLogs(collector *logging.Collector) []LogDetail {
	if collector == nil {
		return nil
	}
	entries := collector.Entries()
	logs := make([]LogDetail, len(entries))
	for i, e := range entries {
		logs[i] = LogDetail{Level: e.Level, Source: e.Source, Message: e.Message}
	}
	return logs
}

func NewRouter(h *Handlers, frontendOrigin string, apiKey string) stdhttp.Handler {
	r := chi.NewRouter()

	// ミドルウェアの設定
	// chi の r.Use 登録順 = 外側から内側
	// RecoverMiddleware を最外周にし、内側全 handler の panic を catch して Cloud Run server log に stack trace を残す。
	// CollectorMiddleware は usecase / handler 層で context から取り出して frontend に logs を返すためのもの。
	// 設計判断: panic 時の stack trace は frontend に流さず (security 観点と非対称性回避)、server log のみ。
	// APIKeyMiddleware は CORSMiddleware の後段に置き、OPTIONS preflight が CORS 側で先に return されて認証をスキップする。
	r.Use(RecoverMiddleware)
	r.Use(LoggingMiddleware)
	r.Use(CORSMiddleware(frontendOrigin))
	r.Use(APIKeyMiddleware(apiKey))
	r.Use(CollectorMiddleware)

	r.Get("/status", func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		log.Printf("[STATUS] Getting current status")
		collector := collectorFromRequest(r)
		out, err := h.Status.Execute(r.Context())
		if err != nil {
			log.Printf("[STATUS] Error: %v", err)
			renderInternalErrorWithCollector(w, r, "Failed to get status", collector)
			return
		}

		log.Printf("[STATUS] Current status: %s, Users: %d", out.Status, out.Count)
		if h.Scheduler != nil {
			h.Scheduler.OnStatus(r.Context(), domain.LiveState{Status: out.Status, VideoID: out.VideoID, LiveChatID: out.LiveChatID, StartedAt: out.StartedAt})
		}
		response := StatusResponse{
			Status:               string(out.Status),
			Count:                out.Count,
			VideoID:              out.VideoID,
			LiveChatID:           out.LiveChatID,
			StartedAt:            out.StartedAt,
			EndedAt:              out.EndedAt,
			LastPulledAt:         out.LastPulledAt,
			ReservedAt:           out.ReservedAt,
			ScheduledStartTime:   out.ScheduledStartTime,
			AutonomousMonitoring: out.AutonomousMonitoring,
			Logs:                 collectLogs(collector),
		}
		if h.Coord != nil {
			if savedAt := h.Coord.LastSavedAt(); !savedAt.IsZero() {
				response.SnapshotSavedAt = &savedAt
			}
		}
		render.JSON(w, r, response)
	})

	// [logs-non-conformant] /users.json は root=array endpoint のため logs を同梱しない。
	// 他全 endpoint (/status /switch-video /pull /reset /history/*) は
	// ErrorResponse / SuccessResponse の logs フィールド ([]LogDetail) を持つが、
	// /users.json は domain.User スライスをそのまま root に返す設計のため
	// response wrapper を挿入できず logs 非対応のまま維持する。
	//
	// frontend 実装上の注意: root array endpoint は logs を期待しないこと。
	// 将来的に {users: [...], logs: [...]} でラップする re-design 案があるが現時点では着手しない。
	r.Get("/users.json", func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		log.Printf("[USERS] Getting user list with join time")
		users := h.Users.ListUsersSortedByJoinTime()
		log.Printf("[USERS] Returning %d users sorted by join time", len(users))
		render.JSON(w, r, users)
	})

	r.Post("/switch-video", func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		log.Printf("[SWITCH_VIDEO] Processing video switch request")
		collector := collectorFromRequest(r)
		var req struct {
			VideoID string `json:"videoId"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			log.Printf("[SWITCH_VIDEO] Invalid JSON: %v", err)
			renderBadRequest(w, r, "Invalid JSON format")
			return
		}

		if req.VideoID == "" {
			log.Printf("[SWITCH_VIDEO] Missing videoId")
			renderBadRequest(w, r, "videoId is required")
			return
		}

		log.Printf("[SWITCH_VIDEO] Received videoId: '%s' (length: %d)", req.VideoID, len(req.VideoID))

		// URL形式の場合はvideo_idを抽出
		log.Printf("[SWITCH_VIDEO] Calling ExtractVideoID with: '%s'", req.VideoID)
		videoID, err := ExtractVideoID(req.VideoID)
		if err != nil {
			log.Printf("[SWITCH_VIDEO] Invalid video ID or URL: %v", err)
			renderBadRequest(w, r, "Invalid video ID or URL: "+err.Error())
			return
		}

		log.Printf("[SWITCH_VIDEO] Successfully extracted videoID: '%s' (length: %d) from: '%s'", videoID, len(videoID), req.VideoID)
		log.Printf("[SWITCH_VIDEO] Calling StartOrReserve.Execute with videoID: '%s'", videoID)
		out, err := h.StartOrReserve.Execute(r.Context(), usecase.StartOrReserveInput{VideoID: videoID})
		if err != nil {
			log.Printf("[SWITCH_VIDEO] Execute error: %v", err)
			renderUsecaseError(w, r, err, "Failed to switch video", collector, StatusBadGateway, "bad_gateway")
			return
		}

		log.Printf("[SWITCH_VIDEO] Dispatched=%s videoId=%s status=%s", out.Dispatched, out.State.VideoID, out.State.Status)
		response := SwitchVideoResponse{
			Status:             string(out.State.Status),
			VideoID:            out.State.VideoID,
			LiveChatID:         out.State.LiveChatID,
			StartedAt:          out.State.StartedAt,
			ScheduledStartTime: out.State.ScheduledStartTime,
			ReservedAt:         out.State.ReservedAt,
			Logs:               collectLogs(collector),
		}
		render.JSON(w, r, response)
	})

	r.Post("/pull", func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		log.Printf("[PULL] Processing pull request")
		// CollectorMiddleware が既に context に inject 済みのため、middleware 経由で取得
		collector := collectorFromRequest(r)
		out, err := h.Pull.Execute(r.Context())
		if err != nil {
			log.Printf("[PULL] Error: %v", err)
			renderUsecaseError(w, r, err, "Failed to pull messages", collector, StatusInternalServerError, "internal_error")
			return
		}

		log.Printf("[PULL] Added %d messages, AutoReset: %v, Polling(ms): %d", out.AddedCount, out.AutoReset, out.PollingIntervalMillis)
		response := PullResponse{
			AddedCount:            out.AddedCount,
			SkippedCount:          out.SkippedCount,
			AutoReset:             out.AutoReset,
			PollingIntervalMillis: out.PollingIntervalMillis,
			Logs:                  collectLogs(collector),
		}
		render.JSON(w, r, response)
	})

	r.Post("/reset", func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		log.Printf("[RESET] Processing reset request")
		collector := collectorFromRequest(r)
		out, err := h.Reset.Execute(r.Context())
		if err != nil {
			log.Printf("[RESET] Error: %v", err)
			renderUsecaseError(w, r, err, "Failed to reset", collector, StatusInternalServerError, "internal_error")
			return
		}

		log.Printf("[RESET] Reset complete, status: %s", out.State.Status)
		response := ResetResponse{
			Status: string(out.State.Status),
			Logs:   collectLogs(collector),
		}
		render.JSON(w, r, response)
	})

	r.Get("/history/snapshots", func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		collector := collectorFromRequest(r)
		if h.ListHistory == nil {
			renderInternalErrorWithCollector(w, r, "history listing is not available", collector)
			return
		}
		out, err := h.ListHistory.Execute(r.Context())
		if err != nil {
			log.Printf("[HISTORY_LIST] Error: %v", err)
			renderInternalErrorWithCollector(w, r, "Failed to list history snapshots", collector)
			return
		}
		items := make([]HistorySummaryResponse, len(out.Items))
		for i, s := range out.Items {
			items[i] = newHistorySummaryResponse(s)
		}
		render.JSON(w, r, HistoryListResponse{Items: items, Logs: collectLogs(collector)})
	})

	r.Get("/history/snapshots/{videoID}", func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		collector := collectorFromRequest(r)
		if h.GetHistory == nil {
			renderInternalErrorWithCollector(w, r, "history detail is not available", collector)
			return
		}
		videoID := chi.URLParam(r, "videoID")
		out, err := h.GetHistory.Execute(r.Context(), videoID)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				RenderNotFoundError(w, r, "snapshot not found")
				return
			}
			log.Printf("[HISTORY_GET] Error: %v", err)
			renderInternalErrorWithCollector(w, r, "Failed to get history snapshot", collector)
			return
		}
		resp := newHistorySnapshotResponse(out.Snapshot)
		resp.Logs = collectLogs(collector)
		render.JSON(w, r, resp)
	})

	r.Get("/reply-targets", func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		collector := collectorFromRequest(r)
		targets, err := h.ReplyTargets.List(r.Context())
		if err != nil {
			log.Printf("[REPLY_TARGETS] List error: %v", err)
			renderInternalErrorWithCollector(w, r, "Failed to list reply targets", collector)
			return
		}
		resp := ReplyTargetListResponse{Targets: make([]ReplyTargetResponse, len(targets))}
		for i, t := range targets {
			resp.Targets[i] = ReplyTargetResponse{ChannelID: t.ChannelID, SetAt: t.SetAt}
		}
		render.JSON(w, r, resp)
	})

	r.Get("/live-now", func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		collector := collectorFromRequest(r)
		out, err := h.LiveNow.List(r.Context())
		if errors.Is(err, usecase.ErrLiveNowTargetsUnavailable) {
			log.Printf("[LIVE_NOW] List error: %v", err)
			renderInternalErrorWithCollector(w, r, "Failed to load reply targets", collector)
			return
		}
		if err != nil {
			log.Printf("[LIVE_NOW] List error: %v", err)
			renderUsecaseError(w, r, err, "Failed to check live streams", collector, StatusBadGateway, "bad_gateway")
			return
		}
		resp := LiveNowResponse{Streams: make([]LiveStreamResponse, len(out.Streams)), UnconfirmedCount: out.UnconfirmedCount}
		for i, s := range out.Streams {
			resp.Streams[i] = LiveStreamResponse{
				ChannelID:         s.ChannelID,
				ChannelName:       s.ChannelName,
				Title:             s.Title,
				URL:               "https://www.youtube.com/watch?v=" + s.VideoID,
				StartedAt:         s.StartedAt,
				ConcurrentViewers: s.ConcurrentViewers,
			}
		}
		render.JSON(w, r, resp)
	})

	r.Put("/reply-targets/{channelID}", func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		collector := collectorFromRequest(r)
		channelID := chi.URLParam(r, "channelID")
		if !channelIDPattern.MatchString(channelID) {
			renderBadRequestWithCollector(w, r, "Invalid channel ID", collector)
			return
		}
		var req struct {
			Enabled *bool `json:"enabled"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Enabled == nil {
			renderBadRequestWithCollector(w, r, "enabled is required", collector)
			return
		}
		if err := h.ReplyTargets.Set(r.Context(), channelID, *req.Enabled); err != nil {
			log.Printf("[REPLY_TARGETS] Set error: %v", err)
			renderInternalErrorWithCollector(w, r, "Failed to update reply target", collector)
			return
		}
		render.JSON(w, r, map[string]bool{"enabled": *req.Enabled})
	})

	r.Get("/bot-settings", func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		collector := collectorFromRequest(r)
		out, err := h.BotSettings.Get(r.Context())
		if err != nil {
			log.Printf("[BOT_SETTINGS] Get error: %v", err)
			renderInternalErrorWithCollector(w, r, "Failed to get bot settings", collector)
			return
		}
		render.JSON(w, r, out)
	})

	r.Put("/bot-settings", func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		collector := collectorFromRequest(r)
		var req struct {
			Enabled *bool `json:"enabled"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Enabled == nil {
			renderBadRequestWithCollector(w, r, "enabled is required", collector)
			return
		}
		out, err := h.BotSettings.Set(r.Context(), *req.Enabled)
		if err != nil {
			log.Printf("[BOT_SETTINGS] Set error: %v", err)
			renderUsecaseError(w, r, err, "Failed to update bot settings", collector, stdhttp.StatusInternalServerError, "internal_error")
			return
		}
		render.JSON(w, r, out)
	})

	r.Post("/bot-settings/phrases", func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		collector := collectorFromRequest(r)
		var req struct {
			Text string `json:"text"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			renderBadRequestWithCollector(w, r, "Invalid JSON", collector)
			return
		}
		out, err := h.BotSettings.AddPhrase(r.Context(), req.Text)
		if err != nil {
			log.Printf("[BOT_SETTINGS] AddPhrase error: %v", err)
			renderUsecaseError(w, r, err, "Failed to add bot phrase", collector, stdhttp.StatusInternalServerError, "internal_error")
			return
		}
		render.JSON(w, r, out)
	})

	// 送られた項目だけを変えるので、省略と空の値を区別できるようポインタで受け取る
	r.Put("/bot-settings/phrases", func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		collector := collectorFromRequest(r)
		var req struct {
			ID              string              `json:"id"`
			Text            *string             `json:"text"`
			IntervalMinutes *int                `json:"intervalMinutes"`
			Usage           *domain.PhraseUsage `json:"usage"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			renderBadRequestWithCollector(w, r, "Invalid JSON", collector)
			return
		}
		if req.ID == "" {
			renderBadRequestWithCollector(w, r, "id is required", collector)
			return
		}
		if req.Text == nil && req.IntervalMinutes == nil && req.Usage == nil {
			renderBadRequestWithCollector(w, r, "text, intervalMinutes or usage is required", collector)
			return
		}
		out, err := h.BotSettings.UpdatePhrase(r.Context(), req.ID, usecase.PhraseChange{Text: req.Text, IntervalMinutes: req.IntervalMinutes, Usage: req.Usage})
		if err != nil {
			log.Printf("[BOT_SETTINGS] UpdatePhrase error: %v", err)
			renderUsecaseError(w, r, err, "Failed to update bot phrase", collector, stdhttp.StatusInternalServerError, "internal_error")
			return
		}
		render.JSON(w, r, out)
	})

	// 一言のほかの入口と同じく、識別子を JSON の本文で受け取る POST にする
	r.Post("/bot-settings/phrases/delete", func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		collector := collectorFromRequest(r)
		var req struct {
			ID string `json:"id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			renderBadRequestWithCollector(w, r, "Invalid JSON", collector)
			return
		}
		if req.ID == "" {
			renderBadRequestWithCollector(w, r, "id is required", collector)
			return
		}
		out, err := h.BotSettings.DeletePhrase(r.Context(), req.ID)
		if err != nil {
			log.Printf("[BOT_SETTINGS] DeletePhrase error: %v", err)
			renderUsecaseError(w, r, err, "Failed to delete bot phrase", collector, stdhttp.StatusInternalServerError, "internal_error")
			return
		}
		render.JSON(w, r, out)
	})

	r.Post("/reserve", func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		log.Printf("[RESERVE] Processing reserve request")
		collector := collectorFromRequest(r)
		var req struct {
			VideoID string `json:"videoId"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			renderBadRequestWithCollector(w, r, "Invalid JSON", collector)
			return
		}
		if req.VideoID == "" {
			renderBadRequestWithCollector(w, r, "videoId is required", collector)
			return
		}
		videoID, err := ExtractVideoID(req.VideoID)
		if err != nil {
			log.Printf("[RESERVE] Invalid video ID or URL: %v", err)
			renderBadRequestWithCollector(w, r, "Invalid video ID or URL: "+err.Error(), collector)
			return
		}
		out, err := h.Reserve.Execute(r.Context(), usecase.ReserveInput{VideoID: videoID})
		if err != nil {
			log.Printf("[RESERVE] Execute error: %v", err)
			renderUsecaseError(w, r, err, "Failed to reserve", collector, StatusInternalServerError, "internal_error")
			return
		}
		response := ReserveResponse{
			Status:             string(out.State.Status),
			VideoID:            out.State.VideoID,
			LiveChatID:         out.State.LiveChatID,
			ScheduledStartTime: out.State.ScheduledStartTime,
			ReservedAt:         out.State.ReservedAt,
			Logs:               collectLogs(collector),
		}
		render.JSON(w, r, response)
	})

	r.Post("/cancel-reserve", func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		log.Printf("[CANCEL_RESERVE] Processing cancel-reserve request")
		collector := collectorFromRequest(r)
		out, err := h.CancelReserve.Execute(r.Context())
		if err != nil {
			log.Printf("[CANCEL_RESERVE] Execute error: %v", err)
			renderUsecaseError(w, r, err, "Failed to cancel reserve", collector, StatusInternalServerError, "internal_error")
			return
		}
		response := CancelReserveResponse{
			Status: string(out.State.Status),
			Logs:   collectLogs(collector),
		}
		render.JSON(w, r, response)
	})

	r.Get("/comments", func(w stdhttp.ResponseWriter, r *stdhttp.Request) {
		collector := collectorFromRequest(r)
		keywordsParam := r.URL.Query().Get("keywords")
		if keywordsParam == "" {
			renderBadRequest(w, r, "keywords parameter is required")
			return
		}

		const maxKeywordLength = 100
		const maxKeywords = 20

		keywords := []string{}
		for keyword := range strings.SplitSeq(keywordsParam, ",") {
			trimmed := strings.TrimSpace(keyword)
			if trimmed != "" {
				if len(trimmed) > maxKeywordLength {
					renderBadRequest(w, r, "keyword too long (max 100 characters)")
					return
				}
				keywords = append(keywords, trimmed)
				if len(keywords) > maxKeywords {
					renderBadRequest(w, r, "too many keywords (max 20)")
					return
				}
			}
		}

		if len(keywords) == 0 {
			renderBadRequest(w, r, "at least one keyword is required")
			return
		}

		// CommentRepo未初期化チェック
		if h.Comments == nil {
			log.Printf("[COMMENTS] CommentRepo not initialized")
			renderInternalErrorWithCollector(w, r, "comment search is not available", collector)
			return
		}

		log.Printf("[COMMENTS] Searching comments with keywords: %v", keywords)
		comments := h.Comments.SearchByKeywords(keywords)
		log.Printf("[COMMENTS] Found %d comments", len(comments))

		render.JSON(w, r, comments)
	})

	return r
}
