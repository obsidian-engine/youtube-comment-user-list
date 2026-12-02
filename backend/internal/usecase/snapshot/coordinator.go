package snapshot

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/domain"
	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/port"
)

// Coordinator はスナップショット永続化を調整します。
// MarkDirty で dirty フラグを立て、throttle 経過後に自動 save します。
type Coordinator interface {
	Restore(ctx context.Context) error
	// RestoreFor は指定 videoID の snapshot を GCS から読み込み、in-memory repo に復元します。
	// snapshot が存在しない場合は (false, nil) を返します。
	RestoreFor(ctx context.Context, videoID string) (restored bool, err error)
	SetVideo(videoID, liveChatID, videoTitle, channelTitle string)
	MarkDirty()
	Flush(ctx context.Context) error
	Start(ctx context.Context)
	Stop()
	// LastSavedAt は最終 save 成功時刻を返します。
	// Restore 復元時刻 (snap.SavedAt) も含みます。zero は未保存を意味します。
	LastSavedAt() time.Time
	// RestoreHealthy は直近の RestoreFor が error か、別の動画の snapshot による復元の中止で失敗していなければ true を返します。
	RestoreHealthy() bool
}

// coordinator は GCS sink を持つ Coordinator 実装です。
//
// Lock order (deadlock 予防のため必ず遵守):
//
//	saveMu → mu の順で取得する (逆は禁止)
//
// - saveMu: save() の直列化。sink への write 順序が逆転しないよう save() 全体を保護する。
// - mu: field (videoID / liveChatID / dirty / lastSaved 等) の保護。short critical section のみ。
//
// mu を保持したまま saveMu を取得する path を追加してはならない (mu 保持中に sink I/O を待つと
// Restore / SetVideo / Flush 経路が全て詰まる)。
type coordinator struct {
	sink        port.SnapshotSink
	userRepo    port.UserSnapshotSource
	commentRepo port.CommentSnapshotSource
	stateRepo   port.StateRepo
	throttle    time.Duration

	mu           sync.Mutex
	saveMu       sync.Mutex // save を直列化する
	videoID      string
	liveChatID   string
	videoTitle   string
	channelTitle string
	dirty        bool
	lastSaved    time.Time
	// currentVideoID は current.json に最後に書き込んだ videoID。同じ videoID なら current.json の上書きを省き、
	// GCS の書き込み回数を無料枠 (月 5,000 回) に収める。current.json の SavedAt はどこからも読まれない。
	currentVideoID string
	// restoreFailed は直近の RestoreFor が error か、別の動画の snapshot だったため復元しなかったことを表す。
	// 保存が無い (新しい動画) 場合は失敗に含めない。
	restoreFailed bool

	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// saveContext は save 直前に整合性ガード後の videoId / タイトル情報 + state を保持する内部 struct。
// reconcileVideoID の出力を buildSnapshot / writeSnapshot に受け渡す。
type saveContext struct {
	videoID      string
	liveChatID   string
	videoTitle   string
	channelTitle string
	state        *domain.LiveState
	skip         bool // true のとき save 全体を no-op で終える (Reset race 保護)
}

// NewCoordinator は coordinator を生成します。
func NewCoordinator(
	sink port.SnapshotSink,
	ur port.UserSnapshotSource,
	cr port.CommentSnapshotSource,
	sr port.StateRepo,
	throttle time.Duration,
) Coordinator {
	return &coordinator{
		sink:        sink,
		userRepo:    ur,
		commentRepo: cr,
		stateRepo:   sr,
		throttle:    throttle,
	}
}

// Restore は起動時に current pointer を読み、snapshot を in-memory repo に復元します。
// GCS auth / unmarshal 失敗など致命的エラーは err を返します。
// snapshot 不在 / 空 videoID は正常ケースとして nil を返します。
func (c *coordinator) Restore(ctx context.Context) error {
	ptr, err := c.sink.LoadCurrent(ctx)
	if err != nil {
		return fmt.Errorf("snapshot: load current: %w", err)
	}
	if ptr == nil || ptr.VideoID == "" {
		return nil
	}

	snap, err := c.sink.Load(ctx, ptr.VideoID)
	if err != nil {
		return fmt.Errorf("snapshot: load snapshot %s: %w", ptr.VideoID, err)
	}
	if snap == nil {
		log.Printf("[WARN] snapshot: current.json points to %s but snapshot not found", ptr.VideoID)
		return nil
	}

	// 整合性ガード: snap.VideoID と snap.State.VideoID が食い違う snapshot は
	// 過去に coord.videoID と state.VideoID がズレた状態で save された汚染 snapshot と判断する。
	// users / comments / state いずれも復元せず、pointer だけ空にして clean start する。
	if snap.State != nil && snap.State.VideoID != "" && snap.State.VideoID != snap.VideoID {
		log.Printf("[WARN] snapshot: restore skipped because videoId mismatch snap.VideoID=%q state.VideoID=%q (contaminated snapshot)",
			snap.VideoID, snap.State.VideoID)
		c.mu.Lock()
		c.videoID = ""
		c.liveChatID = ""
		c.lastSaved = time.Time{}
		c.mu.Unlock()
		return nil
	}

	c.userRepo.LoadFrom(port.UserSnapshot{Users: snap.Users, ProcessedMsgs: snap.ProcessedMsgs})
	c.commentRepo.LoadFrom(snap.Comments)

	c.mu.Lock()
	c.currentVideoID = ptr.VideoID
	c.mu.Unlock()

	if snap.State != nil && c.stateRepo != nil {
		if err := c.stateRepo.Set(ctx, *snap.State); err != nil {
			return fmt.Errorf("snapshot: restore state: %w", err)
		}
	}

	c.mu.Lock()
	c.videoID = snap.VideoID
	c.liveChatID = snap.LiveChatID
	c.lastSaved = snap.SavedAt
	c.mu.Unlock()

	log.Printf("[INFO] snapshot: restored videoId=%s users=%d comments=%d savedAt=%s",
		snap.VideoID, len(snap.Users), len(snap.Comments), snap.SavedAt.Format(time.RFC3339))
	return nil
}

// SetVideo は video 切替時に呼びます。
func (c *coordinator) SetVideo(videoID, liveChatID, videoTitle, channelTitle string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.videoID = videoID
	c.liveChatID = liveChatID
	c.videoTitle = videoTitle
	c.channelTitle = channelTitle
	c.dirty = false
}

// MarkDirty は pull 差分発生時に呼びます。
func (c *coordinator) MarkDirty() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.dirty = true
}

// Flush は throttle を無視して即時 save します（SIGTERM / video 切替時）。
// videoID が空の場合は Reset 経路として current.json を空 videoID で上書きします。
func (c *coordinator) Flush(ctx context.Context) error {
	c.mu.Lock()
	videoID := c.videoID
	liveChatID := c.liveChatID
	videoTitle := c.videoTitle
	channelTitle := c.channelTitle
	c.mu.Unlock()

	if videoID == "" {
		// Reset 経路: current.json を空 videoID で上書きして旧 videoID を消す
		// saveMu で save() 経路と直列化し、background save との並走で SaveCurrent 順序が逆転するのを防ぐ
		c.saveMu.Lock()
		err := c.sink.SaveCurrent(ctx, &port.CurrentPointer{VideoID: "", SavedAt: time.Now()})
		c.saveMu.Unlock()
		if err != nil {
			return fmt.Errorf("snapshot: flush save current (empty): %w", err)
		}
		c.mu.Lock()
		c.dirty = false
		c.lastSaved = time.Now()
		c.currentVideoID = ""
		c.mu.Unlock()
		return nil
	}

	if err := c.save(ctx, videoID, liveChatID, videoTitle, channelTitle); err != nil {
		return fmt.Errorf("snapshot: flush: %w", err)
	}
	// save 成功後にのみ dirty をクリア
	c.mu.Lock()
	c.dirty = false
	c.lastSaved = time.Now()
	c.mu.Unlock()
	return nil
}

// Start は throttle 監視 goroutine を起動します。
func (c *coordinator) Start(ctx context.Context) {
	innerCtx, cancel := context.WithCancel(ctx)
	c.cancel = cancel

	c.wg.Add(1)
	go func() {
		defer c.wg.Done()
		ticker := time.NewTicker(1 * time.Second)
		defer ticker.Stop()

		for {
			select {
			case <-innerCtx.Done():
				return
			case <-ticker.C:
				c.mu.Lock()
				shouldSave := c.dirty && time.Since(c.lastSaved) > c.throttle
				videoID := c.videoID
				liveChatID := c.liveChatID
				videoTitle := c.videoTitle
				channelTitle := c.channelTitle
				c.mu.Unlock()

				if shouldSave && videoID != "" {
					if err := c.save(innerCtx, videoID, liveChatID, videoTitle, channelTitle); err != nil {
						log.Printf("[WARN] snapshot: background save failed: %v", err)
						// save 失敗時は dirty を維持して次 tick で再試行
					} else {
						// save 成功後にのみ dirty をクリア (Flush と同じ pattern)
						c.mu.Lock()
						c.dirty = false
						c.lastSaved = time.Now()
						c.mu.Unlock()
					}
				}
			}
		}
	}()
}

// Stop は background goroutine を停止します。
func (c *coordinator) Stop() {
	if c.cancel != nil {
		c.cancel()
	}
	c.wg.Wait()
}

// RestoreFor は指定 videoID の snapshot を GCS から読み込み、in-memory repo に復元します。
// 起動時 Restore と異なり lastSaved は変更しません。
func (c *coordinator) RestoreFor(ctx context.Context, videoID string) (bool, error) {
	snap, err := c.sink.Load(ctx, videoID)
	if err != nil {
		c.setRestoreFailed(true)
		return false, fmt.Errorf("snapshot: restoreFor %s: %w", videoID, err)
	}
	if snap == nil {
		c.setRestoreFailed(false)
		return false, nil
	}

	// 整合性ガード: Restore() と同じ理由で mismatch snapshot は無視する
	if snap.State != nil && snap.State.VideoID != "" && snap.State.VideoID != snap.VideoID {
		log.Printf("[WARN] snapshot: restoreFor %s skipped because videoId mismatch snap.VideoID=%q state.VideoID=%q (contaminated snapshot)",
			videoID, snap.VideoID, snap.State.VideoID)
		c.setRestoreFailed(true)
		return false, nil
	}
	c.setRestoreFailed(false)

	c.userRepo.LoadFrom(port.UserSnapshot{Users: snap.Users, ProcessedMsgs: snap.ProcessedMsgs})
	c.commentRepo.LoadFrom(snap.Comments)

	if snap.State != nil && c.stateRepo != nil {
		if err := c.stateRepo.Set(ctx, *snap.State); err != nil {
			return false, fmt.Errorf("snapshot: restoreFor %s state: %w", videoID, err)
		}
	}

	c.mu.Lock()
	c.videoID = snap.VideoID
	c.liveChatID = snap.LiveChatID
	c.dirty = false
	c.mu.Unlock()

	log.Printf("[INFO] snapshot: restoredFor videoId=%s users=%d comments=%d",
		snap.VideoID, len(snap.Users), len(snap.Comments))
	return true, nil
}

func (c *coordinator) setRestoreFailed(failed bool) {
	c.mu.Lock()
	c.restoreFailed = failed
	c.mu.Unlock()
}

// RestoreHealthy は直近の RestoreFor が失敗していないかを返します。
// 自動返信は、既にコメントした人を新規と誤判定しないよう、false の間は投稿しません。
func (c *coordinator) RestoreHealthy() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return !c.restoreFailed
}

// LastSavedAt は最終 save 成功時刻を返します。zero は未保存を意味します。
// Restore で復元した snap.SavedAt も「最終 save 時刻」として扱い、起動直後の
// background save throttle 起点にもなります (memory == GCS 状態のため即 save 不要)。
func (c *coordinator) LastSavedAt() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lastSaved
}

// save は snapshot を組み立てて sink に書き込みます。saveMu で直列化します。
// 3 段構成: (1) reconcileVideoID で state を SoT に整合、(2) buildSnapshot で組み立て、(3) writeSnapshot で永続化。
func (c *coordinator) save(ctx context.Context, videoID, liveChatID, videoTitle, channelTitle string) error {
	c.saveMu.Lock()
	defer c.saveMu.Unlock()

	sctx := c.reconcileVideoID(ctx, videoID, liveChatID, videoTitle, channelTitle)
	if sctx.skip {
		return nil
	}
	snap := c.buildSnapshot(sctx)
	return c.writeSnapshot(ctx, snap, sctx.videoID)
}

// reconcileVideoID は coord.videoID と stateRepo.VideoID の不整合を検出し、state を SoT として補正した
// saveContext を返します。state 取得失敗時は state なしで続行、state.VideoID が空 (Reset race) なら skip=true。
//
// 呼び出し規約: saveMu 保持中に呼ぶこと (coord field 書き換えの直列化のため)。
func (c *coordinator) reconcileVideoID(ctx context.Context, videoID, liveChatID, videoTitle, channelTitle string) saveContext {
	sctx := saveContext{
		videoID:      videoID,
		liveChatID:   liveChatID,
		videoTitle:   videoTitle,
		channelTitle: channelTitle,
	}
	if c.stateRepo == nil {
		return sctx
	}

	st, err := c.stateRepo.Get(ctx)
	if err != nil {
		log.Printf("[WARN] snapshot: state.Get failed, saving without state: %v", err)
		return sctx
	}
	sctx.state = &st

	if st.VideoID == videoID {
		return sctx
	}
	if st.VideoID == "" {
		log.Printf("[WARN] snapshot: skip save because state.VideoID is empty but coord.videoID=%q (likely reset race)", videoID)
		sctx.skip = true
		return sctx
	}

	log.Printf("[WARN] snapshot: videoId mismatch coord=%q state=%q; using state.VideoID as source of truth", videoID, st.VideoID)
	sctx.videoID = st.VideoID
	sctx.liveChatID = st.LiveChatID
	sctx.videoTitle = ""
	sctx.channelTitle = ""

	c.mu.Lock()
	c.videoID = st.VideoID
	c.liveChatID = st.LiveChatID
	c.videoTitle = ""
	c.channelTitle = ""
	c.mu.Unlock()

	return sctx
}

// buildSnapshot は saveContext と repo dump を組み合わせて *port.Snapshot を返します。副作用なし。
func (c *coordinator) buildSnapshot(sctx saveContext) *port.Snapshot {
	userSnap := c.userRepo.Dump()
	comments := c.commentRepo.Dump()
	return &port.Snapshot{
		SchemaVersion: 1,
		VideoID:       sctx.videoID,
		LiveChatID:    sctx.liveChatID,
		VideoTitle:    sctx.videoTitle,
		ChannelTitle:  sctx.channelTitle,
		SavedAt:       time.Now(),
		Users:         userSnap.Users,
		Comments:      comments,
		ProcessedMsgs: userSnap.ProcessedMsgs,
		State:         sctx.state,
	}
}

// writeSnapshot は sink に snapshot 本体を書き込み、videoID が変わったときだけ current pointer も書き込みます。
//
// 呼び出し規約: saveMu 保持中に呼ぶこと (currentVideoID の読み書きと SaveCurrent の順序を直列化するため)。
func (c *coordinator) writeSnapshot(ctx context.Context, snap *port.Snapshot, videoID string) error {
	if err := c.sink.Save(ctx, snap); err != nil {
		return fmt.Errorf("save snapshot: %w", err)
	}
	c.mu.Lock()
	unchanged := c.currentVideoID == videoID
	c.mu.Unlock()
	if unchanged {
		return nil
	}
	ptr := &port.CurrentPointer{VideoID: videoID, SavedAt: time.Now()}
	if err := c.sink.SaveCurrent(ctx, ptr); err != nil {
		return fmt.Errorf("save current pointer: %w", err)
	}
	c.mu.Lock()
	c.currentVideoID = videoID
	c.mu.Unlock()
	return nil
}

// NopCoordinator は GCS_BUCKET が空の場合に使う no-op 実装です。
type NopCoordinator struct{}

func (n *NopCoordinator) Restore(_ context.Context) error                      { return nil }
func (n *NopCoordinator) RestoreFor(_ context.Context, _ string) (bool, error) { return false, nil }
func (n *NopCoordinator) SetVideo(_, _, _, _ string)                           {}
func (n *NopCoordinator) MarkDirty()                                           {}
func (n *NopCoordinator) Flush(_ context.Context) error                        { return nil }
func (n *NopCoordinator) Start(_ context.Context)                              {}
func (n *NopCoordinator) Stop()                                                {}
func (n *NopCoordinator) LastSavedAt() time.Time                               { return time.Time{} }
func (n *NopCoordinator) RestoreHealthy() bool                                 { return true }
