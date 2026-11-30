package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
)

func TestFollowupSelectionRealHTTP(t *testing.T) {
	var calls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "models") {
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, `{"models":[{"slug":"offered","visibility":"list"}]}`)
			return
		}
		calls.Add(1)
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			http.Error(w, "bad", 400)
			return
		}
		data, _ := json.Marshal(body["input"])
		if !strings.Contains(string(data), "selection") {
			t.Error("selection missing from real provider wire")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, accountTranslationSSE(`{"answer":"Synthetic HTTP answer","revised_text":"bow arch","revised_source_text":null}`, true, "response.completed"))
	}))
	defer provider.Close()
	target, _ := url.Parse(provider.URL)
	_, h, browser, _, store := followupFixture(t, transportFunc(func(r *http.Request) (*http.Response, error) {
		request := r.Clone(r.Context())
		u := *r.URL
		u.Scheme = target.Scheme
		u.Host = target.Host
		request.URL = &u
		return provider.Client().Transport.RoundTrip(request)
	}))
	app := httptest.NewServer(h)
	defer app.Close()
	body := strings.TrimSuffix(followupValidBody, "}") + `,"current_source":"лук лук","current_translation":"bow bow","selection":{"field":"translation","unit":"UTF-16","start":4,"end":7,"text":"bow"}}`
	for _, status := range []int{201, 200} {
		request, _ := http.NewRequest("POST", app.URL+"/v1/translation-followups", strings.NewReader(body))
		request.AddCookie(&http.Cookie{Name: browserCookie, Value: browser})
		request.Header.Set("Origin", "https://example.com")
		request.Header.Set("X-CSRF-Token", browserCSRF(browser))
		response, err := app.Client().Do(request)
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(response.Body)
		response.Body.Close()
		if response.StatusCode != status {
			t.Fatalf("HTTP %d: %s", response.StatusCode, data)
		}
	}
	record, err := store.followupRecord("saved", nil)
	if err != nil || len(record.Followups) != 1 || record.Followups[0].Selection.Start != 4 || calls.Load() != 1 {
		t.Fatal("wire persistence/idempotency failed")
	}
}

func TestFollowupSelectionRejectsInvalidRangesBeforeProvider(t *testing.T) {
	_, h, browser, _, _ := followupFixture(t, transportFunc(func(r *http.Request) (*http.Response, error) {
		t.Fatal("invalid selection reached provider")
		return nil, nil
	}))
	for _, selection := range []string{
		`{"field":"translation","unit":"UTF-16","start":0,"end":1,"text":"😀"}`,
		`{"field":"translation","unit":"UTF-16","start":1,"end":2,"text":"😀"}`,
		`{"field":"translation","unit":"UTF-16","start":0,"end":99,"text":"😀"}`,
		`{"field":"translation","unit":"UTF-16","start":2,"end":2,"text":""}`,
		`{"field":"translation","unit":"UTF-16","start":-1,"end":2,"text":"😀"}`,
		`{"field":"translation","unit":"UTF-8","start":0,"end":2,"text":"😀"}`,
		`{"field":"other","unit":"UTF-16","start":0,"end":2,"text":"😀"}`,
		`{"field":"translation","unit":"UTF-16","start":3,"end":6,"text":"wrong"}`,
	} {
		body := strings.TrimSuffix(followupValidBody, "}") + `,"current_source":"лук","current_translation":"😀 bow bow","selection":` + selection + `}`
		if w := followupCall(h, browser, body); w.Code != 400 {
			t.Errorf("invalid selection accepted %d: %s", w.Code, selection)
		}
	}
}

func TestFollowupSelectionStructuredOccurrence(t *testing.T) {
	calls := 0
	_, h, browser, _, store := followupFixture(t, transportFunc(func(r *http.Request) (*http.Response, error) {
		if strings.Contains(r.URL.Path, "models") {
			return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"models":[{"slug":"offered","visibility":"list"}]}`))}, nil
		}
		calls++
		var body struct {
			Instructions string
			Input        []map[string]string
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		encoded, _ := json.Marshal(body.Input)
		if !strings.Contains(string(encoded), `selection`) || strings.Contains(body.Instructions, "bow bow") {
			t.Fatal("selection missing or trusted")
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(accountTranslationSSE(`{"answer":"Second occurrence","revised_text":"bow arch","revised_source_text":null}`, true, "response.completed")))}, nil
	}))
	body := strings.TrimSuffix(followupValidBody, "}") + `,"current_source":"лук","current_translation":"😀 bow bow","selection":{"field":"translation","unit":"UTF-16","start":7,"end":10,"text":"bow"}}`
	w := followupCall(h, browser, body)
	if w.Code != 201 {
		t.Fatalf("structured selection rejected: %d %s", w.Code, w.Body.String())
	}
	if w = followupCall(h, browser, body); w.Code != 200 || calls != 1 {
		t.Fatal("retry not idempotent")
	}
	other := strings.Replace(strings.Replace(body, `"start":7`, `"start":3`, 1), `"end":10`, `"end":6`, 1)
	if w = followupCall(h, browser, other); w.Code != 409 || calls != 1 {
		t.Fatal("different occurrence reused request")
	}
	record, err := store.followupRecord("saved", nil)
	if err != nil || len(record.Followups) != 1 {
		t.Fatal("missing saved turn")
	}
	data, _ := json.Marshal(record.Followups[0])
	var saved map[string]any
	_ = json.Unmarshal(data, &saved)
	if saved["selection"] == nil || saved["question"] != "оружие" {
		t.Fatalf("literal question or metadata lost: %s", data)
	}
}
