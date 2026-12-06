package tavily_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kybernata/ky-tavily/internal/tavily"
)

func TestSearchRequestAndSources(t *testing.T) {
	for _, mode := range []string{"keyed", "keyless"} {
		t.Run(mode, func(t *testing.T) {
			n := 0
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				n++
				if r.Method != "POST" || r.URL.Path != "/search" {
					t.Error("incorrect endpoint")
				}
				var input map[string]any
				if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
					t.Error(err)
				}
				if input["include_answer"] != false || input["auto_parameters"] != false || input["include_usage"] != true || input["include_published_date"] != true || input["max_results"] != float64(0) || input["search_depth"] != "basic" {
					t.Errorf("unexpected request: %v", input)
				}
				if _, ok := input["api_key"]; ok {
					t.Error("credential in body")
				}
				if mode == "keyless" {
					if r.Header.Get("Authorization") != "" || r.Header.Get("X-Tavily-Access-Mode") != "keyless" {
						t.Error("keyless route changed")
					}
				} else if r.Header.Get("Authorization") != "Bearer test-secret" || r.Header.Get("X-Tavily-Access-Mode") != "" {
					t.Error("keyed route changed")
				}
				_, _ = fmt.Fprint(w, `{"query":"q","request_id":"req-37","usage":{"credits":1},"response_time":0.2,"results":[{"title":"Primary","url":"https://example.org/a","content":"test-secret excerpt","published_date":"2026-12-01","score":0.91},{"title":"Undated","url":"https://example.org/b","content":"second","published_date":null},{"url":"https://example.org/c"},{"new_shape":true}]}`)
			}))
			defer s.Close()
			maxResults := 0
			r, err := (tavily.Client{AccessMode: mode, APIKey: "test-secret", URL: s.URL + "/search"}).Search(context.Background(), tavily.Query{Query: "q", MaxResults: &maxResults})
			if err != nil {
				t.Fatal(err)
			}
			if n != 1 || len(r.Sources) != 3 || len(r.Warnings) != 2 || r.RequestID != "req-37" || string(r.Usage) != `{"credits":1}` || r.Sources[0].PublishedDate == nil || *r.Sources[0].PublishedDate != "2026-12-01" || r.Sources[1].PublishedDate != nil {
				t.Fatalf("mapping: %+v", r)
			}
			b, _ := json.Marshal(r)
			if strings.Contains(string(b), "test-secret") {
				t.Fatal("credential echoed")
			}
			if _, err := time.Parse(time.RFC3339, r.RetrievedAt); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestFailuresNeverRetryOrLeak(t *testing.T) {
	for _, status := range []int{401, 403, 429, 432, 433, 434, 500, 307} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			var calls atomic.Int32
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				calls.Add(1)
				w.Header().Set("Retry-After", "17")
				w.Header().Set("Location", "/redirect")
				w.WriteHeader(status)
				_, _ = fmt.Fprint(w, "test-secret private-body")
			}))
			defer s.Close()
			_, err := (tavily.Client{AccessMode: "keyed", APIKey: "test-secret", URL: s.URL}).Search(context.Background(), tavily.Query{Query: "public"})
			if err == nil || !strings.Contains(err.Error(), fmt.Sprint(status)) || strings.Contains(err.Error(), "test-secret") || strings.Contains(err.Error(), "private-body") || calls.Load() != 1 {
				t.Fatalf("calls=%d err=%v", calls.Load(), err)
			}
		})
	}
	var calls atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { calls.Add(1); _, _ = fmt.Fprint(w, `{"results":[]}`) }))
	defer s.Close()
	c := tavily.Client{AccessMode: "keyed", URL: s.URL}
	if _, err := c.Search(context.Background(), tavily.Query{Query: "public"}); err == nil || calls.Load() != 0 {
		t.Fatal("missing credential contacted service")
	}
	c.AccessMode = "keyless"
	r, err := c.Search(context.Background(), tavily.Query{Query: "public"})
	if err != nil || len(r.Sources) != 0 || len(r.Warnings) != 1 {
		t.Fatalf("empty: %+v %v", r, err)
	}
	for _, body := range []string{`{"results":[`, `{"results":null}`, `{"result":[]}`} {
		s2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = fmt.Fprint(w, body) }))
		c.URL = s2.URL
		if _, err := c.Search(context.Background(), tavily.Query{Query: "public"}); err == nil || !strings.Contains(err.Error(), "not retried") {
			t.Fatal("incomplete accepted")
		}
		s2.Close()
	}
}

func TestCancellationAfterDelivery(t *testing.T) {
	seen := make(chan struct{})
	var calls atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		calls.Add(1)
		close(seen)
		<-r.Context().Done()
	}))
	defer s.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := (tavily.Client{AccessMode: "keyless", URL: s.URL}).Search(ctx, tavily.Query{Query: "public"})
		done <- err
	}()
	<-seen
	cancel()
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "delivery may have occurred") || calls.Load() != 1 {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("cancellation stuck")
	}
}

func TestEscapedCredentialsRedactedFromDecodedResults(t *testing.T) {
	const key = "tvly-review-only-key"
	full := ""
	for _, r := range key {
		full += fmt.Sprintf(`\u%04x`, r)
	}
	for _, echo := range []string{`\u0074vly-review-only-key`, full} {
		t.Run(echo, func(t *testing.T) {
			body := fmt.Sprintf(`{"query":"before %s after","request_id":"%s","results":[{"title":"%s","url":"https://example.org/%s","content":"%s","published_date":"%s"},{"%s":["%s",{"nested":"%s"}]}],"usage":{"%s":{"echo":["%s",9007199254740993]},"credits":1},"response_time":{"%s":"%s"}}`, echo, echo, echo, echo, echo, echo, echo, echo, echo, echo, echo, echo, echo)
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = fmt.Fprint(w, body)
			}))
			defer s.Close()
			r, err := (tavily.Client{AccessMode: "keyed", APIKey: key, URL: s.URL}).Search(context.Background(), tavily.Query{Query: "public"})
			if err != nil {
				t.Fatal(err)
			}
			if r.Query != "before [REDACTED] after" || r.RequestID != "[REDACTED]" || len(r.Sources) != 1 || len(r.UnparsedSources) != 1 {
				t.Fatal("decoded typed fields or partial source mapping did not redact")
			}
			source := r.Sources[0]
			if source.Title != "[REDACTED]" || source.URL != "https://example.org/[REDACTED]" || source.Content != "[REDACTED]" || source.PublishedDate == nil || *source.PublishedDate != "[REDACTED]" {
				t.Fatal("escaped credential survived source mapping")
			}
			// These arbitrary JSON fields must redact keys as well as nested string
			// values without rounding unrelated numeric metadata.
			for name, check := range map[string]struct {
				got  json.RawMessage
				want string
			}{
				"usage":            {r.Usage, `{"[REDACTED]":{"echo":["[REDACTED]",9007199254740993]},"credits":1}`},
				"response_time":    {r.ResponseTime, `{"[REDACTED]":"[REDACTED]"}`},
				"unparsed_sources": {r.UnparsedSources[0], `{"[REDACTED]":["[REDACTED]",{"nested":"[REDACTED]"}]}`},
			} {
				if string(check.got) != check.want {
					t.Errorf("%s did not preserve redacted JSON/number", name)
				}
			}
		})
	}
}
