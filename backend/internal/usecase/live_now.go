package usecase

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/adapter/logging"
	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/domain"
	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/port"
)

// ErrLiveNowUnavailable は、フラグを設定した視聴者を 1 人も確認できなかったことを表す。
// YouTube の個々のエラーを包むと、入口が鍵の誤りを 401 として返し、画面がツールの認証の失敗と区別できなくなるため、包まずに返す。
var ErrLiveNowUnavailable = errors.New("live_now: no channel could be checked")

// ErrLiveNowTargetsUnavailable は、フラグの一覧を保存先から読めなかったことを表す。入口が YouTube の失敗と分けて返すため、他と別のエラーにする。
var ErrLiveNowTargetsUnavailable = errors.New("live_now: flagged channels could not be loaded")

const (
	// YouTube Data API の channels.list と videos.list が 1 回に受け付ける ID の上限。
	liveNowBatchSize = 50
	// 配信中の動画はアップロード一覧の先頭付近に並ぶ前提で、取得する本数を 5 本にする。本数を増やすと詳細の取得の回数 (消費する unit) が増える。
	// 予約枠を作った後に 5 本以上を投稿したチャンネルでは、配信中の動画が 6 本目以降に並び、配信していない人に分類される。
	liveNowRecentCount = 5
	// アップロード一覧は 1 人 1 回ずつ呼ぶため、人数が多いと時間がかかる。同時に呼ぶ数を 10 に抑え、ポーリングと bot と共有する接続への負荷を抑える。
	liveNowConcurrency = 10
)

// LiveStream は配信中の配信 1 件を表す。
type LiveStream struct {
	ChannelID         string
	ChannelName       string
	VideoID           string
	Title             string
	StartedAt         time.Time
	ConcurrentViewers *uint64
}

// LiveNowOutput は配信中の配信の一覧と、確認できなかった人の人数を表す。
type LiveNowOutput struct {
	Streams          []LiveStream
	UnconfirmedCount int
}

// LiveNow はフラグを設定した視聴者のうち、今配信している人の配信を YouTube から探す。
type LiveNow struct {
	Targets port.ReplyTargetStore
	YouTube port.YouTubeUploadsPort
	Clock   port.Clock
}

// channelUploads は 1 人分のアップロード一覧の取得の結果を表す。
type channelUploads struct {
	checked  bool
	videoIDs []string
}

// List は配信中の配信をフラグの一覧の順に返す。返すエラーは次の 3 種類。
//   - フラグの一覧を読めない: ErrLiveNowTargetsUnavailable を包む
//   - YouTube API の 1 日の上限を超えた: 上限の超過の domain.APIError を包む
//   - 1 人も確認できなかった: ErrLiveNowUnavailable
func (uc *LiveNow) List(ctx context.Context) (LiveNowOutput, error) {
	doc, _, err := uc.Targets.Load(ctx)
	if err != nil {
		return LiveNowOutput{}, fmt.Errorf("%w: %w", ErrLiveNowTargetsUnavailable, err)
	}
	channelIDs := make([]string, len(doc.Targets))
	for i, t := range doc.Targets {
		channelIDs[i] = t.ChannelID
	}
	if len(channelIDs) == 0 {
		return LiveNowOutput{Streams: []LiveStream{}}, nil
	}

	playlists, err := uc.fetchPlaylistIDs(ctx, channelIDs)
	if err != nil {
		return LiveNowOutput{}, err
	}
	uploads, err := uc.fetchUploads(ctx, channelIDs, playlists)
	if err != nil {
		return LiveNowOutput{}, err
	}
	// 画面が要求を中断した後に、詳細の取得で unit を消費しない
	if err := ctx.Err(); err != nil {
		return LiveNowOutput{}, err
	}
	videos, failedVideos, err := uc.fetchVideos(ctx, uploads)
	if err != nil {
		return LiveNowOutput{}, err
	}
	return classifyLiveNow(ctx, uc.Clock.Now(), channelIDs, uploads, videos, failedVideos)
}

func (uc *LiveNow) fetchPlaylistIDs(ctx context.Context, channelIDs []string) (map[string]string, error) {
	playlists := make(map[string]string, len(channelIDs))
	for start := 0; start < len(channelIDs); start += liveNowBatchSize {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		batch := channelIDs[start:min(start+liveNowBatchSize, len(channelIDs))]
		got, err := uc.YouTube.GetUploadsPlaylistIDs(ctx, batch)
		if isQuotaExceeded(err) {
			return nil, fmt.Errorf("live_now_get_playlists: %w", err)
		}
		if err != nil {
			logging.Log(ctx, "warn", "LIVE_NOW", "unconfirmed channels %v: get uploads playlist: %v", batch, err)
			continue
		}
		for _, channelID := range batch {
			playlistID, ok := got[channelID]
			if !ok {
				logging.Log(ctx, "warn", "LIVE_NOW", "unconfirmed channel %s: no uploads playlist in response", channelID)
				continue
			}
			playlists[channelID] = playlistID
		}
	}
	return playlists, nil
}

func (uc *LiveNow) fetchUploads(ctx context.Context, channelIDs []string, playlists map[string]string) ([]channelUploads, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	results := make([]channelUploads, len(channelIDs))
	slots := make(chan struct{}, liveNowConcurrency)
	var (
		wg        sync.WaitGroup
		quotaOnce sync.Once
		quotaErr  error
	)
	for i, channelID := range channelIDs {
		playlistID, ok := playlists[channelID]
		if !ok {
			continue
		}
		wg.Go(func() {
			select {
			case slots <- struct{}{}:
			case <-ctx.Done():
				return
			}
			defer func() { <-slots }()
			if ctx.Err() != nil {
				return
			}
			ids, err := uc.YouTube.ListUploadVideoIDs(ctx, playlistID, liveNowRecentCount)
			if err == nil {
				results[i] = channelUploads{checked: true, videoIDs: ids}
				return
			}
			if isQuotaExceeded(err) {
				quotaOnce.Do(func() {
					quotaErr = err
					cancel()
				})
				return
			}
			// 上限の超過か画面の中断で止めた取得は、確認できなかった人としてログに記録しない
			if ctx.Err() != nil {
				return
			}
			logging.Log(ctx, "warn", "LIVE_NOW", "unconfirmed channel %s: list uploads: %v", channelID, err)
		})
	}
	wg.Wait()
	if quotaErr != nil {
		return nil, fmt.Errorf("live_now_list_uploads: %w", quotaErr)
	}
	return results, nil
}

// fetchVideos は動画 ID をフラグの一覧の順、同じ人の中はアップロード一覧の順に並べてから 50 件ずつ取得する。
func (uc *LiveNow) fetchVideos(ctx context.Context, uploads []channelUploads) (map[string]port.UploadedVideo, map[string]bool, error) {
	var videoIDs []string
	for _, u := range uploads {
		videoIDs = append(videoIDs, u.videoIDs...)
	}
	videos := make(map[string]port.UploadedVideo, len(videoIDs))
	failed := make(map[string]bool)
	for start := 0; start < len(videoIDs); start += liveNowBatchSize {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		batch := videoIDs[start:min(start+liveNowBatchSize, len(videoIDs))]
		got, err := uc.YouTube.GetUploadedVideos(ctx, batch)
		if isQuotaExceeded(err) {
			return nil, nil, fmt.Errorf("live_now_get_videos: %w", err)
		}
		if err != nil {
			logging.Log(ctx, "warn", "LIVE_NOW", "get video details (%d videos): %v", len(batch), err)
			for _, id := range batch {
				failed[id] = true
			}
			continue
		}
		for _, v := range got {
			videos[v.VideoID] = v
		}
	}
	return videos, failed, nil
}

func classifyLiveNow(ctx context.Context, now time.Time, channelIDs []string, uploads []channelUploads, videos map[string]port.UploadedVideo, failedVideos map[string]bool) (LiveNowOutput, error) {
	out := LiveNowOutput{Streams: []LiveStream{}}
	confirmed := 0
	for i, channelID := range channelIDs {
		u := uploads[i]
		if !u.checked {
			out.UnconfirmedCount++
			continue
		}
		live, hasFailedVideo := false, false
		for _, id := range u.videoIDs {
			if failedVideos[id] {
				hasFailedVideo = true
				continue
			}
			v, ok := videos[id]
			if !ok || !isLiveNow(v, now) {
				continue
			}
			live = true
			out.Streams = append(out.Streams, LiveStream{
				ChannelID:         channelID,
				ChannelName:       v.ChannelTitle,
				VideoID:           v.VideoID,
				Title:             v.Title,
				StartedAt:         v.ActualStartTime,
				ConcurrentViewers: v.ConcurrentViewers,
			})
		}
		// 配信中を 1 本でも確認できた人は、詳細を取得できなかった動画があっても、確認できなかった人の人数に含めない
		if !live && hasFailedVideo {
			logging.Log(ctx, "warn", "LIVE_NOW", "unconfirmed channel %s: video details unavailable", channelID)
			out.UnconfirmedCount++
			continue
		}
		confirmed++
	}
	if confirmed == 0 && out.UnconfirmedCount > 0 {
		return LiveNowOutput{}, ErrLiveNowUnavailable
	}
	return out, nil
}

// isLiveNow は開始済みで未終了の動画を配信中と判定する。開始済みかは予約の監視と同じ IsLiveNotStarted で判定し、
// 予定の開始時刻より前に実際の開始時刻が設定されるプレミア公開やテスト配信を配信中に含めない。
func isLiveNow(v port.UploadedVideo, now time.Time) bool {
	started := !IsLiveNotStarted(port.VideoLiveDetails{ScheduledStartTime: v.ScheduledStartTime, ActualStartTime: v.ActualStartTime}, now)
	return started && v.ActualEndTime.IsZero()
}

// isQuotaExceeded は 1 日の上限の超過だけを判定する。短い時間に呼び過ぎたエラーは、その人だけの失敗として扱う。
func isQuotaExceeded(err error) bool {
	var apiErr *domain.APIError
	return errors.As(err, &apiErr) && apiErr.Code == domain.ErrCodeQuotaExceeded
}
