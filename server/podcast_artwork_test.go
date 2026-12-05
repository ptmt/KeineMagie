package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"
)

func TestPodcastArtworkOwnerProxyAndBounds(t *testing.T) {
	var imageBytes bytes.Buffer
	png.Encode(&imageBytes, image.NewRGBA(image.Rect(0, 0, 4, 4)))
	var jpegBytes bytes.Buffer
	jpeg.Encode(&jpegBytes, image.NewRGBA(image.Rect(0, 0, 4, 4)), nil)
	largePNG := func(width, height uint32) []byte {
		b := append([]byte(nil), imageBytes.Bytes()...)
		binary.BigEndian.PutUint32(b[16:20], width)
		binary.BigEndian.PutUint32(b[20:24], height)
		binary.BigEndian.PutUint32(b[29:33], crc32.ChecksumIEEE(b[12:29]))
		return b
	}
	for _, tc := range []struct {
		mime string
		body []byte
		ok   bool
	}{
		{"image/png", imageBytes.Bytes(), true},
		{"image/jpeg", jpegBytes.Bytes(), true},
		{"image/png", jpegBytes.Bytes(), false},
		{"image/jpeg", imageBytes.Bytes(), false},
		{"image/png", largePNG(4097, 1), false},
		{"image/png", largePNG(4096, 4096), false},
		{"image/svg+xml", []byte(`<svg/>`), false},
		{"image/png", []byte(`<html/>`), false},
		{"image/png", make([]byte, (2<<20)+1), false},
	} {
		f := podcastFixtureFetcher(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", tc.mime)
			w.Write(tc.body)
		})
		store, _ := openPodcastStore(filepath.Join(t.TempDir(), "jobs.json"))
		sub, err := store.saveSubscription("owner", "", podcastDiscovery{URL: "http://fixture.example/feed", ArtworkURL: "http://fixture.example/image?v=5"}, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		p := podcastService{store: store, sourceFetcher: &f}
		w := httptest.NewRecorder()
		p.handleArtwork(w, httptest.NewRequest("GET", "/", nil).WithContext(context.Background()), sub)
		if (w.Code == 200) != tc.ok {
			t.Fatalf("mime=%s status=%d", tc.mime, w.Code)
		}
		if _, err := store.subscription("other", sub.ID); err != errPodcastNotFound {
			t.Fatal("owner isolation")
		}
	}
}

func TestPodcastArtworkCachedPerSubscriptionWithRevalidation(t *testing.T) {
	var imageBytes bytes.Buffer
	png.Encode(&imageBytes, image.NewRGBA(image.Rect(0, 0, 4, 4)))
	hits := 0
	f := podcastFixtureFetcher(t, func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.Header().Set("Content-Type", "image/png")
		w.Write(imageBytes.Bytes())
	})
	store, _ := openPodcastStore(filepath.Join(t.TempDir(), "jobs.json"))
	discovery := podcastDiscovery{URL: "http://fixture.example/feed", ArtworkURL: "http://fixture.example/image.png"}
	sub, err := store.saveSubscription("owner", "", discovery, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	other, err := store.saveSubscription("other", "", discovery, time.Now())
	if err != nil || other.ID == sub.ID {
		t.Fatalf("distinct owner subscription expected: %v", err)
	}
	p := podcastService{store: store, sourceFetcher: &f}
	get := func(s podcastSubscription, etag string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "/", nil)
		if etag != "" {
			r.Header.Set("If-None-Match", etag)
		}
		w := httptest.NewRecorder()
		p.handleArtwork(w, r, s)
		return w
	}
	first := get(sub, "")
	if first.Code != 200 || first.Header().Get("Cache-Control") != "private, max-age=86400" || first.Header().Get("ETag") == "" {
		t.Fatalf("first: %d %v", first.Code, first.Header())
	}
	if second := get(sub, ""); second.Code != 200 || !bytes.Equal(second.Body.Bytes(), imageBytes.Bytes()) || hits != 1 {
		t.Fatalf("second response must come from cache: code=%d hits=%d", second.Code, hits)
	}
	if revalidated := get(sub, first.Header().Get("ETag")); revalidated.Code != http.StatusNotModified || revalidated.Body.Len() != 0 {
		t.Fatalf("matching ETag must revalidate: %d", revalidated.Code)
	}
	if get(other, ""); hits != 2 {
		t.Fatalf("another owner's subscription must not share the entry: hits=%d", hits)
	}
}
