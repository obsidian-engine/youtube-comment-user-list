package snapshot_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/port"
	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/usecase/snapshot"
)

func flushOrFail(t *testing.T, c snapshot.Coordinator) {
	t.Helper()
	c.MarkDirty()
	if err := c.Flush(context.Background()); err != nil {
		t.Fatalf("Flush returned error: %v", err)
	}
}

func TestSave_sameVideo_writesCurrentOnlyOnce(t *testing.T) {
	sink := newFakeSink()
	ur, cr := newTestRepos()
	c := snapshot.NewCoordinator(sink, ur, cr, nil, 30*time.Second)
	c.SetVideo("vid1", "chat1", "", "")

	flushOrFail(t, c)
	flushOrFail(t, c)
	flushOrFail(t, c)

	if got := sink.getSaveCount(); got != 3 {
		t.Errorf("snapshot saves = %d, want 3", got)
	}
	if got := sink.getCurrentSaveCount(); got != 1 {
		t.Errorf("current.json writes = %d, want 1", got)
	}
}

func TestSave_videoChanged_writesCurrentAgain(t *testing.T) {
	sink := newFakeSink()
	ur, cr := newTestRepos()
	c := snapshot.NewCoordinator(sink, ur, cr, nil, 30*time.Second)

	c.SetVideo("vid1", "chat1", "", "")
	flushOrFail(t, c)
	c.SetVideo("vid2", "chat2", "", "")
	flushOrFail(t, c)

	if got := sink.getCurrentSaveCount(); got != 2 {
		t.Errorf("current.json writes = %d, want 2", got)
	}
	ptr, _ := sink.LoadCurrent(context.Background())
	if ptr == nil || ptr.VideoID != "vid2" {
		t.Errorf("current.json = %+v, want videoId vid2", ptr)
	}
}

func TestSave_afterReset_sameVideo_writesCurrentAgain(t *testing.T) {
	sink := newFakeSink()
	ur, cr := newTestRepos()
	c := snapshot.NewCoordinator(sink, ur, cr, nil, 30*time.Second)

	c.SetVideo("vid1", "chat1", "", "")
	flushOrFail(t, c)
	c.SetVideo("", "", "", "")
	flushOrFail(t, c)
	c.SetVideo("vid1", "chat1", "", "")
	flushOrFail(t, c)

	ptr, _ := sink.LoadCurrent(context.Background())
	if ptr == nil || ptr.VideoID != "vid1" {
		t.Errorf("current.json = %+v, want videoId vid1 after re-selecting the same video", ptr)
	}
}

func TestSave_afterRestore_sameVideo_skipsCurrent(t *testing.T) {
	sink := newFakeSink()
	sink.snapshots["vid1"] = &port.Snapshot{SchemaVersion: 1, VideoID: "vid1", LiveChatID: "chat1", SavedAt: time.Now()}
	sink.current = &port.CurrentPointer{VideoID: "vid1", SavedAt: time.Now()}
	ur, cr := newTestRepos()
	c := snapshot.NewCoordinator(sink, ur, cr, nil, 30*time.Second)

	if err := c.Restore(context.Background()); err != nil {
		t.Fatalf("Restore returned error: %v", err)
	}
	flushOrFail(t, c)

	if got := sink.getCurrentSaveCount(); got != 0 {
		t.Errorf("current.json writes = %d, want 0 because it already points to vid1", got)
	}
}

func TestSave_currentWriteFailed_retriesOnNextSave(t *testing.T) {
	sink := newFakeSink()
	ur, cr := newTestRepos()
	c := snapshot.NewCoordinator(sink, ur, cr, nil, 30*time.Second)
	c.SetVideo("vid1", "chat1", "", "")

	sink.setCurrentError(errors.New("gcs unavailable"))
	c.MarkDirty()
	if err := c.Flush(context.Background()); err == nil {
		t.Fatal("Flush returned nil, want error from SaveCurrent")
	}
	sink.setCurrentError(nil)
	flushOrFail(t, c)

	if got := sink.getCurrentSaveCount(); got != 1 {
		t.Errorf("current.json writes = %d, want 1 (retried after failure)", got)
	}
}
