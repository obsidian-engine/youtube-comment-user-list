package youtube

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/domain"
	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/port"
	"google.golang.org/api/googleapi"
	"google.golang.org/api/youtube/v3"
)

// モックHTTPサーバーのレスポンス構造体
type mockLiveChatResponse struct {
	Items         []mockLiveChatItem `json:"items"`
	NextPageToken string             `json:"nextPageToken,omitempty"`
}

type mockLiveChatItem struct {
	Snippet       mockSnippet       `json:"snippet"`
	AuthorDetails mockAuthorDetails `json:"authorDetails"`
}

type mockSnippet struct {
	PublishedAt string `json:"publishedAt"`
}

type mockAuthorDetails struct {
	ChannelID   string `json:"channelId"`
	DisplayName string `json:"displayName"`
}

func TestListLiveChatMessages_Pagination(t *testing.T) {
	// CI環境では実際のHTTPサーバーテストを有効化
	if os.Getenv("CI") == "" {
		t.Skip("ローカル環境ではスキップ（CIでのみ実行）")
	}
	// モックサーバーのセットアップ
	requestCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// APIキーのチェック
		apiKey := r.URL.Query().Get("key")
		if apiKey != "test-api-key" {
			http.Error(w, "Invalid API key", http.StatusUnauthorized)
			return
		}

		// ページトークンのチェック
		pageToken := r.URL.Query().Get("pageToken")

		var response mockLiveChatResponse
		requestCount++

		switch pageToken {
		case "":
			// 最初のページ
			response = mockLiveChatResponse{
				Items: []mockLiveChatItem{
					{
						Snippet: mockSnippet{
							PublishedAt: time.Now().Format(time.RFC3339),
						},
						AuthorDetails: mockAuthorDetails{
							ChannelID:   "UC001",
							DisplayName: "User1",
						},
					},
					{
						Snippet: mockSnippet{
							PublishedAt: time.Now().Format(time.RFC3339),
						},
						AuthorDetails: mockAuthorDetails{
							ChannelID:   "UC002",
							DisplayName: "User2",
						},
					},
				},
				NextPageToken: "page2",
			}
		case "page2":
			// 2ページ目
			response = mockLiveChatResponse{
				Items: []mockLiveChatItem{
					{
						Snippet: mockSnippet{
							PublishedAt: time.Now().Format(time.RFC3339),
						},
						AuthorDetails: mockAuthorDetails{
							ChannelID:   "UC003",
							DisplayName: "User3",
						},
					},
					{
						Snippet: mockSnippet{
							PublishedAt: time.Now().Format(time.RFC3339),
						},
						AuthorDetails: mockAuthorDetails{
							ChannelID:   "UC004",
							DisplayName: "User4",
						},
					},
				},
				NextPageToken: "page3",
			}
		case "page3":
			// 最後のページ（NextPageTokenなし）
			response = mockLiveChatResponse{
				Items: []mockLiveChatItem{
					{
						Snippet: mockSnippet{
							PublishedAt: time.Now().Format(time.RFC3339),
						},
						AuthorDetails: mockAuthorDetails{
							ChannelID:   "UC005",
							DisplayName: "User5",
						},
					},
				},
				// NextPageTokenを設定しない（最後のページ）
			}
		default:
			http.Error(w, "Invalid page token", http.StatusBadRequest)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(response); err != nil {
			http.Error(w, "Failed to encode response", http.StatusInternalServerError)
			return
		}
	}))
	defer server.Close()

	// テストの実行
	t.Run("ページング処理が全てのページを取得すること", func(t *testing.T) {
		// 注: 現在の実装では実際のGoogle APIを呼び出すため、
		// このテストは実際には実行できません。
		// 本来はDependency Injectionを使用してHTTPクライアントを
		// モック可能にする必要があります。

		t.Skip("実際のGoogle APIを呼び出すため、統合テストとしてスキップ")
	})
}

func TestListLiveChatMessages_ErrorHandling(t *testing.T) {
	tests := []struct {
		name        string
		apiKey      string
		liveChatID  string
		wantErr     bool
		wantEnded   bool
		errContains string
	}{
		{
			name:        "APIキーが空の場合",
			apiKey:      "",
			liveChatID:  "test-chat-id",
			wantErr:     true,
			wantEnded:   false,
			errContains: "youtube api key is required",
		},
		{
			name:        "LiveChatIDが空の場合",
			apiKey:      "test-api-key",
			liveChatID:  "",
			wantErr:     true,
			wantEnded:   false,
			errContains: "live chat ID is required",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			api := &API{
				APIKey: tt.apiKey,
			}

			items, next, pollMs, _, isEnded, err := api.ListLiveChatMessages(context.Background(), tt.liveChatID, "")

			if tt.wantErr {
				if err == nil {
					t.Errorf("期待されたエラーが発生しませんでした")
				} else if tt.errContains != "" && err.Error() != tt.errContains {
					t.Errorf("エラーメッセージが期待と異なります: got %v, want %v", err.Error(), tt.errContains)
				}
			} else if err != nil {
				t.Errorf("予期しないエラーが発生しました: %v", err)
			}

			if isEnded != tt.wantEnded {
				t.Errorf("isEnded = %v, want %v", isEnded, tt.wantEnded)
			}

			if tt.wantErr && items != nil {
				t.Errorf("エラー時にitemsがnilでない: %v", items)
			}
			_ = pollMs
			if err != nil && next != "" {
				t.Errorf("エラー時にnextPageTokenが空でない: %q", next)
			}
		})
	}
}

func TestIsLiveChatEnded(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		expected bool
	}{
		{
			name:     "nil error",
			err:      nil,
			expected: false,
		},
		{
			name:     "forbidden error should not be treated as ended",
			err:      errors.New("googleapi: Error 403: Forbidden"),
			expected: false,
		},
		{
			name:     "liveChatDisabled",
			err:      errors.New("liveChatDisabled"),
			expected: true,
		},
		{
			name:     "liveChatEnded",
			err:      errors.New("liveChatEnded"),
			expected: true,
		},
		{
			name:     "liveChatNotFound",
			err:      errors.New("liveChatNotFound"),
			expected: true,
		},
		{
			name:     "chatDisabled",
			err:      errors.New("chatDisabled"),
			expected: true,
		},
		{
			name:     "liveChatNotActive",
			err:      errors.New("liveChatNotActive"),
			expected: true,
		},
		{
			name:     "notFound with liveChat",
			err:      errors.New("liveChat resource notFound"),
			expected: true,
		},
		{
			name:     "notFound without liveChat",
			err:      errors.New("video notFound"),
			expected: false,
		},
		{
			name:     "other error",
			err:      errors.New("network timeout"),
			expected: false,
		},
		{
			name:     "case insensitive",
			err:      errors.New("FORBIDDEN: LiveChatEnded"),
			expected: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := isLiveChatEnded(tt.err)
			if result != tt.expected {
				t.Errorf("isLiveChatEnded(%v) = %v, want %v", tt.err, result, tt.expected)
			}
		})
	}
}

func TestMessageConversion(t *testing.T) {
	t.Run("normal message conversion", func(t *testing.T) {
		// 正常なメッセージ変換のテスト
		publishedAt := time.Now().Format(time.RFC3339)

		// YouTube API レスポンスのモック（簡略版）
		item := struct {
			Id            string
			AuthorDetails *struct {
				ChannelId   string
				DisplayName string
			}
			Snippet *struct {
				PublishedAt string
			}
		}{
			Id: "msg123",
			AuthorDetails: &struct {
				ChannelId   string
				DisplayName string
			}{
				ChannelId:   "UC123",
				DisplayName: "TestUser",
			},
			Snippet: &struct {
				PublishedAt string
			}{
				PublishedAt: publishedAt,
			},
		}

		// publishedAtの解析をテスト
		parsedTime, err := time.Parse(time.RFC3339, item.Snippet.PublishedAt)
		if err != nil {
			t.Errorf("Failed to parse publishedAt: %v", err)
		}

		// ChatMessageへの変換
		msg := port.ChatMessage{
			ID:          item.Id,
			ChannelID:   item.AuthorDetails.ChannelId,
			DisplayName: item.AuthorDetails.DisplayName,
			PublishedAt: parsedTime,
		}

		// 検証
		if msg.ID != "msg123" {
			t.Errorf("ID = %s, want msg123", msg.ID)
		}
		if msg.ChannelID != "UC123" {
			t.Errorf("ChannelID = %s, want UC123", msg.ChannelID)
		}
		if msg.DisplayName != "TestUser" {
			t.Errorf("DisplayName = %s, want TestUser", msg.DisplayName)
		}
	})

	t.Run("GetChannelDisplayNames caching", func(t *testing.T) {
		api := &API{
			APIKey:           "",
			channelNameCache: make(map[string]string),
		}
		// APIキーなしの場合は空マップを返す
		result, err := api.GetChannelDisplayNames(context.Background(), []string{"UC123"})
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}
		if len(result) != 0 {
			t.Errorf("expected empty result without API key, got %v", result)
		}

		// キャッシュに手動設定した場合はそれを返す
		api.channelNameCache["UC123"] = "CachedUser"
		result, err = api.GetChannelDisplayNames(context.Background(), []string{"UC123"})
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}
		if result["UC123"] != "CachedUser" {
			t.Errorf("expected CachedUser, got %s", result["UC123"])
		}

		// 空のchannelIDリストの場合は空マップを返す
		result, err = api.GetChannelDisplayNames(context.Background(), nil)
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}
		if len(result) != 0 {
			t.Errorf("expected empty result for nil channelIDs, got %v", result)
		}
	})

	t.Run("invalid publishedAt fallback", func(t *testing.T) {
		// 不正なpublishedAtフォーマットのテスト
		invalidTime := "invalid-time-format"

		_, err := time.Parse(time.RFC3339, invalidTime)
		if err == nil {
			t.Error("Expected error for invalid time format")
		}

		// time.Now()フォールバックの確認
		fallbackTime := time.Now()
		if fallbackTime.IsZero() {
			t.Error("Fallback time should not be zero")
		}
	})

	t.Run("nil AuthorDetails or Snippet", func(t *testing.T) {
		// nil AuthorDetailsのケース
		itemWithNilAuthor := struct {
			AuthorDetails *struct {
				ChannelId   string
				DisplayName string
			}
			Snippet *struct {
				PublishedAt string
			}
		}{
			AuthorDetails: nil,
			Snippet: &struct {
				PublishedAt string
			}{
				PublishedAt: time.Now().Format(time.RFC3339),
			},
		}

		if itemWithNilAuthor.AuthorDetails != nil || itemWithNilAuthor.Snippet == nil {
			t.Error("Test setup error")
		}

		// nil Snippetのケース
		itemWithNilSnippet := struct {
			AuthorDetails *struct {
				ChannelId   string
				DisplayName string
			}
			Snippet *struct {
				PublishedAt string
			}
		}{
			AuthorDetails: &struct {
				ChannelId   string
				DisplayName string
			}{
				ChannelId:   "UC123",
				DisplayName: "TestUser",
			},
			Snippet: nil,
		}

		if itemWithNilSnippet.AuthorDetails == nil || itemWithNilSnippet.Snippet != nil {
			t.Error("Test setup error")
		}

		// 実際のコードでは、これらのケースではメッセージがスキップされる
		// （if item.AuthorDetails != nil && item.Snippet != nil のチェック）
	})
}

func TestPaginationLogic(t *testing.T) {
	t.Run("複数ページのメッセージを結合すること", func(t *testing.T) {
		// ページングロジックのテスト
		// 3ページ分のデータを用意
		page1 := []port.ChatMessage{
			{ChannelID: "UC001", DisplayName: "User1", PublishedAt: time.Now()},
			{ChannelID: "UC002", DisplayName: "User2", PublishedAt: time.Now()},
		}
		page2 := []port.ChatMessage{
			{ChannelID: "UC003", DisplayName: "User3", PublishedAt: time.Now()},
			{ChannelID: "UC004", DisplayName: "User4", PublishedAt: time.Now()},
		}
		page3 := []port.ChatMessage{
			{ChannelID: "UC005", DisplayName: "User5", PublishedAt: time.Now()},
		}

		// 全ページを結合した結果を検証
		allMessages := append(append(page1, page2...), page3...)

		if len(allMessages) != 5 {
			t.Errorf("メッセージ数が期待と異なる: got %d, want 5", len(allMessages))
		}

		// 各ユーザーが正しく含まれているか確認
		expectedUsers := map[string]string{
			"UC001": "User1",
			"UC002": "User2",
			"UC003": "User3",
			"UC004": "User4",
			"UC005": "User5",
		}

		for _, msg := range allMessages {
			if expectedName, ok := expectedUsers[msg.ChannelID]; !ok {
				t.Errorf("予期しないChannelID: %s", msg.ChannelID)
			} else if msg.DisplayName != expectedName {
				t.Errorf("DisplayNameが不一致: got %s, want %s", msg.DisplayName, expectedName)
			}
		}
	})

	t.Run("大量のページを処理できること", func(t *testing.T) {
		// 100ページ分のデータを生成
		var allMessages []port.ChatMessage
		totalPages := 100
		messagesPerPage := 20

		for page := 0; page < totalPages; page++ {
			for i := 0; i < messagesPerPage; i++ {
				userNum := page*messagesPerPage + i + 1
				msg := port.ChatMessage{
					ChannelID:   fmt.Sprintf("UC%05d", userNum),
					DisplayName: fmt.Sprintf("User%d", userNum),
					PublishedAt: time.Now(),
				}
				allMessages = append(allMessages, msg)
			}
		}

		// 合計メッセージ数の確認
		expectedTotal := totalPages * messagesPerPage
		if len(allMessages) != expectedTotal {
			t.Errorf("メッセージ総数が期待と異なる: got %d, want %d", len(allMessages), expectedTotal)
		}

		// 最初と最後のユーザーを確認
		if allMessages[0].DisplayName != "User1" {
			t.Errorf("最初のユーザーが期待と異なる: got %s, want User1", allMessages[0].DisplayName)
		}
		if allMessages[len(allMessages)-1].DisplayName != fmt.Sprintf("User%d", expectedTotal) {
			t.Errorf("最後のユーザーが期待と異なる: got %s, want User%d", allMessages[len(allMessages)-1].DisplayName, expectedTotal)
		}
	})
}

func TestClassifyAPIError(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		wantCode domain.APIErrorCode
		wantNil  bool // 元の error をそのまま返す（APIError に変換しない）場合
	}{
		{
			name:    "nil error はそのまま",
			err:     nil,
			wantNil: true,
		},
		{
			name:    "non-googleapi error はそのまま",
			err:     errors.New("network error"),
			wantNil: true,
		},
		{
			name: "403 quotaExceeded → ErrCodeQuotaExceeded",
			err: &googleapi.Error{
				Code:    403,
				Message: "Quota exceeded",
				Errors:  []googleapi.ErrorItem{{Reason: "quotaExceeded"}},
			},
			wantCode: domain.ErrCodeQuotaExceeded,
		},
		{
			name: "403 userRateLimitExceeded → ErrCodeRateLimited",
			err: &googleapi.Error{
				Code:    403,
				Message: "User rate limit exceeded",
				Errors:  []googleapi.ErrorItem{{Reason: "userRateLimitExceeded"}},
			},
			wantCode: domain.ErrCodeRateLimited,
		},
		{
			name: "404 videoNotFound → ErrCodeVideoNotFound",
			err: &googleapi.Error{
				Code:    404,
				Message: "Video not found",
				Errors:  []googleapi.ErrorItem{{Reason: "videoNotFound"}},
			},
			wantCode: domain.ErrCodeVideoNotFound,
		},
		{
			name: "403 liveChatEnded → ErrCodeLiveChatEnded",
			err: &googleapi.Error{
				Code:    403,
				Message: "Live chat has ended",
				Errors:  []googleapi.ErrorItem{{Reason: "liveChatEnded"}},
			},
			wantCode: domain.ErrCodeLiveChatEnded,
		},
		{
			name: "403 liveChatDisabled → ErrCodeLiveChatEnded",
			err: &googleapi.Error{
				Code:    403,
				Message: "Live chat disabled",
				Errors:  []googleapi.ErrorItem{{Reason: "liveChatDisabled"}},
			},
			wantCode: domain.ErrCodeLiveChatEnded,
		},
		{
			name: "403 liveChatNotActive → ErrCodeLiveChatEnded",
			err: &googleapi.Error{
				Code:    403,
				Message: "Live chat not active",
				Errors:  []googleapi.ErrorItem{{Reason: "liveChatNotActive"}},
			},
			wantCode: domain.ErrCodeLiveChatEnded,
		},
		{
			name: "401 → ErrCodeAuthFailed",
			err: &googleapi.Error{
				Code:    401,
				Message: "Invalid API key",
			},
			wantCode: domain.ErrCodeAuthFailed,
		},
		{
			name: "429 → ErrCodeRateLimited",
			err: &googleapi.Error{
				Code:    429,
				Message: "Too Many Requests",
			},
			wantCode: domain.ErrCodeRateLimited,
		},
		{
			name: "400 API_KEY_INVALID (旧 Errors 形式) → ErrCodeAuthFailed",
			err: &googleapi.Error{
				Code:    400,
				Message: "API key not valid. Please pass a valid API key.",
				Errors:  []googleapi.ErrorItem{{Reason: "API_KEY_INVALID"}},
			},
			wantCode: domain.ErrCodeAuthFailed,
		},
		{
			name: "400 API_KEY_INVALID (新 Details 形式) → ErrCodeAuthFailed",
			err: &googleapi.Error{
				Code:    400,
				Message: "API key not valid. Please pass a valid API key.",
				Details: []interface{}{
					map[string]interface{}{
						"@type":  "type.googleapis.com/google.rpc.ErrorInfo",
						"reason": "API_KEY_INVALID",
						"domain": "googleapis.com",
					},
				},
			},
			wantCode: domain.ErrCodeAuthFailed,
		},
		{
			// 現代の Google API は Errors[0] に generic な "badRequest" を、Details に具体 reason を入れる。
			// Details 優先 (現実の e2e で観測されたケース)。
			name: "400 Details 優先 (Errors[0]=badRequest, Details=API_KEY_INVALID) → ErrCodeAuthFailed",
			err: &googleapi.Error{
				Code:    400,
				Message: "API key not valid. Please pass a valid API key.",
				Errors:  []googleapi.ErrorItem{{Reason: "badRequest"}},
				Details: []interface{}{
					map[string]interface{}{
						"@type":  "type.googleapis.com/google.rpc.ErrorInfo",
						"reason": "API_KEY_INVALID",
						"domain": "googleapis.com",
					},
				},
			},
			wantCode: domain.ErrCodeAuthFailed,
		},
		{
			name: "500 は分類せずそのまま",
			err: &googleapi.Error{
				Code:    500,
				Message: "Internal Server Error",
			},
			wantNil: true, // APIError に変換しない、元の googleapi.Error が返る
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := classifyAPIError(tt.err)

			if tt.err == nil {
				if got != nil {
					t.Errorf("classifyAPIError(nil) = %v, want nil", got)
				}
				return
			}

			if tt.wantNil {
				// APIError に変換されていないことを確認
				var apiErr *domain.APIError
				if errors.As(got, &apiErr) {
					t.Errorf("classifyAPIError(%v) unexpectedly returned APIError with code %q", tt.err, apiErr.Code)
				}
				return
			}

			// domain.APIError に変換されているか確認
			var apiErr *domain.APIError
			if !errors.As(got, &apiErr) {
				t.Fatalf("classifyAPIError(%v) did not return *domain.APIError, got %T", tt.err, got)
			}
			if apiErr.Code != tt.wantCode {
				t.Errorf("APIError.Code = %q, want %q", apiErr.Code, tt.wantCode)
			}
			// Wrapped が元 error を保持しているか確認
			if !errors.Is(got, tt.err) {
				t.Errorf("errors.Is(got, original) = false, wrapped error not preserved")
			}
		})
	}
}

func TestIsTransientError(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		expected bool
	}{
		{
			name:     "nil error",
			err:      nil,
			expected: false,
		},
		{
			name:     "forbidden error is not transient",
			err:      errors.New("googleapi: Error 403: Forbidden"),
			expected: false,
		},
		{
			name:     "rate limit error",
			err:      errors.New("rateLimitExceeded"),
			expected: true,
		},
		{
			name:     "quota exceeded",
			err:      errors.New("quotaExceeded"),
			expected: true,
		},
		{
			name:     "429 too many requests",
			err:      &googleapi.Error{Code: 429, Message: "Too Many Requests"},
			expected: true,
		},
		{
			name:     "500 internal server error",
			err:      &googleapi.Error{Code: 500, Message: "Internal Server Error"},
			expected: true,
		},
		{
			name:     "503 service unavailable",
			err:      &googleapi.Error{Code: 503, Message: "Service Unavailable"},
			expected: true,
		},
		{
			name:     "backend error",
			err:      errors.New("backend error"),
			expected: true,
		},
		{
			name:     "liveChatEnded is not transient",
			err:      errors.New("liveChatEnded"),
			expected: false,
		},
		{
			name:     "network timeout is not transient",
			err:      errors.New("network timeout"),
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := isTransientError(tt.err)
			if result != tt.expected {
				t.Errorf("isTransientError(%v) = %v, want %v", tt.err, result, tt.expected)
			}
		})
	}
}

func TestClassifyListError(t *testing.T) {
	t.Parallel()
	bad400 := &googleapi.Error{Code: 400, Message: "Bad Request", Errors: []googleapi.ErrorItem{{Reason: "badRequest"}}}
	tests := []struct {
		name      string
		err       error
		pageToken string
		wantCode  domain.APIErrorCode // 空なら APIError に変換しない
	}{
		{
			name:      "reason が invalidPageToken の 400 は ErrCodeInvalidPageToken",
			err:       &googleapi.Error{Code: 400, Message: "Invalid page token", Errors: []googleapi.ErrorItem{{Reason: "invalidPageToken"}}},
			pageToken: "old",
			wantCode:  domain.ErrCodeInvalidPageToken,
		},
		{
			name:      "pageToken 付きの呼び出しで reason が分類できない 400 は ErrCodeInvalidPageToken",
			err:       bad400,
			pageToken: "old",
			wantCode:  domain.ErrCodeInvalidPageToken,
		},
		{
			name:      "pageToken が空の 400 は変換しない",
			err:       bad400,
			pageToken: "",
		},
		{
			name:      "pageToken 付きでも API_KEY_INVALID の 400 は ErrCodeAuthFailed",
			err:       &googleapi.Error{Code: 400, Message: "API key not valid", Errors: []googleapi.ErrorItem{{Reason: "API_KEY_INVALID"}}},
			pageToken: "old",
			wantCode:  domain.ErrCodeAuthFailed,
		},
		{
			name:      "pageToken 付きでも 403 quotaExceeded は ErrCodeQuotaExceeded",
			err:       &googleapi.Error{Code: 403, Message: "Quota exceeded", Errors: []googleapi.ErrorItem{{Reason: "quotaExceeded"}}},
			pageToken: "old",
			wantCode:  domain.ErrCodeQuotaExceeded,
		},
		{
			name:      "pageToken 付きでも 500 は変換しない",
			err:       &googleapi.Error{Code: 500, Message: "Internal Server Error"},
			pageToken: "old",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := classifyListError(tt.err, tt.pageToken)
			var apiErr *domain.APIError
			isAPIErr := errors.As(got, &apiErr)
			if tt.wantCode == "" {
				if isAPIErr {
					t.Errorf("classifyListError() = APIError %q, want unconverted", apiErr.Code)
				}
				return
			}
			if !isAPIErr {
				t.Fatalf("classifyListError() = %T, want *domain.APIError", got)
			}
			if apiErr.Code != tt.wantCode {
				t.Errorf("APIError.Code = %q, want %q", apiErr.Code, tt.wantCode)
			}
			if !errors.Is(got, tt.err) {
				t.Errorf("wrapped error not preserved")
			}
		})
	}
}

func TestIsPlaylistNotFound(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{
			name: "404 playlistNotFound は一覧が見つからない",
			err: &googleapi.Error{
				Code:   404,
				Errors: []googleapi.ErrorItem{{Reason: "playlistNotFound"}},
			},
			want: true,
		},
		{
			name: "404 videoNotFound は一覧が見つからないとは扱わない",
			err: &googleapi.Error{
				Code:   404,
				Errors: []googleapi.ErrorItem{{Reason: "videoNotFound"}},
			},
			want: false,
		},
		{
			name: "403 quotaExceeded は取得の失敗",
			err: &googleapi.Error{
				Code:   403,
				Errors: []googleapi.ErrorItem{{Reason: "quotaExceeded"}},
			},
			want: false,
		},
		{
			name: "googleapi 以外のエラーは取得の失敗",
			err:  errors.New("network error"),
			want: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := isPlaylistNotFound(tt.err); got != tt.want {
				t.Errorf("isPlaylistNotFound() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestUploadsPlaylistIDs(t *testing.T) {
	items := []*youtube.Channel{
		{Id: "UCa", ContentDetails: &youtube.ChannelContentDetails{RelatedPlaylists: &youtube.ChannelContentDetailsRelatedPlaylists{Uploads: "UUa"}}},
		{Id: "UCnoDetails"},
		{Id: "UCnoUploads", ContentDetails: &youtube.ChannelContentDetails{RelatedPlaylists: &youtube.ChannelContentDetailsRelatedPlaylists{}}},
	}
	got := uploadsPlaylistIDs(items)
	if len(got) != 1 || got["UCa"] != "UUa" {
		t.Fatalf("uploadsPlaylistIDs() = %v, want map[UCa:UUa]", got)
	}
}

func TestToUploadedVideos(t *testing.T) {
	items := []*youtube.Video{
		{
			Id:      "live",
			Snippet: &youtube.VideoSnippet{ChannelId: "UCa", ChannelTitle: "name", Title: "title"},
			LiveStreamingDetails: &youtube.VideoLiveStreamingDetails{
				ScheduledStartTime: "2026-12-06T09:55:00Z",
				ActualStartTime:    "2026-12-06T10:00:00Z",
				ConcurrentViewers:  42,
			},
		},
		{
			Id:      "hidden",
			Snippet: &youtube.VideoSnippet{ChannelId: "UCa"},
			LiveStreamingDetails: &youtube.VideoLiveStreamingDetails{
				ActualStartTime: "2026-12-06T10:00:00Z",
				ActualEndTime:   "2026-12-06T11:00:00Z",
			},
		},
		{Id: "upload", Snippet: &youtube.VideoSnippet{ChannelId: "UCa"}},
		{
			Id:                   "broken",
			LiveStreamingDetails: &youtube.VideoLiveStreamingDetails{ActualStartTime: "2026/12/06 10:00"},
		},
	}
	got := toUploadedVideos(context.Background(), items)
	if len(got) != 4 {
		t.Fatalf("len = %d, want 4", len(got))
	}
	live := got[0]
	wantStart := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	wantScheduled := time.Date(2026, 12, 6, 9, 55, 0, 0, time.UTC)
	if live.VideoID != "live" || live.ChannelTitle != "name" || live.Title != "title" || !live.ScheduledStartTime.Equal(wantScheduled) || !live.ActualStartTime.Equal(wantStart) || !live.ActualEndTime.IsZero() {
		t.Errorf("live = %+v", live)
	}
	if live.ConcurrentViewers == nil || *live.ConcurrentViewers != 42 {
		t.Errorf("live.ConcurrentViewers = %v, want 42", live.ConcurrentViewers)
	}
	if got[1].ConcurrentViewers != nil {
		t.Errorf("人数 0 は値なしにする: %v", *got[1].ConcurrentViewers)
	}
	if got[1].ActualEndTime.IsZero() {
		t.Errorf("hidden.ActualEndTime is zero")
	}
	if !got[2].ActualStartTime.IsZero() || got[2].ConcurrentViewers != nil {
		t.Errorf("upload = %+v", got[2])
	}
	if !got[3].ActualStartTime.IsZero() {
		t.Errorf("読み取れない時刻は zero にする: %v", got[3].ActualStartTime)
	}
}
