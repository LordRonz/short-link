package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"
)

// Keep the JSON shape shared with the TypeScript Notion client and existing KV entries.
type link struct {
	PageID string `json:"pageId"`
	Slug   string `json:"slug"`
	Link   string `json:"link"`
	Count  int    `json:"count"`
}

type linkStore struct {
	notion, kv apiClient
	database   string
	mu         sync.Mutex
	source     string
}

type apiClient struct {
	baseURL, token, notionVersion string
	timeout                       time.Duration
}

// Reuse idle connections across concurrent click updates. The default
// transport keeps only two per host, even during a burst of redirects.
var upstream = &http.Client{Transport: func() *http.Transport {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxIdleConnsPerHost = 100
	return transport
}()}

func (api apiClient) request(method, path string, body, out any) error {
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			return err
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), api.timeout)
	defer cancel()
	for attempt := 0; ; attempt++ {
		req, err := http.NewRequestWithContext(ctx, method, api.baseURL+path, bytes.NewReader(buf.Bytes()))
		if err != nil {
			return errors.New("invalid service URL")
		}
		req.Header.Set("Authorization", "Bearer "+api.token)
		req.Header.Set("Content-Type", "application/json")
		if api.notionVersion != "" {
			req.Header.Set("Notion-Version", api.notionVersion)
		}
		res, err := upstream.Do(req)
		if err != nil {
			return errors.New("service request failed")
		}
		status := res.StatusCode
		if status/100 == 2 {
			defer res.Body.Close()
			if out == nil {
				_, err = io.Copy(io.Discard, res.Body)
				return err
			}
			return json.NewDecoder(res.Body).Decode(out)
		}
		res.Body.Close()
		// Match the Notion SDK's bounded retries. Only replay writes when
		// Notion explicitly rejects them due to throttling or overload.
		transient := status == 429 || status == 529 ||
			(method == "GET" && (status == 500 || status == 502 || status == 503 || status == 504))
		if api.notionVersion == "" || attempt >= 2 || !transient {
			return fmt.Errorf("service returned HTTP %d", status)
		}
		delay := time.Second << attempt
		if seconds, err := strconv.Atoi(res.Header.Get("Retry-After")); err == nil && seconds >= 0 {
			delay = time.Duration(seconds) * time.Second
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
	}
}

func (s *linkStore) command(args ...any) (*string, error) {
	if s.kv.baseURL == "" || s.kv.token == "" {
		return nil, errors.New("KV not configured")
	}
	var reply struct {
		Result *string
		Error  string
	}
	if err := s.kv.request("POST", "", args, &reply); err != nil {
		return nil, err
	}
	if reply.Error != "" {
		return nil, errors.New("KV command failed")
	}
	return reply.Result, nil
}

func (s *linkStore) get(slug string) (link, error) {
	result, err := s.command("GET", slug)
	if err != nil || result == nil {
		return link{}, err
	}
	var dest link
	err = json.Unmarshal([]byte(*result), &dest)
	return dest, err
}

func (s *linkStore) put(slug string, dest link) error {
	value, err := json.Marshal(dest)
	if err != nil {
		return err
	}
	_, err = s.command("SET", slug, string(value), "EX", 300)
	return err
}

func (s *linkStore) dataSource() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.source != "" {
		return s.source, nil
	}
	if s.database == "" || s.notion.token == "" {
		return "", errors.New("Notion not configured")
	}
	var database struct {
		Sources []struct{ ID string } `json:"data_sources"`
	}
	if err := s.notion.request("GET", "/databases/"+url.PathEscape(s.database), nil, &database); err != nil {
		return "", err
	}
	if len(database.Sources) != 1 || database.Sources[0].ID == "" {
		return "", errors.New("expected one Notion data source")
	}
	s.source = database.Sources[0].ID
	return s.source, nil
}

type text []struct {
	Value string `json:"plain_text"`
}

func (t text) first() string {
	if len(t) == 0 {
		return ""
	}
	return t[0].Value
}

func (s *linkStore) query(slug string) (link, error) {
	id, err := s.dataSource()
	if err != nil {
		return link{}, err
	}
	body := map[string]any{
		"filter":    map[string]any{"property": "slug", "title": map[string]string{"equals": slug}},
		"page_size": 1,
	}
	var data struct {
		Results []struct {
			ID         string
			Properties map[string]struct {
				Title    text
				RichText text `json:"rich_text"`
			}
		}
	}
	if err := s.notion.request("POST", "/data_sources/"+url.PathEscape(id)+"/query", body, &data); err != nil {
		return link{}, err
	}
	if len(data.Results) == 0 {
		return link{}, nil
	}
	row := data.Results[0]
	p := row.Properties
	count, _ := strconv.Atoi(p["count"].RichText.first())
	return link{PageID: row.ID, Slug: p["slug"].Title.first(), Link: p["link"].RichText.first(), Count: count}, nil
}

func (s *linkStore) increment(dest link) error {
	// Cached counts are stale. Read the latest value before updating Notion.
	if dest.Slug != "" {
		fresh, err := s.query(dest.Slug)
		if err != nil {
			return err
		}
		if fresh.PageID != "" {
			dest = fresh
		}
	}
	if dest.PageID == "" || s.notion.token == "" {
		return errors.New("missing Notion page or credential")
	}
	content := map[string]string{"content": strconv.Itoa(dest.Count + 1)}
	count := map[string]any{"rich_text": []any{map[string]any{"text": content}}}
	body := map[string]any{"properties": map[string]any{"count": count}}
	return s.notion.request("PATCH", "/pages/"+url.PathEscape(dest.PageID), body, nil)
}
