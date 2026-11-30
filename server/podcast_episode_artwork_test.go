package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestPodcastEpisodeArtworkUsesOnlyStoredEpisode(t *testing.T) {
	var data bytes.Buffer
	png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 4, 4)))
	var paths []string
	f := podcastFixtureFetcher(t, func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		w.Header().Set("Content-Type", "image/png")
		w.Write(data.Bytes())
	})
	p := podcastService{sourceFetcher: &f}
	sub := podcastSubscription{ArtworkURL: "http://fixture.example/feed.png", Episodes: []podcastEpisode{{ID: "one", ArtworkURL: "http://fixture.example/episode.png"}}}
	w := httptest.NewRecorder()
	p.handleArtwork(w, httptest.NewRequest("GET", "/artwork?episode=one&url=http://127.0.0.1/private", nil), sub)
	if w.Code != 200 || len(paths) != 1 || paths[0] != "/episode.png" {
		t.Fatalf("wrong artwork: %d %v", w.Code, paths)
	}
	for _, query := range []string{"?episode=", "?episode=one&episode=one", "?episode=missing"} {
		w := httptest.NewRecorder()
		p.handleArtwork(w, httptest.NewRequest("GET", "/artwork"+query, nil), sub)
		if w.Code != 404 || len(paths) != 1 {
			t.Fatalf("invalid selection fetched: %s %d %v", query, w.Code, paths)
		}
	}
}

func TestPodcastEpisodeArtworkMetadata(t *testing.T) {
	base, _ := url.Parse("https://publisher.example/feed.xml")
	feed := `<rss xmlns:itunes="http://www.itunes.com/dtds/podcast-1.0.dtd"><channel><title>Feed</title><itunes:image href="/feed.png"/><item><guid>one</guid><title>Exact title</title><itunes:image href="/episode.png"/><enclosure url="https://publisher.example/one.mp3" type="audio/mpeg"/></item><item><guid>two</guid><title>Other</title><itunes:image href="http://127.0.0.1/private.png"/><enclosure url="https://publisher.example/two.mp3" type="audio/mpeg"/></item></channel></rss>`
	found, err := podcastParseFeed([]byte(feed), base)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(found.Episodes)
	var episodes []map[string]any
	json.Unmarshal(b, &episodes)
	if episodes[0]["artwork_url"] != "https://publisher.example/episode.png" {
		t.Fatalf("episode artwork missing: %s", b)
	}
	if episodes[1]["artwork_url"] != nil {
		t.Fatal("unsafe episode image accepted")
	}
	if found.ArtworkURL != "https://publisher.example/feed.png" || found.Episodes[0].Title != "Exact title" {
		t.Fatal("feed/title changed")
	}
}

func TestPodcastEpisodeArtworkUnknownIDDoesNotFetch(t *testing.T) {
	calls := 0
	f := podcastFixtureFetcher(t, func(w http.ResponseWriter, r *http.Request) { calls++; w.WriteHeader(500) })
	p := podcastService{sourceFetcher: &f}
	w := httptest.NewRecorder()
	p.handleArtwork(w, httptest.NewRequest("GET", "/artwork?episode=unknown", nil), podcastSubscription{ArtworkURL: "https://publisher.example/feed.png"})
	if w.Code != 404 || calls != 0 {
		t.Fatalf("unknown ID fetched: status=%d calls=%d", w.Code, calls)
	}
}
