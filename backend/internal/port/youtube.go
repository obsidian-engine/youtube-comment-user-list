package port

import (
	"context"
	"time"
)

// ChatMessage は YouTube Live Chat のメッセージの最小情報です。
type ChatMessage struct {
	ID          string // メッセージID（重複チェック用）
	ChannelID   string
	DisplayName string
	Message     string // コメント本文
	PublishedAt time.Time
	// PublishedAtUnknown は YouTube の投稿時刻を読み取れず、取得時刻で PublishedAt を埋めたことを表す。
	PublishedAtUnknown bool
}

// VideoMeta は videos.list から取得した動画メタデータです。
type VideoMeta struct {
	LiveChatID   string
	Title        string
	ChannelTitle string
}

// VideoLiveDetails は予約監視に必要な liveStreamingDetails の情報です。
type VideoLiveDetails struct {
	LiveChatID         string // activeLiveChatId (チャット未開なら空)
	Title              string
	ChannelTitle       string
	ScheduledStartTime time.Time // liveStreamingDetails.scheduledStartTime (未指定なら zero)
	ActualStartTime    time.Time // liveStreamingDetails.actualStartTime (未開始なら zero)
	IsLiveContent      bool      // liveStreamingDetails != nil なら true
}

// UploadedVideo はアップロード一覧の動画のうち、配信中かどうかの判定と一覧の表示に使う項目を表します。
type UploadedVideo struct {
	VideoID            string
	ChannelTitle       string
	Title              string
	ScheduledStartTime time.Time // liveStreamingDetails.scheduledStartTime (未指定なら zero)
	ActualStartTime    time.Time // liveStreamingDetails.actualStartTime (未開始なら zero)
	ActualEndTime      time.Time // liveStreamingDetails.actualEndTime (未終了なら zero)
	ConcurrentViewers  *uint64   // 人数を非公開にした配信と 0 人の配信は YouTube の応答で区別できないため、どちらも nil
}

// YouTubeUploadsPort はチャンネルのアップロード一覧から配信中の動画を探す YouTube API 呼び出しを抽象化します。
// どの操作も YouTube を 1 回だけ呼びます。ID は 50 件以下で渡します。
type YouTubeUploadsPort interface {
	// チャンネルIDからアップロード一覧のIDを一括取得します。該当するチャンネルが無いIDはマップに含まれません。
	GetUploadsPlaylistIDs(ctx context.Context, channelIDs []string) (map[string]string, error)
	// アップロード一覧の新しい順に、最大 maxResults 件の動画IDを返します。一覧が見つからないときは 0 件と nil を返します。
	ListUploadVideoIDs(ctx context.Context, playlistID string, maxResults int64) ([]string, error)
	// 動画IDから動画の詳細を一括取得します。削除か非公開の動画は結果に含まれません。
	GetUploadedVideos(ctx context.Context, videoIDs []string) ([]UploadedVideo, error)
}

// YouTubePort は YouTube API 呼び出しを抽象化します。
type YouTubePort interface {
	// 指定 videoID の activeLiveChatId と動画メタデータを取得します。
	GetActiveLiveChatID(ctx context.Context, videoID string) (VideoMeta, error)
	// liveChatId のメッセージを取得します。ページング対応のため、pageToken を受け取り、nextPageToken を返します。
	// 配信終了検知は isEnded で返します。
	ListLiveChatMessages(ctx context.Context, liveChatID string, pageToken string) (items []ChatMessage, nextPageToken string, pollingIntervalMillis int64, skippedCount int, isEnded bool, err error)
	// チャンネルIDからチャンネル名（snippet.title）を一括取得します。
	GetChannelDisplayNames(ctx context.Context, channelIDs []string) (map[string]string, error)
	// チャンネルIDからハンドル（@username, snippet.customUrl）を一括取得します。
	// ハンドルが存在しないチャンネルはマップに含まれません。
	GetChannelHandles(ctx context.Context, channelIDs []string) (map[string]string, error)
	// 指定 videoID の liveStreamingDetails を取得します。activeLiveChatId 空でもエラーにせず返します (予約用)。
	GetVideoLiveDetails(ctx context.Context, videoID string) (VideoLiveDetails, error)
}
