package usecase

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

type mutableClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *mutableClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *mutableClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

func TestPacedPoster_TryPostRejectsWithinInterval(t *testing.T) {
	ctx := context.Background()
	clock := &mutableClock{t: time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)}
	poster := &fakePoster{}
	p := NewPacedPoster(poster, clock, 10*time.Second)

	ok, err := p.TryPost(ctx, "chat", "a")
	if !ok || err != nil {
		t.Fatalf("1 件目: ok=%v err=%v", ok, err)
	}
	clock.Advance(9 * time.Second)
	ok, _ = p.TryPost(ctx, "chat", "b")
	if ok {
		t.Fatal("10 秒たつ前に投稿した")
	}
	clock.Advance(time.Second)
	ok, err = p.TryPost(ctx, "chat", "c")
	if !ok || err != nil {
		t.Fatalf("10 秒後: ok=%v err=%v", ok, err)
	}
	if len(poster.calls) != 2 {
		t.Fatalf("投稿数 = %d, want 2", len(poster.calls))
	}
}

func TestPacedPoster_FailureDoesNotUpdateLastPost(t *testing.T) {
	ctx := context.Background()
	clock := &mutableClock{t: time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)}
	poster := &fakePoster{failTimes: 1}
	p := NewPacedPoster(poster, clock, 10*time.Second)

	ok, err := p.TryPost(ctx, "chat", "a")
	if !ok || err == nil {
		t.Fatalf("失敗した投稿: ok=%v err=%v", ok, err)
	}
	ok, err = p.TryPost(ctx, "chat", "a")
	if !ok || err != nil {
		t.Fatalf("失敗の直後は間隔を待たずに投稿する: ok=%v err=%v", ok, err)
	}
}

func TestPacedPoster_PostWaitsForInterval(t *testing.T) {
	ctx := context.Background()
	clock := &mutableClock{t: time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)}
	poster := &fakePoster{}
	p := NewPacedPoster(poster, clock, 10*time.Second)
	var waited time.Duration
	p.sleep = func(ctx context.Context, d time.Duration) error {
		waited += d
		clock.Advance(d)
		return nil
	}
	if err := p.PostMessage(ctx, "chat", "a"); err != nil {
		t.Fatal(err)
	}
	clock.Advance(3 * time.Second)
	if err := p.PostMessage(ctx, "chat", "b"); err != nil {
		t.Fatal(err)
	}
	if waited != 7*time.Second {
		t.Fatalf("待った時間 = %v, want 7s", waited)
	}
}

func TestPacedPoster_PostStopsWhenContextCanceled(t *testing.T) {
	clock := &mutableClock{t: time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)}
	p := NewPacedPoster(&fakePoster{}, clock, 10*time.Second)
	if err := p.PostMessage(context.Background(), "chat", "a"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := p.PostMessage(ctx, "chat", "b"); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}
