package proxy

import (
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"nextjs.org/go/proxy"
)

var Config = proxy.Config{
	Matcher: []proxy.Matcher{
		{Source: "/((?!api|_next/static|_next/image|favicon.ico).*)"},
	},
}

var redirects = newResolver(&linkStore{
	notion: apiClient{
		baseURL:       "https://api.notion.com/v1",
		token:         os.Getenv("NOTION_INTEGRATION_SECRET"),
		notionVersion: "2026-03-11",
		timeout:       10 * time.Second,
	},
	database: os.Getenv("NEXT_PUBLIC_NOTION_LINK_DATABASE_ID"),
	kv: apiClient{
		baseURL: os.Getenv("KV_REST_API_URL"),
		token:   os.Getenv("KV_REST_API_TOKEN"),
		timeout: 2 * time.Second,
	},
})

type writeMode int

const (
	noWrites writeMode = iota
	backgroundWrites
	flushThenWrite
)

func Proxy(w http.ResponseWriter, r *http.Request) {
	mode := noWrites
	if os.Getenv("VERCEL") == "1" && os.Getenv("NODE_ENV") != "development" {
		mode = flushThenWrite
	} else if os.Getenv("NODE_ENV") == "production" {
		mode = backgroundWrites
	}
	redirects.serve(w, r, mode)
}

func (s *resolver) serve(w http.ResponseWriter, r *http.Request, mode writeMode) {
	slug, rest, _ := strings.Cut(strings.TrimPrefix(r.URL.EscapedPath(), "/"), "/")
	switch slug {
	case "", "favicons", "fonts", "images", "svg", "login", "new", "favicon", "_next", "favicon.ico", "api":
		proxy.Next(w)
		return
	}
	if os.Getenv("CI") != "" || len(slug) > 128 {
		proxy.Next(w)
		return
	}

	dest, fill, err := s.resolve(slug)
	if err != nil {
		log.Printf("Redirect lookup failed: %v", err)
		http.Error(w, "Unable to resolve link", http.StatusBadGateway)
		return
	}
	if dest.Link == "" {
		name, _ := url.PathUnescape(slug)
		http.Redirect(w, r, "/new?slug="+url.QueryEscape(name), http.StatusTemporaryRedirect)
		return
	}

	segment, _, _ := strings.Cut(rest, "/")
	detail := segment == "detail"
	if detail {
		proxy.Next(w)
	} else {
		target, err := url.Parse(dest.Link)
		if err != nil || target.Host == "" || (target.Scheme != "https" && target.Scheme != "http" && target.Scheme != "ftp") {
			http.Error(w, "Invalid destination", http.StatusBadGateway)
			return
		}
		if r.URL.RawQuery != "" {
			if target.RawQuery != "" {
				target.RawQuery += "&"
			}
			target.RawQuery += r.URL.RawQuery
		}
		w.Header().Set("Location", target.String())
		w.WriteHeader(http.StatusTemporaryRedirect)
	}
	if mode == noWrites || (!fill && detail) {
		return
	}

	// A long-lived Next.js worker can immediately reuse its connection.
	// On Vercel, keep the invocation alive until the writes finish.
	if mode == backgroundWrites {
		go s.write(slug, dest, fill, detail)
		return
	}
	_ = http.NewResponseController(w).Flush()
	s.write(slug, dest, fill, detail)
}

func (s *resolver) write(slug string, dest link, fill, detail bool) {
	var writes sync.WaitGroup
	if fill {
		writes.Add(1)
		go func() {
			defer writes.Done()
			if err := s.store.put(slug, dest); err != nil {
				log.Printf("Redirect cache write failed: %v", err)
			}
		}()
	}
	if !detail {
		if err := s.store.increment(dest); err != nil {
			log.Printf("Redirect click count failed: %v", err)
		}
	}
	writes.Wait()
}
