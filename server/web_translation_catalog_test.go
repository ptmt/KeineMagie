package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Exercise the real cookie/CSRF HTTP adapter; only upstream inference is synthetic.
func TestBrowserTranslationDoesNotRequireAdvisoryCatalog(t *testing.T) {
	t.Setenv("WEB_ORIGIN", "https://example.com")
	key := t.TempDir() + "/key"
	if err := os.WriteFile(key, []byte(strings.Repeat("k", 32)), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PROVIDER_KEY_FILE", key)
	var catalogs, translations atomic.Int32
	cfg := &serverConfig{authPath: t.TempDir() + "/auth.json", historyPath: t.TempDir() + "/history.json", httpClient: &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		status, body := 503, `{}`
		if strings.HasSuffix(r.URL.Path, "/models") {
			catalogs.Add(1)
		}
		if strings.HasSuffix(r.URL.Path, "/responses") {
			translations.Add(1)
			var payload struct {
				Model string `json:"model"`
			}
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || payload.Model != preferredTranslationModel {
				t.Errorf("unexpected translation model %q", payload.Model)
			}
			status, body = 200, accountTranslationSSE(`{"text":"synthetic translation"}`, true, "response.completed")
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
	})}}
	h, err := newHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}
	token, owner, err := cfg.auth.store.create("synthetic", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	browser, err := cfg.auth.store.createBrowser(token, owner.UserID, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err = cfg.provider.save(owner.UserID, providerCredential{AccessToken: "synthetic", Expires: time.Now().Add(time.Hour), ConnectionID: "synthetic"}); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(h)
	defer server.Close()
	call := func(csrf string) int {
		r, err := http.NewRequest("POST", server.URL+"/v1/translations", strings.NewReader(`{"text":"fixture","source_language":"de","target_language":"ru"}`))
		if err != nil {
			t.Fatal(err)
		}
		r.AddCookie(&http.Cookie{Name: browserCookie, Value: browser})
		r.Header.Set("Origin", "https://example.com")
		r.Header.Set("X-CSRF-Token", csrf)
		r.Header.Set("Content-Type", "application/json")
		response, err := server.Client().Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		io.Copy(io.Discard, response.Body)
		return response.StatusCode
	}
	if status := call(""); status != 403 || translations.Load() != 0 {
		t.Fatalf("CSRF bypass: status=%d inference=%d", status, translations.Load())
	}
	if status := call(browserCSRF(browser)); status != 201 {
		t.Fatalf("explicit browser translation blocked by advisory catalog: status=%d catalogs=%d inference=%d", status, catalogs.Load(), translations.Load())
	}
	if catalogs.Load() != 0 || translations.Load() != 1 {
		t.Fatalf("catalog=%d inference=%d", catalogs.Load(), translations.Load())
	}
}
