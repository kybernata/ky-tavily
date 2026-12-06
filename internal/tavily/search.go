// Package tavily implements the shared, search-only Tavily boundary.
package tavily

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Endpoint is the one production HTTP service; tests supply Client.URL.
const Endpoint = "https://api.tavily.com/search"

// Query is shared by the CLI and SDK-generated MCP input schema (port spec §1).
type Query struct {
	Query       string `json:"query" jsonschema:"Public-information search query. Do not include secrets or private conversation content."`
	MaxResults  *int   `json:"max_results,omitempty" jsonschema:"Maximum sources, 0 through 20. Default 5; this is a vendor response-size parameter, not a usage budget."`
	SearchDepth string `json:"search_depth,omitempty" jsonschema:"basic (default), fast, ultra-fast, or advanced. Advanced uses two vendor credits instead of one."`
	Topic       string `json:"topic,omitempty" jsonschema:"general (default), news, or finance"`
	TimeRange   string `json:"time_range,omitempty" jsonschema:"Optional publication window: day, week, month, or year. Undated results can remain."`
}

// Validate enforces the vendor's query/response-size ranges, not usage quotas.
func (q Query) Validate() error {
	if strings.TrimSpace(q.Query) == "" {
		return errors.New("query must not be empty")
	}
	if q.MaxResults != nil && (*q.MaxResults < 0 || *q.MaxResults > 20) {
		return errors.New("max_results must be 0 through 20 (Tavily API range)")
	}
	for _, f := range []struct {
		value   string
		allowed []string
		name    string
	}{
		{q.SearchDepth, []string{"", "basic", "fast", "ultra-fast", "advanced"}, "search_depth"},
		{q.Topic, []string{"", "general", "news", "finance"}, "topic"},
		{q.TimeRange, []string{"", "day", "week", "month", "year"}, "time_range"},
	} {
		ok := false
		for _, v := range f.allowed {
			if f.value == v {
				ok = true
			}
		}
		if !ok {
			return fmt.Errorf("invalid %s", f.name)
		}
	}
	return nil
}

// Source retains vendor evidence; excerpts and dates are not page verification.
type Source struct {
	Title         string   `json:"title"`
	URL           string   `json:"url"`
	Content       string   `json:"content"`
	Score         *float64 `json:"score,omitempty"`
	PublishedDate *string  `json:"published_date,omitempty"`
}

// Result preserves partial sources and exact arbitrary JSON metadata.
type Result struct {
	Query           string            `json:"query"`
	Sources         []Source          `json:"sources"`
	RequestID       string            `json:"request_id,omitempty"`
	Usage           json.RawMessage   `json:"usage,omitempty"`
	ResponseTime    json.RawMessage   `json:"response_time,omitempty"`
	RetrievedAt     string            `json:"retrieved_at"`
	AccessMode      string            `json:"access_mode"`
	Warnings        []string          `json:"warnings,omitempty"`
	UnparsedSources []json.RawMessage `json:"unparsed_sources,omitempty"`
}

// Client uses explicit access mode and performs no fallback or automatic replay.
type Client struct {
	AccessMode string
	APIKey     string
	// HTTP and URL permit tests without changing the executable's service target.
	HTTP *http.Client
	URL  string
}

// Validate fails locally when keyed access has no credential.
func (c Client) Validate() error {
	if c.AccessMode != "keyed" && c.AccessMode != "keyless" {
		return errors.New("access mode must be keyed or keyless")
	}
	if c.AccessMode == "keyed" && strings.TrimSpace(c.APIKey) == "" {
		return errors.New("missing TAVILY_API_KEY for keyed access; keyless access must be selected explicitly")
	}
	return nil
}

// Search sends one HTTP request and maps decoded/redacted source evidence.
func (c Client) Search(ctx context.Context, q Query) (*Result, error) {
	if err := q.Validate(); err != nil {
		return nil, err
	}
	if err := c.Validate(); err != nil {
		return nil, err
	}
	if q.MaxResults == nil {
		n := 5
		q.MaxResults = &n
	}
	if q.SearchDepth == "" {
		q.SearchDepth = "basic"
	}
	if q.Topic == "" {
		q.Topic = "general"
	}
	payload := struct {
		Query
		IncludeAnswer        bool `json:"include_answer"`
		AutoParameters       bool `json:"auto_parameters"`
		IncludeUsage         bool `json:"include_usage"`
		IncludePublishedDate bool `json:"include_published_date"`
	}{Query: q, IncludeUsage: true, IncludePublishedDate: true}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	url := c.URL
	if url == "" {
		url = Endpoint
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, errors.New("cannot construct Tavily request")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "ky-tavily/dev")
	if c.AccessMode == "keyless" {
		req.Header.Set("X-Tavily-Access-Mode", "keyless")
	} else {
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}
	h := http.Client{}
	if c.HTTP != nil {
		h = *c.HTTP
	}
	// A service redirect must not forward credentials or silently change service.
	h.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := h.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("tavily request canceled: %w; delivery may have occurred; not retried", ctx.Err())
		}
		return nil, errors.New("tavily transport failure; delivery may have occurred; not retried")
	}
	defer func() { _ = resp.Body.Close() }() // Read/parse failures carry the delivery verdict; Close cannot undo it.
	if resp.StatusCode != http.StatusOK {
		// Vendor error bodies can echo credentials or input. Return stable status instead.
		kind := "service error"
		switch resp.StatusCode {
		case 401, 403:
			kind = "authentication/authorization refused"
		case 429:
			kind = "rate limited"
		case 432, 433:
			kind = "vendor plan limit reached"
		case 434:
			kind = "vendor capacity unavailable"
		}
		retryAfter := resp.Header.Get("Retry-After")
		if c.APIKey != "" && strings.Contains(retryAfter, c.APIKey) {
			retryAfter = ""
		}
		return nil, fmt.Errorf("tavily %s (HTTP %d); not retried; Retry-After=%q", kind, resp.StatusCode, safeHeader(retryAfter))
	}
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, errors.New("incomplete Tavily response; delivery may have occurred; not retried")
	}
	// Redact decoded strings/keys, not serialized spellings: JSON permits any
	// character to be Unicode-escaped. UseNumber preserves arbitrary metadata.
	if c.APIKey != "" {
		decoder := json.NewDecoder(bytes.NewReader(b))
		decoder.UseNumber()
		var value, trailing any
		if decoder.Decode(&value) != nil || decoder.Decode(&trailing) != io.EOF {
			return nil, errors.New("invalid/incomplete Tavily JSON response; not retried")
		}
		b, err = json.Marshal(redact(value, c.APIKey))
		if err != nil {
			return nil, errors.New("invalid Tavily JSON response; not retried")
		}
	}
	var wire struct {
		Query        string            `json:"query"`
		Results      []json.RawMessage `json:"results"`
		RequestID    string            `json:"request_id"`
		Usage        json.RawMessage   `json:"usage"`
		ResponseTime json.RawMessage   `json:"response_time"`
	}
	if json.Unmarshal(b, &wire) != nil || wire.Results == nil {
		return nil, errors.New("invalid/incomplete Tavily JSON response (results array required); not retried")
	}
	r := &Result{Query: wire.Query, Sources: []Source{}, RequestID: wire.RequestID, Usage: wire.Usage, ResponseTime: wire.ResponseTime, RetrievedAt: time.Now().UTC().Format(time.RFC3339), AccessMode: c.AccessMode}
	if r.Query == "" {
		r.Query = q.Query
	}
	for i, raw := range wire.Results {
		var s Source
		if json.Unmarshal(raw, &s) != nil || s.URL == "" {
			r.Warnings = append(r.Warnings, fmt.Sprintf("source %d has an unsupported shape or missing URL; retained in unparsed_sources, not treated as a verified citation", i+1))
			r.UnparsedSources = append(r.UnparsedSources, raw)
			continue
		}
		if s.Content == "" {
			r.Warnings = append(r.Warnings, fmt.Sprintf("source %d has no excerpt; read the URL before relying on its claims", i+1))
		}
		r.Sources = append(r.Sources, s)
	}
	if len(wire.Results) == 0 {
		r.Warnings = append(r.Warnings, "no results returned; this does not establish that the claim is false")
	}
	return r, nil
}

func redact(value any, key string) any {
	switch v := value.(type) {
	case string:
		return strings.ReplaceAll(v, key, "[REDACTED]")
	case []any:
		for i := range v {
			v[i] = redact(v[i], key)
		}
	case map[string]any:
		out := make(map[string]any, len(v))
		for name, item := range v {
			out[strings.ReplaceAll(name, key, "[REDACTED]")] = redact(item, key)
		}
		return out
	}
	return value
}

func safeHeader(s string) string {
	if s == "" {
		return ""
	}
	if seconds, err := strconv.ParseUint(s, 10, 64); err == nil {
		return strconv.FormatUint(seconds, 10)
	}
	if date, err := http.ParseTime(s); err == nil {
		return date.UTC().Format(http.TimeFormat)
	}
	return "unavailable"
}
