package main

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

var errPodcastFeedClaimInvalid = errors.New("feed refresh claim expired")

const podcastRefreshTimeout = 30 * time.Second
const podcastRefreshLease = 45 * time.Second
const podcastRefreshCooldown = time.Minute

// Both GUID and enclosure identify an episode. Keep the existing opaque ID when
// a publisher changes GUIDs, so saved preparations remain attached.
func mergePodcastDiscovery(prior podcastSubscription, found podcastDiscovery, now time.Time) podcastSubscription {
	merged := []podcastEpisode{}
	ids, urls := map[string]bool{}, map[string]bool{}
	for _, ep := range found.Episodes {
		for _, old := range prior.Episodes {
			if ep.ID == old.ID || ep.URL == old.URL {
				ep.ID = old.ID
				break
			}
		}
		if !ids[ep.ID] && !urls[ep.URL] && len(merged) < podcastFeedEpisodes {
			merged = append(merged, ep)
			ids[ep.ID] = true
			urls[ep.URL] = true
		}
	}
	for _, ep := range prior.Episodes {
		if !ids[ep.ID] && !urls[ep.URL] && len(merged) < podcastFeedEpisodes {
			merged = append(merged, ep)
			ids[ep.ID] = true
			urls[ep.URL] = true
		}
	}
	prior.URL = found.URL
	if found.Title != "" {
		prior.Title = found.Title
	}
	if found.Author != "" {
		prior.Author = found.Author
	}
	if found.ArtworkURL != "" {
		prior.ArtworkURL = found.ArtworkURL
	}
	if found.LatestEpisodeTitle != "" {
		prior.LatestEpisodeTitle = found.LatestEpisodeTitle
	}
	prior.Episodes = merged
	prior.RefreshedAt = now.UTC()
	prior.RefreshError = ""
	prior.Refreshing = false
	return prior
}

// Cross-process flock transactions claim only; never hold a store lock over I/O.
func (s *podcastStore) claimFeed(owner, id string, now time.Time, automatic bool) (podcastStoredSubscription, string, error) {
	var out podcastStoredSubscription
	state := ""
	err := s.lock.locked(func() error {
		d, e := s.read()
		if e != nil {
			return e
		}
		for i := range d.Subscriptions {
			sub := &d.Subscriptions[i]
			if sub.Owner != owner || sub.ID != id {
				continue
			}
			if sub.RefreshClaim != "" && sub.RefreshLease.After(now) {
				state = "pending"
				return nil
			}
			if sub.CooldownUntil.After(now) || (automatic && feedDue(*sub).After(now)) {
				state = "cooldown"
				return nil
			}
			sub.RefreshClaim = randomAuthToken()
			sub.RefreshLease = now.Add(podcastRefreshLease)
			sub.CooldownUntil = now.Add(podcastRefreshCooldown)
			out = *sub
			state = "claimed"
			return s.write(d)
		}
		return errPodcastNotFound
	})
	return out, state, err
}
func feedDue(sub podcastStoredSubscription) time.Time {
	due := sub.NextRefresh
	if due.IsZero() {
		due = sub.RefreshedAt.Add(time.Hour)
	}
	if sub.CooldownUntil.After(due) {
		due = sub.CooldownUntil
	}
	if sub.RefreshClaim != "" && sub.RefreshLease.After(due) {
		due = sub.RefreshLease
	}
	return due
}

type podcastFeedResult struct {
	found          *podcastDiscovery
	notModified    bool
	etag, modified string
	retryAt        time.Time
	err            error
}

func (p *podcastService) fetchFeed(ctx context.Context, sub podcastStoredSubscription) podcastFeedResult {
	result := podcastFeedResult{}
	if _, e := podcastURL(sub.URL); e != nil {
		result.err = e
		return result
	}
	f := podcastFetcher{}
	if p.sourceFetcher != nil {
		f = *p.sourceFetcher
	}
	client := f.client()
	defer client.CloseIdleConnections()
	req, e := http.NewRequestWithContext(ctx, "GET", sub.URL, nil)
	if e != nil {
		result.err = e
		return result
	}
	req.Header.Set("Accept", "application/rss+xml, application/atom+xml, application/xml")
	if sub.ETag != "" {
		req.Header.Set("If-None-Match", sub.ETag)
	}
	if sub.LastModified != "" {
		req.Header.Set("If-Modified-Since", sub.LastModified)
	}
	resp, e := client.Do(req)
	if e != nil {
		result.err = errors.New("feed fetch failed")
		return result
	}
	defer resp.Body.Close()
	result.etag = boundedFeedValidator(resp.Header.Get("ETag"))
	result.modified = boundedFeedValidator(resp.Header.Get("Last-Modified"))
	if resp.StatusCode == http.StatusNotModified {
		if sub.ETag == "" && sub.LastModified == "" {
			result.err = errors.New("unexpected feed 304")
			return result
		}
		result.notModified = true
		return result
	}
	if resp.StatusCode != http.StatusOK {
		result.retryAt = podcastRetryAfter(resp.Header.Get("Retry-After"), time.Now())
		result.err = errors.New("feed unavailable")
		return result
	}
	b, e := podcastReadDocument(resp)
	if e != nil {
		result.err = e
		return result
	}
	found, e := podcastParseFeed(b, resp.Request.URL)
	if e != nil {
		result.err = e
		return result
	}
	result.found = &found
	return result
}
func boundedFeedValidator(value string) string {
	if len(value) > 512 || strings.ContainsAny(value, "\r\n") {
		return ""
	}
	return value
}
func podcastRetryAfter(value string, now time.Time) time.Time {
	if len(value) > 128 {
		return time.Time{}
	}
	if seconds, e := strconv.ParseInt(strings.TrimSpace(value), 10, 32); e == nil && seconds >= 0 {
		return now.Add(time.Duration(seconds) * time.Second)
	}
	if date, e := http.ParseTime(value); e == nil && date.After(now) {
		return date
	}
	return time.Time{}
}
func (s *podcastStore) finishFeed(claim podcastStoredSubscription, result podcastFeedResult, now time.Time) error {
	return s.lock.locked(func() error {
		d, e := s.read()
		if e != nil {
			return e
		}
		for i := range d.Subscriptions {
			sub := &d.Subscriptions[i]
			if sub.Owner != claim.Owner || sub.ID != claim.ID {
				continue
			}
			if sub.RefreshClaim != claim.RefreshClaim || !sub.RefreshLease.After(now) {
				return errPodcastFeedClaimInvalid
			}
			sub.RefreshClaim = ""
			sub.RefreshLease = time.Time{}
			sub.CooldownUntil = now.Add(podcastRefreshCooldown)
			if result.err != nil {
				if sub.Failures < 10 {
					sub.Failures++
				}
				delay := time.Minute * time.Duration(1<<uint(sub.Failures-1))
				if delay > 6*time.Hour {
					delay = 6 * time.Hour
				}
				sub.NextRefresh = now.Add(delay)
				if result.retryAt.After(sub.NextRefresh) {
					sub.NextRefresh = result.retryAt
				}
				sub.CooldownUntil = sub.NextRefresh
				sub.RefreshError = "unavailable"
			} else {
				if result.found != nil {
					sub.podcastSubscription = mergePodcastDiscovery(sub.podcastSubscription, *result.found, now)
				} else {
					sub.RefreshedAt = now.UTC()
					sub.RefreshError = ""
				}
				sub.Failures = 0
				sub.NextRefresh = now.Add(time.Hour)
				// A 200 without validators clears obsolete validators; a 304 may omit them.
				if !result.notModified || result.etag != "" {
					sub.ETag = result.etag
				}
				if !result.notModified || result.modified != "" {
					sub.LastModified = result.modified
				}
			}
			return s.write(d)
		}
		return errPodcastNotFound // unsubscribe/re-subscribe has a different ID
	})
}
func (p *podcastService) refreshFeed(ctx context.Context, owner, id string, now time.Time) (string, error) {
	return p.refreshFeedMode(ctx, owner, id, now, false)
}
func (p *podcastService) refreshFeedMode(ctx context.Context, owner, id string, now time.Time, automatic bool) (string, error) {
	if automatic {
		release, ok := p.lifecycle().admit()
		if !ok {
			return "maintenance", nil
		}
		defer release()
	}
	claim, state, e := p.store.claimFeed(owner, id, now, automatic)
	if e != nil || state != "claimed" {
		if automatic && !errors.Is(e, errPodcastNotFound) && !errors.Is(e, errPodcastFeedClaimInvalid) {
			p.lifecycle().fail(e)
		}
		return state, e
	}
	ctx, cancel := context.WithTimeout(ctx, podcastRefreshTimeout)
	defer cancel()
	result := p.fetchFeed(ctx, claim)
	if ctx.Err() != nil {
		result.err = errors.New("feed refresh interrupted")
	}
	if e = p.store.finishFeed(claim, result, time.Now()); e != nil {
		if automatic && !errors.Is(e, errPodcastNotFound) && !errors.Is(e, errPodcastFeedClaimInvalid) {
			p.lifecycle().fail(e)
		}
		return "", e
	}
	return "complete", result.err
}

// Oldest due first, bounded independently of total backlog. Missing legacy due
// state derives from the last success; expired persisted claims recover here.
func (s *podcastStore) dueFeeds(now time.Time, limit int) ([]podcastStoredSubscription, error) {
	var out []podcastStoredSubscription
	e := s.lock.locked(func() error {
		d, e := s.read()
		if e != nil {
			return e
		}
		for _, sub := range d.Subscriptions {
			if !feedDue(sub).After(now) {
				out = append(out, sub)
			}
		}
		return nil
	})
	sort.Slice(out, func(i, j int) bool {
		a, b := feedDue(out[i]), feedDue(out[j])
		if a.Equal(b) {
			return out[i].ID < out[j].ID
		}
		return a.Before(b)
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out, e
}
