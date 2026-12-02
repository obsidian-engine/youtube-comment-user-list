package usecase_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/adapter/memory"
	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/domain"
	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/port"
	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/usecase"
	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/usecase/snapshot"
)

// fakeYTRejectToken は pageToken 付きの呼び出しに errWithToken を返し、空の pageToken では items を返す
type fakeYTRejectToken struct {
	fakeYTWithToken
	errWithToken error
	calls        []string
}

func (f *fakeYTRejectToken) ListLiveChatMessages(ctx context.Context, liveChatID string, pageToken string) ([]port.ChatMessage, string, int64, int, bool, error) {
	f.calls = append(f.calls, pageToken)
	if pageToken != "" {
		return nil, "", 0, 0, false, f.errWithToken
	}
	return f.items, "fresh", 1500, 0, false, nil
}

func TestPull_SavedPageToken(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 2, 20, 0, 0, 0, time.UTC)
	tests := []struct {
		name      string
		err       error
		wantErr   bool
		wantCalls []string
		wantToken string
		wantUsers int
	}{
		{
			name:      "YouTube が保存済みの位置を受け付けないとき、最新の位置から読み直す",
			err:       &domain.APIError{Code: domain.ErrCodeInvalidPageToken, Message: "bad token"},
			wantCalls: []string{"old", ""},
			wantToken: "fresh",
			wantUsers: 1,
		},
		{
			name:      "使用枠の超過では位置を捨てず、次の取得で同じ位置から読む",
			err:       &domain.APIError{Code: domain.ErrCodeQuotaExceeded, Message: "quota"},
			wantErr:   true,
			wantCalls: []string{"old"},
			wantToken: "old",
			wantUsers: 0,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			users := memory.NewUserRepo()
			state := memory.NewStateRepo()
			yt := &fakeYTRejectToken{
				fakeYTWithToken: fakeYTWithToken{items: []port.ChatMessage{{ID: "m1", ChannelID: "ch1", DisplayName: "Alice", PublishedAt: now}}},
				errWithToken:    tt.err,
			}
			if err := state.Set(ctx, domain.LiveState{Status: domain.StatusActive, LiveChatID: "lc1", NextPageToken: "old"}); err != nil {
				t.Fatalf("state set error: %v", err)
			}
			uc := &usecase.Pull{YT: yt, Users: users, Comments: memory.NewCommentRepo(), State: state, Clock: &fakeClock{now: now}, Snap: &snapshot.NopCoordinator{}}

			_, err := uc.Execute(ctx)

			if gotErr := err != nil; gotErr != tt.wantErr {
				t.Fatalf("Execute() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr && !errors.Is(err, tt.err) {
				t.Errorf("Execute() error = %v, want wrapping %v", err, tt.err)
			}
			if !slices.Equal(yt.calls, tt.wantCalls) {
				t.Errorf("pageToken calls = %q, want %q", yt.calls, tt.wantCalls)
			}
			cur, _ := state.Get(ctx)
			if cur.NextPageToken != tt.wantToken {
				t.Errorf("NextPageToken = %q, want %q", cur.NextPageToken, tt.wantToken)
			}
			if got := users.Count(); got != tt.wantUsers {
				t.Errorf("users = %d, want %d", got, tt.wantUsers)
			}
		})
	}
}
