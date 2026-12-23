package proxy

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type backend struct {
	gets, sets, discoveries, queries, updates        atomic.Int32
	cached, missing, failRead, failQuery, failWrites atomic.Bool
	blockQuery, blockWrites                          chan struct{}
}

const destination = "https://example.com/path?x=old&label=a%20b#section"

func fixture(t *testing.T) (*resolver, *backend) {
	t.Helper()
	t.Setenv("CI", "")
	b := &backend{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/kv" {
			if r.Header.Get("Authorization") != "Bearer kv" || r.Method != "POST" {
				t.Error("invalid KV request")
			}
			var cmd []any
			if err := json.NewDecoder(r.Body).Decode(&cmd); err != nil || len(cmd) < 2 {
				t.Error("invalid command")
				return
			}
			switch cmd[0] {
			case "GET":
				b.gets.Add(1)
				if b.failRead.Load() {
					w.WriteHeader(503)
					return
				}
				if b.cached.Load() {
					value, _ := json.Marshal(link{PageID: "old", Slug: cmd[1].(string), Link: destination, Count: 1})
					json.NewEncoder(w).Encode(map[string]string{"result": string(value)})
				} else {
					fmt.Fprint(w, `{"result":null}`)
				}
			case "SET":
				b.sets.Add(1)
				var value link
				if len(cmd) != 5 || cmd[3] != "EX" || cmd[4] != float64(300) || json.Unmarshal([]byte(cmd[2].(string)), &value) != nil || value.Slug != cmd[1] || value.Count != 2 || value.Link != destination || value.PageID != "page" {
					t.Errorf("invalid cache write %v", cmd)
				}
				if b.blockWrites != nil {
					<-b.blockWrites
				}
				if b.failWrites.Load() {
					w.WriteHeader(503)
					return
				}
				fmt.Fprint(w, `{"result":"OK"}`)
			default:
				t.Errorf("unexpected KV command %v", cmd)
			}
			return
		}
		if r.Header.Get("Authorization") != "Bearer notion" || r.Header.Get("Notion-Version") != "2026-03-11" {
			t.Error("invalid Notion headers")
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /databases/db":
			b.discoveries.Add(1)
			fmt.Fprint(w, `{"data_sources":[{"id":"source"}]}`)
		case "POST /data_sources/source/query":
			b.queries.Add(1)
			var body struct {
				Filter struct {
					Property string
					Title    struct{ Equals string }
				}
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Filter.Property != "slug" {
				t.Error("bad slug filter")
			}
			slug := body.Filter.Title.Equals
			if slug == "first" && b.blockQuery != nil {
				<-b.blockQuery
			}
			if b.failQuery.Load() {
				w.WriteHeader(503)
				return
			}
			if b.missing.Load() {
				fmt.Fprint(w, `{"results":[]}`)
				return
			}
			fmt.Fprintf(w, `{"results":[{"id":"page","properties":{"slug":{"title":[{"plain_text":%q}]},"link":{"rich_text":[{"plain_text":%q}]},"count":{"rich_text":[{"plain_text":"2"}]}}}]}`, slug, destination)
		case "PATCH /pages/page":
			b.updates.Add(1)
			var body struct {
				Properties struct {
					Count struct {
						Text []struct{ Text struct{ Content string } } `json:"rich_text"`
					}
				}
			}
			if json.NewDecoder(r.Body).Decode(&body) != nil || len(body.Properties.Count.Text) != 1 || body.Properties.Count.Text[0].Text.Content != "3" {
				t.Error("expected refreshed count + 1")
			}
			if b.blockWrites != nil {
				<-b.blockWrites
			}
			if b.failWrites.Load() {
				w.WriteHeader(503)
				return
			}
			fmt.Fprint(w, `{}`)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
		}
	}))
	t.Cleanup(server.Close)
	return newResolver(&linkStore{
		database: "db",
		notion:   apiClient{baseURL: server.URL, token: "notion", notionVersion: "2026-03-11", timeout: 5 * time.Second},
		kv:       apiClient{baseURL: server.URL + "/kv", token: "kv", timeout: 5 * time.Second},
	}), b
}

func send(s *resolver, path string, prod bool) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	mode := noWrites
	if prod {
		mode = flushThenWrite
	}
	s.serve(w, httptest.NewRequest("GET", "https://short.example"+path, nil), mode)
	return w
}

func check(t *testing.T, w *httptest.ResponseRecorder, want string) {
	t.Helper()
	if w.Code != 307 || w.Header().Get("Location") != want {
		t.Errorf("got %d %q, expected 307 %q", w.Code, w.Header().Get("Location"), want)
	}
}

func TestRedirectsShareLookupAndCountEveryClick(t *testing.T) {
	s, b := fixture(t)
	var wg sync.WaitGroup
	for range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			check(t, send(s, "/shared?x=new&ref=hello%20world", true), "https://example.com/path?x=old&label=a%20b&x=new&ref=hello%20world#section")
		}()
	}
	wg.Wait()
	if b.gets.Load() != 1 || b.discoveries.Load() != 1 || b.queries.Load() != 11 || b.sets.Load() != 1 || b.updates.Load() != 10 {
		t.Fatal("expected one fill and ten read/update pairs")
	}
}

func TestUnrelatedSlugsProceedIndependently(t *testing.T) {
	s, b := fixture(t)
	b.blockQuery = make(chan struct{})
	defer close(b.blockQuery)
	done := make(chan struct{})
	go func() { send(s, "/first", false); close(done) }()
	deadline := time.Now().Add(time.Second)
	for b.queries.Load() == 0 {
		if time.Now().After(deadline) {
			t.Fatal("first lookup did not start")
		}
		time.Sleep(time.Millisecond)
	}
	check(t, send(s, "/second", false), destination)
	select {
	case <-done:
		t.Fatal("first lookup should still be blocked")
	default:
	}
}

func TestRedirectSentBeforeWritesComplete(t *testing.T) {
	s, b := fixture(t)
	b.blockWrites = make(chan struct{})
	app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { s.serve(w, r, flushThenWrite) }))
	defer app.Close()
	defer close(b.blockWrites)
	client := &http.Client{Timeout: time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for range 2 {
		res, err := client.Get(app.URL + "/blocked")
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != 307 || res.Header.Get("Location") != destination {
			t.Fatal("redirect failed")
		}
	}
	deadline := time.Now().Add(time.Second)
	for b.sets.Load() != 1 || b.updates.Load() != 2 {
		if time.Now().After(deadline) {
			t.Fatal("cache writes and clicks must run independently")
		}
		time.Sleep(time.Millisecond)
	}
}

func TestCacheHitRefreshesCountOnly(t *testing.T) {
	s, b := fixture(t)
	b.cached.Store(true)
	for range 2 {
		check(t, send(s, "/cached", true), destination)
	}
	if b.gets.Load() != 1 || b.sets.Load() != 0 || b.queries.Load() != 2 || b.updates.Load() != 2 {
		t.Fatal("expected memory hit and two fresh click counts")
	}
}

func TestCacheAndAnalyticsFailures(t *testing.T) {
	s, b := fixture(t)
	b.failRead.Store(true)
	b.failWrites.Store(true)
	for range 2 {
		check(t, send(s, "/fallback", true), destination)
	}
	if b.gets.Load() != 1 || b.sets.Load() != 1 || b.updates.Load() != 2 {
		t.Fatal("failed writes should not affect memory hits or other writes")
	}
}

func TestMissingAndFailedLookupsAreRetried(t *testing.T) {
	s, b := fixture(t)
	b.failQuery.Store(true)
	if w := send(s, "/retry", true); w.Code != 502 {
		t.Fatal("expected lookup error")
	}
	b.failQuery.Store(false)
	b.missing.Store(true)
	check(t, send(s, "/retry?ignored=1", true), "/new?slug=retry")
	check(t, send(s, "/retry/detail", true), "/new?slug=retry")
	b.missing.Store(false)
	if w := send(s, "/retry/detail", true); w.Header().Get("x-middleware-next") != "1" {
		t.Fatal("detail page must continue")
	}
	if b.updates.Load() != 0 || b.sets.Load() != 1 || b.gets.Load() != 4 {
		t.Fatal("misses must not cache or count, details should fill only")
	}
	check(t, send(s, "/retry", true), destination)
	if b.gets.Load() != 4 || b.updates.Load() != 1 {
		t.Fatal("detail did not prime cache")
	}
}

func TestMemoryExpiryAndDevelopment(t *testing.T) {
	s, b := fixture(t)
	now := time.Now()
	s.now = func() time.Time { return now }
	check(t, send(s, "/dev", false), destination)
	now = now.Add(59 * time.Second)
	check(t, send(s, "/dev", false), destination)
	if b.gets.Load() != 1 {
		t.Fatal("expected a hit")
	}
	now = now.Add(time.Second)
	check(t, send(s, "/dev", false), destination)
	if b.gets.Load() != 2 || b.sets.Load() != 0 || b.updates.Load() != 0 {
		t.Fatal("hits must not extend expiry or cause development writes")
	}
}

func TestMemoryEviction(t *testing.T) {
	s, b := fixture(t)
	b.cached.Store(true)
	for i := range 500 {
		send(s, fmt.Sprintf("/entry-%d", i), false)
	}
	for _, i := range []int{0, 500, 0, 1} {
		send(s, fmt.Sprintf("/entry-%d", i), false)
	}
	if b.gets.Load() != 502 {
		t.Fatalf("expected eviction of entry-1, got %d lookups", b.gets.Load())
	}
}

func TestPassThrough(t *testing.T) {
	s, b := fixture(t)
	for _, path := range []string{"/", "/favicons/icon", "/fonts/f", "/images/a", "/svg/x", "/login", "/new", "/favicon", "/_next/static/app", "/favicon.ico", "/api/link", "/" + strings.Repeat("a", 129), "/guarded"} {
		if path == "/guarded" {
			t.Setenv("CI", "true")
		}
		if send(s, path, true).Header().Get("x-middleware-next") != "1" {
			t.Errorf("expected pass through for %s", path)
		}
	}
	if b.gets.Load() != 0 || b.queries.Load() != 0 {
		t.Fatal("pass through must not fetch data")
	}
}

func TestNotionThrottlingRetriesWithBody(t *testing.T) {
	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body["slug"] != "example" {
			t.Error("lost request body")
		}
		if attempts.Add(1) == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(429)
			return
		}
		fmt.Fprint(w, `{}`)
	}))
	defer server.Close()
	api := apiClient{baseURL: server.URL, notionVersion: "2026-03-11", timeout: time.Second}
	if err := api.request("POST", "/", map[string]string{"slug": "example"}, nil); err != nil || attempts.Load() != 2 {
		t.Fatalf("expected one retry, got %d requests, error %v", attempts.Load(), err)
	}
}

func TestSelfHostedRedirectReturnsWhileClickBlocked(t *testing.T) {
	s, b := fixture(t)
	b.cached.Store(true)
	b.blockWrites = make(chan struct{})
	defer close(b.blockWrites)
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		w := httptest.NewRecorder()
		s.serve(w, httptest.NewRequest("GET", "https://short.example/bg", nil), backgroundWrites)
		done <- w
	}()
	select {
	case w := <-done:
		check(t, w, destination)
	case <-time.After(time.Second):
		t.Fatal("click blocked redirect")
	}
	deadline := time.Now().Add(time.Second)
	for b.updates.Load() == 0 {
		if time.Now().After(deadline) {
			t.Fatal("click was not sent")
		}
		time.Sleep(time.Millisecond)
	}
}
