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
		p.lifecycle().fail(e)
		return
	}
	defer lock.Close()
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-p.lifecycle().stopping():
			return
		default:
		}
		if ctx.Err() != nil {
			return
		}
		err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			// Election lock owns only this bounded batch; no subscription transaction
			// or manual request needs it while the network is pending.
			err := p.refreshDue(ctx, time.Now())
			if ctx.Err() == nil {
				p.lifecycle().fail(err)
			}
			p.lifecycle().fail(syscall.Flock(int(lock.Fd()), syscall.LOCK_UN))
		} else if err != syscall.EWOULDBLOCK && err != syscall.EAGAIN {
			p.lifecycle().fail(err)
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-p.lifecycle().stopping():
			return
		case <-ticker.C:
		}
	}
}
func (p *podcastService) refreshDue(ctx context.Context, now time.Time) error {
	release, ok := p.lifecycle().enter(true)
	if !ok {
		return nil
	}
	defer release()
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
