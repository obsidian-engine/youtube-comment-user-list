package usecase

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/adapter/memory"
	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/domain"
	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/port"
)

// fakeUploads はチャンネル ID と動画 ID ごとに、YouTube が返す値とエラーを指定できる代役。
// アップロード一覧の ID は "PL-" + チャンネル ID にする。
type fakeUploads struct {
	mu sync.Mutex

	missingChannels map[string]bool     // チャンネルの情報の応答に含めないチャンネル
	channelErr      map[string]error    // このチャンネルを含むまとまりのチャンネルの情報の取得を失敗させる
	uploads         map[string][]string // チャンネル ID → アップロード一覧の新しい順の動画 ID
	uploadsErr      map[string]error    // チャンネル ID → アップロード一覧の取得のエラー
	videos          map[string]port.UploadedVideo
	videoErr        map[string]error // この動画を含むまとまりの詳細の取得を失敗させる

	channelCalls int
	uploadCalls  int
	videoCalls   int
	maxBatch     int
	maxResults   []int64 // アップロード一覧の取得に渡された件数の上限
}

func newFakeUploads() *fakeUploads {
	return &fakeUploads{
		missingChannels: map[string]bool{},
		channelErr:      map[string]error{},
		uploads:         map[string][]string{},
		uploadsErr:      map[string]error{},
		videos:          map[string]port.UploadedVideo{},
		videoErr:        map[string]error{},
	}
}

func (f *fakeUploads) recordBatch(n int) {
	if n > f.maxBatch {
		f.maxBatch = n
	}
}

func (f *fakeUploads) GetUploadsPlaylistIDs(_ context.Context, channelIDs []string) (map[string]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.channelCalls++
	f.recordBatch(len(channelIDs))
	for _, id := range channelIDs {
		if err := f.channelErr[id]; err != nil {
			return nil, err
		}
	}
	result := map[string]string{}
	for _, id := range channelIDs {
		if !f.missingChannels[id] {
			result[id] = "PL-" + id
		}
	}
	return result, nil
}

func (f *fakeUploads) ListUploadVideoIDs(_ context.Context, playlistID string, maxResults int64) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.uploadCalls++
	f.maxResults = append(f.maxResults, maxResults)
	channelID := playlistID[len("PL-"):]
	if err := f.uploadsErr[channelID]; err != nil {
		return nil, err
	}
	ids := f.uploads[channelID]
	if int64(len(ids)) > maxResults {
		ids = ids[:maxResults]
	}
	return ids, nil
}

func (f *fakeUploads) GetUploadedVideos(_ context.Context, videoIDs []string) ([]port.UploadedVideo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.videoCalls++
	f.recordBatch(len(videoIDs))
	for _, id := range videoIDs {
		if err := f.videoErr[id]; err != nil {
			return nil, err
		}
	}
	var result []port.UploadedVideo
	for _, id := range videoIDs {
		if v, ok := f.videos[id]; ok {
			result = append(result, v)
		}
	}
	return result, nil
}

func (f *fakeUploads) totalCalls() int {
	return f.channelCalls + f.uploadCalls + f.videoCalls
}

// savesCountingStore はフラグの一覧の保存の回数を記録する。
type savesCountingStore struct {
	*memory.ReplyTargetStore
	saves int
}

func (s *savesCountingStore) Save(ctx context.Context, doc domain.ReplyTargetDoc, version int64) error {
	s.saves++
	return s.ReplyTargetStore.Save(ctx, doc, version)
}

type failingLoadStore struct {
	*memory.ReplyTargetStore
}

func (s *failingLoadStore) Load(context.Context) (domain.ReplyTargetDoc, int64, error) {
	return domain.ReplyTargetDoc{}, 0, errors.New("gcs unavailable")
}

var (
	liveNowStart = time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	liveNowNow   = liveNowStart.Add(30 * time.Minute)
)

func liveVideo(id, channelID string) port.UploadedVideo {
	return port.UploadedVideo{VideoID: id, ChannelTitle: "name-" + channelID, Title: "title-" + id, ActualStartTime: liveNowStart}
}

func endedVideo(id, channelID string) port.UploadedVideo {
	v := liveVideo(id, channelID)
	v.ActualEndTime = liveNowStart.Add(time.Hour)
	return v
}

func upcomingVideo(id, channelID string) port.UploadedVideo {
	return port.UploadedVideo{VideoID: id, Title: "title-" + id}
}

// addChannel はアップロード一覧に videos を新しい順に並べ、詳細の応答にも含める。
func (f *fakeUploads) addChannel(channelID string, videos ...port.UploadedVideo) {
	ids := make([]string, 0, len(videos))
	for _, v := range videos {
		ids = append(ids, v.VideoID)
		f.videos[v.VideoID] = v
	}
	f.uploads[channelID] = ids
}

// addFillers は配信していない人を n 人加え、各人のアップロード一覧に終了済みの動画を perChannel 本ずつ追加して、
// 加えたチャンネル ID を返す。
func (f *fakeUploads) addFillers(prefix string, n, perChannel int) []string {
	var ids []string
	for i := range n {
		channelID := fmt.Sprintf("%s%02d", prefix, i)
		var videos []port.UploadedVideo
		for j := range perChannel {
			videos = append(videos, endedVideo(fmt.Sprintf("%s-v%d", channelID, j), channelID))
		}
		f.addChannel(channelID, videos...)
		ids = append(ids, channelID)
	}
	return ids
}

func newLiveNow(t *testing.T, yt *fakeUploads, channelIDs ...string) (*LiveNow, *savesCountingStore) {
	t.Helper()
	store := &savesCountingStore{ReplyTargetStore: memory.NewReplyTargetStore()}
	doc := domain.ReplyTargetDoc{}
	for _, id := range channelIDs {
		doc.Targets = append(doc.Targets, domain.ReplyTarget{ChannelID: id})
	}
	if err := store.ReplyTargetStore.Save(context.Background(), doc, 0); err != nil {
		t.Fatal(err)
	}
	return &LiveNow{Targets: store, YouTube: yt, Clock: &fixedClock{t: liveNowNow}}, store
}

func assertNoSave(t *testing.T, store *savesCountingStore) {
	t.Helper()
	if store.saves != 0 {
		t.Fatalf("フラグの一覧を %d 回保存した", store.saves)
	}
}

func streamVideoIDs(out LiveNowOutput) []string {
	ids := make([]string, len(out.Streams))
	for i, s := range out.Streams {
		ids[i] = s.VideoID
	}
	return ids
}

func TestLiveNow_ListsOnlyStartedAndNotEndedVideos(t *testing.T) {
	yt := newFakeUploads()
	yt.addChannel("UCa", upcomingVideo("next", "UCa"), liveVideo("now", "UCa"), endedVideo("past", "UCa"))
	uc, store := newLiveNow(t, yt, "UCa")

	out, err := uc.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got := streamVideoIDs(out); len(got) != 1 || got[0] != "now" {
		t.Fatalf("streams = %v", got)
	}
	s := out.Streams[0]
	if s.ChannelID != "UCa" || s.ChannelName != "name-UCa" || s.Title != "title-now" || !s.StartedAt.Equal(liveNowStart) {
		t.Fatalf("stream = %+v", s)
	}
	if out.UnconfirmedCount != 0 {
		t.Fatalf("unconfirmed = %d", out.UnconfirmedCount)
	}
	assertNoSave(t, store)
}

func TestLiveNow_CountsUnconfirmedButNotLiveChannels(t *testing.T) {
	yt := newFakeUploads()
	// 1 つ目の詳細のまとまりを 46 本で埋め、F の 5 本を 2 つのまとまりにまたがらせる
	fillers := yt.addFillers("UCfill", 9, 5)
	fillers = append(fillers, yt.addFillers("UCone", 1, 1)...)
	yt.addChannel("UCf", liveVideo("f-live", "UCf"), endedVideo("f-1", "UCf"), endedVideo("f-2", "UCf"), endedVideo("f-3", "UCf"), endedVideo("f-fail", "UCf"))
	yt.addChannel("UCc", endedVideo("c-1", "UCc"), endedVideo("c-2", "UCc"))
	yt.uploadsErr["UCb"] = errors.New("network error")
	yt.videoErr["c-1"] = errors.New("network error")
	uc, store := newLiveNow(t, yt, append(fillers, "UCf", "UCc", "UCb")...)

	out, err := uc.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got := streamVideoIDs(out); len(got) != 1 || got[0] != "f-live" {
		t.Fatalf("streams = %v", got)
	}
	if out.UnconfirmedCount != 2 {
		t.Fatalf("unconfirmed = %d, want 2 (B と C)", out.UnconfirmedCount)
	}
	if yt.videoCalls != 2 {
		t.Fatalf("詳細の取得 = %d 回, want 2", yt.videoCalls)
	}
	if yt.maxBatch > 50 {
		t.Fatalf("1 回の呼び出しに %d 件を渡した", yt.maxBatch)
	}
	assertNoSave(t, store)
}

func TestLiveNow_ChannelWithoutVideosIsNotStreaming(t *testing.T) {
	yt := newFakeUploads()
	// D は「見つからない」を、E は 0 件の一覧を受け取る。どちらも YouTube の接続は 0 件と nil を返す
	yt.uploads["UCd"] = []string{}
	yt.uploads["UCe"] = nil
	uc, store := newLiveNow(t, yt, "UCd", "UCe")

	out, err := uc.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Streams) != 0 || out.UnconfirmedCount != 0 {
		t.Fatalf("out = %+v", out)
	}
	assertNoSave(t, store)
}

func TestLiveNow_ReturnsErrorWhenNoChannelCouldBeChecked(t *testing.T) {
	yt := newFakeUploads()
	authErr := &domain.APIError{Code: domain.ErrCodeAuthFailed, Message: "bad key"}
	yt.uploadsErr["UCx"] = authErr
	yt.uploadsErr["UCy"] = authErr
	uc, store := newLiveNow(t, yt, "UCx", "UCy")

	_, err := uc.List(context.Background())
	if !errors.Is(err, ErrLiveNowUnavailable) {
		t.Fatalf("err = %v", err)
	}
	var apiErr *domain.APIError
	if errors.As(err, &apiErr) {
		t.Fatalf("YouTube のエラーを包んだ: %v", err)
	}
	assertNoSave(t, store)
}

func TestLiveNow_ReturnsErrorWhenTargetsCannotBeLoaded(t *testing.T) {
	yt := newFakeUploads()
	uc := &LiveNow{Targets: &failingLoadStore{ReplyTargetStore: memory.NewReplyTargetStore()}, YouTube: yt, Clock: &fixedClock{t: liveNowNow}}

	_, err := uc.List(context.Background())
	if !errors.Is(err, ErrLiveNowTargetsUnavailable) {
		t.Fatalf("err = %v, want ErrLiveNowTargetsUnavailable", err)
	}
	if yt.totalCalls() != 0 {
		t.Fatalf("YouTube を %d 回呼んだ", yt.totalCalls())
	}
}

func TestLiveNow_ListsBothLiveVideosOfOneChannel(t *testing.T) {
	yt := newFakeUploads()
	yt.addChannel("UCg", liveVideo("g-1", "UCg"), liveVideo("g-2", "UCg"))
	uc, store := newLiveNow(t, yt, "UCg")

	out, err := uc.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got := streamVideoIDs(out); len(got) != 2 || got[0] != "g-1" || got[1] != "g-2" {
		t.Fatalf("streams = %v", got)
	}
	assertNoSave(t, store)
}

func TestLiveNow_DoesNotCallYouTubeWithoutTargets(t *testing.T) {
	yt := newFakeUploads()
	uc, store := newLiveNow(t, yt)

	out, err := uc.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if out.Streams == nil || len(out.Streams) != 0 || out.UnconfirmedCount != 0 {
		t.Fatalf("out = %+v", out)
	}
	if yt.totalCalls() != 0 {
		t.Fatalf("YouTube を %d 回呼んだ", yt.totalCalls())
	}
	assertNoSave(t, store)
}

func TestLiveNow_CountsChannelsWithoutUploadsPlaylistAsUnconfirmed(t *testing.T) {
	yt := newFakeUploads()
	// 1 つ目のチャンネルの情報のまとまりを 49 人と H で埋め、I が 2 つ目のまとまりに含まれるようにする
	fillers := yt.addFillers("UCfill", 49, 0)
	yt.missingChannels["UCh"] = true
	yt.channelErr["UCi"] = errors.New("network error")
	uc, store := newLiveNow(t, yt, append(fillers, "UCh", "UCi")...)

	out, err := uc.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if out.UnconfirmedCount != 2 {
		t.Fatalf("unconfirmed = %d, want 2 (H と I)", out.UnconfirmedCount)
	}
	if yt.channelCalls != 2 {
		t.Fatalf("チャンネルの情報の取得 = %d 回, want 2", yt.channelCalls)
	}
	if yt.maxBatch > 50 {
		t.Fatalf("1 回の呼び出しに %d 件を渡した", yt.maxBatch)
	}
	assertNoSave(t, store)
}

func TestLiveNow_TreatsVideoMissingFromDetailsAsNotLive(t *testing.T) {
	yt := newFakeUploads()
	yt.addChannel("UCk", endedVideo("k-1", "UCk"))
	yt.uploads["UCk"] = []string{"k-deleted", "k-1"}
	uc, store := newLiveNow(t, yt, "UCk")

	out, err := uc.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Streams) != 0 || out.UnconfirmedCount != 0 {
		t.Fatalf("out = %+v", out)
	}
	assertNoSave(t, store)
}

func TestLiveNow_ReturnsQuotaErrorFromUploads(t *testing.T) {
	yt := newFakeUploads()
	fillers := yt.addFillers("UCfill", 20, 1)
	yt.uploadsErr["UCj"] = &domain.APIError{Code: domain.ErrCodeQuotaExceeded, Message: "quota"}
	uc, store := newLiveNow(t, yt, append(fillers, "UCj")...)

	_, err := uc.List(context.Background())
	var apiErr *domain.APIError
	if !errors.As(err, &apiErr) || apiErr.Code != domain.ErrCodeQuotaExceeded {
		t.Fatalf("err = %v", err)
	}
	if yt.videoCalls != 0 {
		t.Fatalf("詳細の取得を %d 回呼んだ", yt.videoCalls)
	}
	assertNoSave(t, store)
}

func TestLiveNow_StopsAtQuotaErrorFromVideoDetails(t *testing.T) {
	yt := newFakeUploads()
	// 詳細のまとまりを 3 つ (50 + 50 + 20 本) 作り、1 つ目で上限を超えさせる
	fillers := yt.addFillers("UCfill", 24, 5)
	yt.videoErr["UCfill00-v0"] = &domain.APIError{Code: domain.ErrCodeQuotaExceeded, Message: "quota"}
	uc, store := newLiveNow(t, yt, fillers...)

	_, err := uc.List(context.Background())
	var apiErr *domain.APIError
	if !errors.As(err, &apiErr) || apiErr.Code != domain.ErrCodeQuotaExceeded {
		t.Fatalf("err = %v", err)
	}
	if yt.videoCalls != 1 {
		t.Fatalf("詳細の取得 = %d 回, want 1", yt.videoCalls)
	}
	assertNoSave(t, store)
}

func TestLiveNow_RequestsFiveRecentUploadsPerChannel(t *testing.T) {
	yt := newFakeUploads()
	yt.uploads["UCa"] = []string{"a1", "a2", "a3", "a4", "a5", "a6"}
	yt.uploads["UCb"] = []string{"b1"}
	uc, _ := newLiveNow(t, yt, "UCa", "UCb")

	if _, err := uc.List(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(yt.maxResults) != 2 {
		t.Fatalf("アップロード一覧の取得 %d 回, want 2", len(yt.maxResults))
	}
	for _, n := range yt.maxResults {
		if n != 5 {
			t.Errorf("maxResults = %d, want 5", n)
		}
	}
}

func TestLiveNow_TreatsVideoBeforeScheduledStartAsNotLive(t *testing.T) {
	yt := newFakeUploads()
	// プレミア公開やテスト配信では、予定の開始時刻より前に実際の開始時刻が設定されることがある
	premiere := liveVideo("premiere", "UCa")
	premiere.ScheduledStartTime = liveNowNow.Add(time.Hour)
	started := liveVideo("started", "UCb")
	started.ScheduledStartTime = liveNowStart
	yt.addChannel("UCa", premiere)
	yt.addChannel("UCb", started)
	uc, _ := newLiveNow(t, yt, "UCa", "UCb")

	out, err := uc.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got := streamVideoIDs(out); len(got) != 1 || got[0] != "started" {
		t.Fatalf("streams = %v, want [started]", got)
	}
	if out.UnconfirmedCount != 0 {
		t.Fatalf("unconfirmed = %d, want 0", out.UnconfirmedCount)
	}
}
