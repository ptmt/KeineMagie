package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestSummaryTransport(t *testing.T) {
	p, j, _ := summaryWorkerFixture(t)
	j.SummaryWork = newSummaryEvidenceWork(j)
	ev, _ := summaryEvidenceForStep(j, learningStep{IDs: []int{0}}, nil)
	input := summaryEvidenceInput(j, ev, nil)
	provider := p.cfg.provider
	provider.client.Timeout = time.Minute
	for _, tc := range []struct {
		name, want string
		status     int
		body       string
		err        error
	}{
		{"slow-success", "", 200, `data: {"type":"response.completed","response":{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"ok"}]}]}}`, nil},
		{"timeout", "cause=timeout", 0, "", context.DeadlineExceeded},
		{"transport", "cause=transport", 0, "", errors.New("PRIVATE")},
		{"rejection", "cause=http status=429", 429, "PRIVATE", nil},
		{"cut", "cause=stream", 200, "data: PRIVATE", nil},
		{"incomplete", "cause=provider_incomplete", 200, `data: {"type":"response.incomplete"}`, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			old := log.Writer()
			log.SetOutput(&buf)
			defer log.SetOutput(old)
			charges, sends := 0, 0
			provider.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
				sends++
				deadline, ok := r.Context().Deadline()
				if !ok || time.Until(deadline) < 170*time.Second || time.Until(deadline) > 180*time.Second {
					t.Error("summary lacks separate three-minute deadline")
				}
				if tc.err != nil {
					return nil, tc.err
				}
				return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body + "\n\n")), Header: make(http.Header)}, nil
			})
			text, err := provider.learningGenerate(context.Background(), "PRIVATE", "synthetic", input, func(time.Time) error { charges++; return nil }, true)
			if sends != 1 || charges != 1 || provider.client.Timeout != time.Minute {
				t.Fatal("retry or shared timeout change")
			}
			if tc.want == "" {
				if err != nil || text != "ok" || buf.Len() != 0 {
					t.Fatal("success rejected or logged")
				}
				return
			}
			if err == nil || !strings.Contains(buf.String(), tc.want) || strings.Contains(buf.String(), "PRIVATE") {
				t.Errorf("missing or unsafe diagnostics: %q", buf.String())
			}
		})
	}
}
