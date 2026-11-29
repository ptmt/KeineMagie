package main

import (
	"context"
	"os"
	"sync"
	"syscall"
	"time"
)

// A single lifecycle loop per service and one elected scheduler per durable
// store. Feed claims also fence manual requests and cooperating processes.
func (p *podcastService) runFeedScheduler(ctx context.Context) {
	if !p.feedRunning.CompareAndSwap(false, true) {
		return
	}
	defer p.feedRunning.Store(false)
	lock, e := os.OpenFile(p.store.lock.path+".feed-worker", os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return
	}
	defer lock.Close()
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		if ctx.Err() != nil {
			return
		}
		if syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == nil {
			// Election lock owns only this bounded batch; no subscription transaction
			// or manual request needs it while the network is pending.
			_ = p.refreshDue(ctx, time.Now())
			syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
func (p *podcastService) refreshDue(ctx context.Context, now time.Time) error {
	feeds, e := p.store.dueFeeds(now, 4)
	if e != nil {
		return e
	}
	// Four claims per tick, two network requests at most from the scheduler.
	var wg sync.WaitGroup
	slots := make(chan struct{}, 2)
	for _, sub := range feeds {
		select {
		case <-ctx.Done():
			wg.Wait()
			return ctx.Err()
		case slots <- struct{}{}:
		}
		wg.Add(1)
		go func(sub podcastStoredSubscription) {
			defer wg.Done()
			defer func() { <-slots }()
			_, _ = p.refreshFeedMode(ctx, sub.Owner, sub.ID, time.Now(), true)
		}(sub)
	}
	wg.Wait()
	return ctx.Err()
}
