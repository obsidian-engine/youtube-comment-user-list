package youtube

import (
	"context"
	"errors"
	"log"
	"strings"
	"time"

	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/adapter/logging"
	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/domain"
	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/port"
	"google.golang.org/api/googleapi"
	"google.golang.org/api/option"
	"google.golang.org/api/youtube/v3"
)

type API struct {
	APIKey             string
	channelNameCache   map[string]string // channelID -> チャンネル名キャッシュ
	channelHandleCache map[string]string // channelID -> ハンドル(@username)キャッシュ
}

func New(apiKey string) *API {
	return &API{
		APIKey:             apiKey,
		channelNameCache:   make(map[string]string),
		channelHandleCache: make(map[string]string),
	}
}

// reasonToCode は googleapi.Error の Errors[0].Reason を domain.APIErrorCode にマッピングする。
// YouTube Data API v3 が返す reason 文字列を機械可読コードに変換する。
var reasonToCode = map[string]domain.APIErrorCode{
	"quotaExceeded":         domain.ErrCodeQuotaExceeded,
	"userRateLimitExceeded": domain.ErrCodeRateLimited,
	"videoNotFound":         domain.ErrCodeVideoNotFound,
	"liveChatEnded":         domain.ErrCodeLiveChatEnded,
	"liveChatDisabled":      domain.ErrCodeLiveChatEnded,
	"liveChatNotActive":     domain.ErrCodeLiveChatEnded,
	"invalidPageToken":      domain.ErrCodeInvalidPageToken,
	// API key 不正は HTTP 400 で返ることが手動 e2e で観測済 (reason は大文字)
	"API_KEY_INVALID": domain.ErrCodeAuthFailed,
}

// extractReason は googleapi.Error から reason を抽出する。
// Details (google.rpc.ErrorInfo) を優先。Errors[0] は generic な "badRequest" のみで
// 具体 reason は Details に入るケースが現代 SDK では多い (例: API_KEY_INVALID)。
func extractReason(gErr *googleapi.Error) string {
	for _, d := range gErr.Details {
		m, ok := d.(map[string]interface{})
		if !ok {
			continue
		}
		if t, _ := m["@type"].(string); !strings.Contains(t, "ErrorInfo") {
			continue
		}
		if r, ok := m["reason"].(string); ok && r != "" {
			return r
		}
	}
	if len(gErr.Errors) > 0 {
		return gErr.Errors[0].Reason
	}
	return ""
}

// classifyAPIError は googleapi.Error を domain.APIError に変換する。
// HTTP status + reason (旧 Errors[0] / 新 Details[].ErrorInfo) に基づいて分類する。
// 分類できない場合は元のエラーをそのまま返す。
func classifyAPIError(err error) error {
	if err == nil {
		return nil
	}

	var gErr *googleapi.Error
	if !errors.As(err, &gErr) {
		return err
	}

	reason := extractReason(gErr)

	// 401/403 で reason 不明な場合は auth_failed にフォールバック
	if gErr.Code == 401 || gErr.Code == 403 {
		if code, ok := reasonToCode[reason]; ok {
			return &domain.APIError{Code: code, Message: gErr.Message, Wrapped: err}
		}
		return &domain.APIError{Code: domain.ErrCodeAuthFailed, Message: gErr.Message, Wrapped: err}
	}

	// reason マップで変換を試みる
	if code, ok := reasonToCode[reason]; ok {
		return &domain.APIError{Code: code, Message: gErr.Message, Wrapped: err}
	}

	// 429 は reason なしでも rate_limited
	if gErr.Code == 429 {
		return &domain.APIError{Code: domain.ErrCodeRateLimited, Message: gErr.Message, Wrapped: err}
	}

	return err
}

// classifyListError は liveChatMessages.list の error を分類し、
// pageToken を指定した呼び出しで分類できない HTTP 400 を ErrCodeInvalidPageToken として扱う。
// MEMO: liveChatMessages.list の公式 docs の error 表には無効な pageToken の行が無く、
// 一般の error 表の 400 invalidPageToken が返る保証が無いため、reason が一致しない 400 も対象にする
func classifyListError(err error, pageToken string) error {
	classified := classifyAPIError(err)
	var apiErr *domain.APIError
	if errors.As(classified, &apiErr) || pageToken == "" {
		return classified
	}
	var gErr *googleapi.Error
	if errors.As(err, &gErr) && gErr.Code == 400 {
		return &domain.APIError{Code: domain.ErrCodeInvalidPageToken, Message: gErr.Message, Wrapped: err}
	}
	return classified
}

// isLiveChatEnded はエラーがライブチャットの終了または無効化を示すかどうかを判定します。
// "forbidden" は rate limit や quota 超過でも返されるため、終了判定には使用しない。
func isLiveChatEnded(err error) bool {
	if err == nil {
		return false
	}

	errMsg := strings.ToLower(err.Error())
	endedKeywords := []string{
		"livechatdisabled",
		"livechatended",
		"livechatnotfound",
		"chatdisabled",
		"livechatnotactive",
	}

	for _, keyword := range endedKeywords {
		if strings.Contains(errMsg, keyword) {
			return true
		}
	}

	// "notfound" + "livechat" の組み合わせもチェック
	return strings.Contains(errMsg, "notfound") && strings.Contains(errMsg, "livechat")
}

// isTransientError は一時的なエラー（リトライで解消される可能性があるもの）かどうかを判定します。
// 永続的な認証エラー（APIキー不正等）はリトライしない。
func isTransientError(err error) bool {
	if err == nil {
		return false
	}

	// googleapi.Error の構造体でHTTPステータスコードを判定
	var apiErr *googleapi.Error
	if errors.As(err, &apiErr) {
		switch apiErr.Code {
		case 429, 500, 503:
			return true
		}
	}

	errMsg := strings.ToLower(err.Error())
	transientKeywords := []string{
		"ratelimit",
		"quota",
		"backend error",
		"service unavailable",
	}

	for _, keyword := range transientKeywords {
		if strings.Contains(errMsg, keyword) {
			return true
		}
	}

	return false
}

// fetchVideo は videos.list を共通呼び出しする。
// videoID 不在 / API key 不在 / 動画未取得は domain error / generic error で返す。
func (a *API) fetchVideo(ctx context.Context, videoID string, parts []string) (*youtube.Video, error) {
	if a.APIKey == "" {
		log.Printf("[YOUTUBE_API] Error: API key is empty")
		return nil, errors.New("youtube api key is required")
	}

	if videoID == "" {
		log.Printf("[YOUTUBE_API] Error: videoID is empty")
		return nil, errors.New("video ID is required")
	}

	service, err := youtube.NewService(ctx, option.WithAPIKey(a.APIKey))
	if err != nil {
		log.Printf("[YOUTUBE_API] Failed to create YouTube service: %v", err)
		return nil, err
	}

	response, err := service.Videos.List(parts).Id(videoID).Do()
	if err != nil {
		log.Printf("[YOUTUBE_API] Failed to get video details: %v", err)
		return nil, classifyAPIError(err)
	}

	if len(response.Items) == 0 {
		log.Printf("[YOUTUBE_API] Video not found: %s", videoID)
		return nil, &domain.APIError{Code: domain.ErrCodeVideoNotFound, Message: "video not found"}
	}

	return response.Items[0], nil
}

func (a *API) GetActiveLiveChatID(ctx context.Context, videoID string) (port.VideoMeta, error) {
	log.Printf("[YOUTUBE_API] GetActiveLiveChatID called with videoID: %s", videoID)

	video, err := a.fetchVideo(ctx, videoID, []string{"liveStreamingDetails", "snippet"})
	if err != nil {
		return port.VideoMeta{}, err
	}

	if video.LiveStreamingDetails == nil {
		log.Printf("[YOUTUBE_API] Video is not a live stream: %s", videoID)
		return port.VideoMeta{}, &domain.APIError{Code: domain.ErrCodeVideoNotFound, Message: "video is not a live stream"}
	}

	if video.LiveStreamingDetails.ActiveLiveChatId == "" {
		log.Printf("[YOUTUBE_API] Live chat is not active for video: %s", videoID)
		return port.VideoMeta{}, &domain.APIError{Code: domain.ErrCodeLiveChatEnded, Message: "live chat is not active"}
	}

	liveChatID := video.LiveStreamingDetails.ActiveLiveChatId

	// snippet から title / channelTitle を抽出 (nil ガード: 空文字で続行)
	var title, channelTitle string
	if video.Snippet != nil {
		title = video.Snippet.Title
		channelTitle = video.Snippet.ChannelTitle
	}

	log.Printf("[YOUTUBE_API] Found active liveChatID: %s title: %q channel: %q", liveChatID, title, channelTitle)
	return port.VideoMeta{
		LiveChatID:   liveChatID,
		Title:        title,
		ChannelTitle: channelTitle,
	}, nil
}

func (a *API) ListLiveChatMessages(ctx context.Context, liveChatID string, pageToken string) (items []port.ChatMessage, nextPageToken string, pollingIntervalMillis int64, skippedCount int, isEnded bool, err error) {
	log.Printf("[YOUTUBE_API] ListLiveChatMessages called with liveChatID: %s", liveChatID)

	if a.APIKey == "" {
		log.Printf("[YOUTUBE_API] Error: API key is empty")
		return nil, "", 0, 0, false, errors.New("youtube api key is required")
	}

	if liveChatID == "" {
		log.Printf("[YOUTUBE_API] Error: liveChatID is empty")
		return nil, "", 0, 0, false, errors.New("live chat ID is required")
	}

	// YouTube Data API v3を使用してライブチャットメッセージを取得
	service, err := youtube.NewService(ctx, option.WithAPIKey(a.APIKey))
	if err != nil {
		log.Printf("[YOUTUBE_API] Failed to create YouTube service: %v", err)
		return nil, "", 0, 0, false, err
	}

	// Live Chat APIは1回の呼び出しで増分取得を行う設計
	// 無限ループを避けるため、1ページのみ取得
	call := service.LiveChatMessages.List(liveChatID, []string{"snippet", "authorDetails"})

	// ページトークンを設定（初回は空）
	if pageToken != "" {
		call = call.PageToken(pageToken)
	}

	// Live Chat API仕様: デフォルト200、最大2000
	// 最大値に設定してより多くのコメントを一度に取得
	call = call.MaxResults(2000)

	const maxAttempts = 4
	var response *youtube.LiveChatMessageListResponse
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		response, err = call.Do()
		if err == nil {
			break
		}

		logging.Log(ctx, "warn", "YOUTUBE_API", "API call failed (attempt %d/%d): %v", attempt, maxAttempts, err)

		if isLiveChatEnded(err) {
			logging.Log(ctx, "warn", "YOUTUBE_API", "Live chat ended or disabled")
			return nil, "", 0, 0, true, nil
		}

		if attempt < maxAttempts && isTransientError(err) {
			backoff := time.Duration(1<<uint(attempt-1)) * time.Second // 1s, 2s, 4s
			logging.Log(ctx, "warn", "YOUTUBE_API", "Retrying after %v...", backoff)
			select {
			case <-time.After(backoff):
				continue
			case <-ctx.Done():
				log.Printf("[YOUTUBE_API] Context cancelled during retry backoff: %v", ctx.Err())
				return nil, "", 0, 0, false, ctx.Err()
			}
		}

		return nil, "", 0, 0, false, classifyListError(err, pageToken)
	}

	if response == nil {
		return nil, "", 0, 0, false, errors.New("youtube API returned nil response")
	}

	// レスポンスからメッセージを変換
	messages := []port.ChatMessage{}
	skippedCount = 0
	for _, item := range response.Items {
		if item.AuthorDetails != nil && item.Snippet != nil {
			// publishedAtを解析
			publishedAt, err := time.Parse(time.RFC3339, item.Snippet.PublishedAt)
			publishedAtUnknown := false
			if err != nil {
				log.Printf("[YOUTUBE_API] Failed to parse publishedAt for message %s: raw=%q err=%v", item.Id, item.Snippet.PublishedAt, err)
				publishedAt = time.Now()
				publishedAtUnknown = true
			}

			messages = append(messages, port.ChatMessage{
				ID:                 item.Id,
				ChannelID:          item.AuthorDetails.ChannelId,
				DisplayName:        item.AuthorDetails.DisplayName,
				Message:            item.Snippet.DisplayMessage,
				PublishedAt:        publishedAt,
				PublishedAtUnknown: publishedAtUnknown,
			})
		} else {
			skippedCount++
			logging.Log(ctx, "warn", "YOUTUBE_API", "Skipped message in chat %s (AuthorDetails=%v, Snippet=%v, ID=%s)", liveChatID, item.AuthorDetails != nil, item.Snippet != nil, item.Id)
		}
	}

	logging.Log(ctx, "info", "YOUTUBE_API", "Retrieved %d messages, skipped %d (total=%d, pageToken=%s, next=%s, pollingIntervalMillis=%d)", len(messages), skippedCount, len(response.Items), pageToken, response.NextPageToken, response.PollingIntervalMillis)

	return messages, response.NextPageToken, int64(response.PollingIntervalMillis), skippedCount, false, nil
}

func (a *API) GetChannelDisplayNames(ctx context.Context, channelIDs []string) (map[string]string, error) {
	result := make(map[string]string)
	if len(channelIDs) == 0 {
		return result, nil
	}

	// キャッシュ済みを返し、未キャッシュを収集
	var uncached []string
	for _, id := range channelIDs {
		if name, ok := a.channelNameCache[id]; ok {
			result[id] = name
		} else {
			uncached = append(uncached, id)
		}
	}

	if len(uncached) == 0 || a.APIKey == "" {
		return result, nil
	}

	// YouTube Channels API: 1リクエストあたり最大50件
	const batchSize = 50
	for i := 0; i < len(uncached); i += batchSize {
		end := min(i+batchSize, len(uncached))
		batch := uncached[i:end]

		service, err := youtube.NewService(ctx, option.WithAPIKey(a.APIKey))
		if err != nil {
			logging.Log(ctx, "warn", "YOUTUBE_API", "Failed to create service for channel names: %v", err)
			continue
		}

		call := service.Channels.List([]string{"snippet"}).Id(strings.Join(batch, ","))
		response, err := call.Do()
		if err != nil {
			logging.Log(ctx, "warn", "YOUTUBE_API", "Failed to get channel names: %v", err)
			continue
		}

		for _, item := range response.Items {
			name := item.Snippet.Title
			a.channelNameCache[item.Id] = name
			result[item.Id] = name

			// ハンドル(CustomUrl)も同時にキャッシュ
			a.channelHandleCache[item.Id] = item.Snippet.CustomUrl
		}
	}

	logging.Log(ctx, "info", "YOUTUBE_API", "Resolved %d/%d channel display names (cache size: %d)", len(result), len(channelIDs), len(a.channelNameCache))
	return result, nil
}

// GetChannelHandles は channelIDs に対応するハンドル(@username)マップを返す。
// GetChannelDisplayNames で既に解決済みの @ チャンネルはキャッシュから返す。
// 未キャッシュのチャンネルは Channels API を1回呼び出し、以降はキャッシュする。
// ハンドルが存在しない/空のチャンネルはマップに含まれない。
func (a *API) GetChannelHandles(ctx context.Context, channelIDs []string) (map[string]string, error) {
	result := make(map[string]string)
	if len(channelIDs) == 0 {
		return result, nil
	}

	// キャッシュ済みを返し、未キャッシュを収集
	var uncached []string
	for _, id := range channelIDs {
		if handle, ok := a.channelHandleCache[id]; ok {
			if handle != "" {
				result[id] = handle
			}
		} else {
			uncached = append(uncached, id)
		}
	}

	if len(uncached) == 0 || a.APIKey == "" {
		return result, nil
	}

	// YouTube Channels API: 1リクエストあたり最大50件
	const batchSize = 50
	for i := 0; i < len(uncached); i += batchSize {
		end := min(i+batchSize, len(uncached))
		batch := uncached[i:end]

		service, err := youtube.NewService(ctx, option.WithAPIKey(a.APIKey))
		if err != nil {
			logging.Log(ctx, "warn", "YOUTUBE_API", "Failed to create service for channel handles: %v", err)
			continue
		}

		call := service.Channels.List([]string{"snippet"}).Id(strings.Join(batch, ","))
		response, err := call.Do()
		if err != nil {
			logging.Log(ctx, "warn", "YOUTUBE_API", "Failed to get channel handles: %v", err)
			continue
		}

		for _, item := range response.Items {
			handle := item.Snippet.CustomUrl
			// 名前もキャッシュ（GetChannelDisplayNames との重複呼び出しを避けるため）
			a.channelNameCache[item.Id] = item.Snippet.Title
			a.channelHandleCache[item.Id] = handle
			if handle != "" {
				result[item.Id] = handle
			}
		}
	}

	logging.Log(ctx, "info", "YOUTUBE_API", "Resolved %d/%d channel handles (cache size: %d)", len(result), len(channelIDs), len(a.channelHandleCache))
	return result, nil
}

// GetVideoLiveDetails は指定 videoID の liveStreamingDetails を取得します。
// activeLiveChatId が空でもエラーにせず返します (予約監視用)。
func (a *API) GetVideoLiveDetails(ctx context.Context, videoID string) (port.VideoLiveDetails, error) {
	video, err := a.fetchVideo(ctx, videoID, []string{"liveStreamingDetails", "snippet"})
	if err != nil {
		return port.VideoLiveDetails{}, err
	}

	details := port.VideoLiveDetails{
		IsLiveContent: video.LiveStreamingDetails != nil,
	}
	if video.Snippet != nil {
		details.Title = video.Snippet.Title
		details.ChannelTitle = video.Snippet.ChannelTitle
	}
	if video.LiveStreamingDetails != nil {
		details.LiveChatID = video.LiveStreamingDetails.ActiveLiveChatId
		if s := video.LiveStreamingDetails.ScheduledStartTime; s != "" {
			if t, perr := time.Parse(time.RFC3339, s); perr == nil {
				details.ScheduledStartTime = t
			} else {
				logging.Log(ctx, "warn", "YOUTUBE_API", "Failed to parse scheduledStartTime %q for video %s: %v", s, videoID, perr)
			}
		}
		if s := video.LiveStreamingDetails.ActualStartTime; s != "" {
			if t, perr := time.Parse(time.RFC3339, s); perr == nil {
				details.ActualStartTime = t
			} else {
				logging.Log(ctx, "warn", "YOUTUBE_API", "Failed to parse actualStartTime %q for video %s: %v", s, videoID, perr)
			}
		}
	}
	return details, nil
}

// GetUploadsPlaylistIDs はチャンネルIDからアップロード一覧のIDを一括取得します (最大50件)。
// 応答に含まれないチャンネルは結果の map に含めません。取得に失敗したときは、ログに記録して捨てずに、分類したエラーを返します。
func (a *API) GetUploadsPlaylistIDs(ctx context.Context, channelIDs []string) (map[string]string, error) {
	if len(channelIDs) == 0 {
		return map[string]string{}, nil
	}
	if a.APIKey == "" {
		return nil, errors.New("youtube api key is required")
	}
	service, err := youtube.NewService(ctx, option.WithAPIKey(a.APIKey))
	if err != nil {
		return nil, err
	}
	response, err := service.Channels.List([]string{"contentDetails"}).Id(strings.Join(channelIDs, ",")).Context(ctx).Do()
	if err != nil {
		return nil, classifyAPIError(err)
	}
	return uploadsPlaylistIDs(response.Items), nil
}

// ListUploadVideoIDs はアップロード一覧の新しい順に、最大 maxResults 件の動画IDを返します。
// 動画が 0 本のチャンネルは一覧が見つからない応答を返すため、0 件と nil を返します。
func (a *API) ListUploadVideoIDs(ctx context.Context, playlistID string, maxResults int64) ([]string, error) {
	if a.APIKey == "" {
		return nil, errors.New("youtube api key is required")
	}
	service, err := youtube.NewService(ctx, option.WithAPIKey(a.APIKey))
	if err != nil {
		return nil, err
	}
	response, err := service.PlaylistItems.List([]string{"contentDetails"}).PlaylistId(playlistID).MaxResults(maxResults).Context(ctx).Do()
	if isPlaylistNotFound(err) {
		return []string{}, nil
	}
	if err != nil {
		return nil, classifyAPIError(err)
	}
	ids := make([]string, 0, len(response.Items))
	for _, item := range response.Items {
		if item.ContentDetails != nil && item.ContentDetails.VideoId != "" {
			ids = append(ids, item.ContentDetails.VideoId)
		}
	}
	return ids, nil
}

// GetUploadedVideos は動画IDから動画の詳細を一括取得します (最大50件)。削除か非公開の動画は結果に含まれません。
func (a *API) GetUploadedVideos(ctx context.Context, videoIDs []string) ([]port.UploadedVideo, error) {
	if len(videoIDs) == 0 {
		return []port.UploadedVideo{}, nil
	}
	if a.APIKey == "" {
		return nil, errors.New("youtube api key is required")
	}
	service, err := youtube.NewService(ctx, option.WithAPIKey(a.APIKey))
	if err != nil {
		return nil, err
	}
	response, err := service.Videos.List([]string{"snippet", "liveStreamingDetails"}).Id(strings.Join(videoIDs, ",")).Context(ctx).Do()
	if err != nil {
		return nil, classifyAPIError(err)
	}
	return toUploadedVideos(ctx, response.Items), nil
}

func isPlaylistNotFound(err error) bool {
	var gErr *googleapi.Error
	return errors.As(err, &gErr) && extractReason(gErr) == "playlistNotFound"
}

func uploadsPlaylistIDs(items []*youtube.Channel) map[string]string {
	result := make(map[string]string, len(items))
	for _, item := range items {
		if item.ContentDetails == nil || item.ContentDetails.RelatedPlaylists == nil || item.ContentDetails.RelatedPlaylists.Uploads == "" {
			continue
		}
		result[item.Id] = item.ContentDetails.RelatedPlaylists.Uploads
	}
	return result
}

func toUploadedVideos(ctx context.Context, items []*youtube.Video) []port.UploadedVideo {
	videos := make([]port.UploadedVideo, 0, len(items))
	for _, item := range items {
		v := port.UploadedVideo{VideoID: item.Id}
		if item.Snippet != nil {
			v.ChannelTitle = item.Snippet.ChannelTitle
			v.Title = item.Snippet.Title
		}
		if d := item.LiveStreamingDetails; d != nil {
			v.ScheduledStartTime = parseVideoTime(ctx, item.Id, "scheduledStartTime", d.ScheduledStartTime)
			v.ActualStartTime = parseVideoTime(ctx, item.Id, "actualStartTime", d.ActualStartTime)
			v.ActualEndTime = parseVideoTime(ctx, item.Id, "actualEndTime", d.ActualEndTime)
			if d.ConcurrentViewers > 0 {
				viewers := d.ConcurrentViewers
				v.ConcurrentViewers = &viewers
			}
		}
		videos = append(videos, v)
	}
	return videos
}

func parseVideoTime(ctx context.Context, videoID, field, s string) time.Time {
	if s == "" {
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		logging.Log(ctx, "warn", "YOUTUBE_API", "Failed to parse %s %q for video %s: %v", field, s, videoID, err)
		return time.Time{}
	}
	return t
}
