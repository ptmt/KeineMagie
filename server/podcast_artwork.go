package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Validated artwork is kept briefly in memory so list re-renders do not refetch
// the publisher (slow, and it made covers blink). Keys include the subscription
// ID, which is resolved through the owner-scoped store before this handler runs,
// so one owner never reads another owner's entry. Only validated images enter.
const (
	artworkCacheTTL     = 24 * time.Hour
	artworkCacheEntries = 256
	artworkCacheBytes   = 48 << 20
)

type artworkCacheEntry struct {
	mime, etag string
	body       []byte
	at         time.Time
}

type artworkCache struct {
	mu      sync.Mutex
	entries map[string]artworkCacheEntry
	order   []string // insertion order; oldest first
	size    int
}

func (c *artworkCache) get(key string, now time.Time) (artworkCacheEntry, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[key]
	if !ok || now.Sub(e.at) > artworkCacheTTL {
		return artworkCacheEntry{}, false
	}
	return e, true
}

func (c *artworkCache) put(key string, e artworkCacheEntry) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = map[string]artworkCacheEntry{}
	}
	if old, ok := c.entries[key]; ok {
		c.size -= len(old.body)
		for i, k := range c.order {
			if k == key {
				c.order = append(c.order[:i], c.order[i+1:]...)
				break
			}
		}
	}
	c.entries[key] = e
	c.order = append(c.order, key)
	c.size += len(e.body)
	for len(c.order) > artworkCacheEntries || c.size > artworkCacheBytes {
		oldest := c.order[0]
		c.order = c.order[1:]
		c.size -= len(c.entries[oldest].body)
		delete(c.entries, oldest)
	}
}

func writeArtwork(w http.ResponseWriter, r *http.Request, e artworkCacheEntry) {
	w.Header().Set("Cache-Control", "private, max-age=86400")
	w.Header().Set("ETag", e.etag)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if match := r.Header.Get("If-None-Match"); match != "" && strings.Contains(match, e.etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", e.mime)
	w.WriteHeader(200)
	w.Write(e.body)
}

// Images use the exact audio/feed DNS-pinned transport and redirect policy.
// Only owner-resolved stored subscriptions can select a destination, never a
// client URL. DecodeConfig bounds dimensions without allocating decoded pixels.
func (p *podcastService) handleArtwork(w http.ResponseWriter, r *http.Request, sub podcastSubscription) {
	if r.Method != "GET" {
		writeError(w, 405, "method not allowed")
		return
	}
	artwork := sub.ArtworkURL
	if ids, present := r.URL.Query()["episode"]; present {
		if len(ids) != 1 || ids[0] == "" {
			writeError(w, 404, "artwork unavailable")
			return
		}
		found := false
		for _, episode := range sub.Episodes {
			if episode.ID == ids[0] {
				found = true
				artwork = episode.ArtworkURL
				break
			}
		}
		if !found {
			writeError(w, 404, "artwork unavailable")
			return
		}
	}
	u, err := podcastURL(artwork)
	if err != nil {
		writeError(w, 404, "artwork unavailable")
		return
	}
	cacheKey := sub.ID + "\x00" + artwork
	if e, ok := p.artwork.get(cacheKey, time.Now()); ok {
		writeArtwork(w, r, e)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	f := podcastFetcher{}
	if p.sourceFetcher != nil {
		f = *p.sourceFetcher
	}
	client := f.client()
	defer client.CloseIdleConnections()
	resp, err := podcastDocument(ctx, u, client)
	if err != nil {
		writeError(w, 502, "artwork unavailable")
		return
	}
	defer resp.Body.Close()
	mime := strings.ToLower(strings.TrimSpace(strings.Split(resp.Header.Get("Content-Type"), ";")[0]))
	if (mime != "image/jpeg" && mime != "image/png") || resp.ContentLength > 2<<20 {
		writeError(w, 502, "unsupported artwork")
		return
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, (2<<20)+1))
	if err != nil || len(b) > 2<<20 {
		writeError(w, 502, "artwork exceeds limit")
		return
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 4096 || cfg.Height > 4096 || cfg.Width*cfg.Height > 16_000_000 || (format == "png" && mime != "image/png") || (format == "jpeg" && mime != "image/jpeg") {
		writeError(w, 502, "invalid artwork")
		return
	}
	sum := sha256.Sum256(b)
	e := artworkCacheEntry{mime: mime, etag: `"` + hex.EncodeToString(sum[:12]) + `"`, body: b, at: time.Now()}
	if sub.ID != "" {
		p.artwork.put(cacheKey, e)
	}
	writeArtwork(w, r, e)
}
