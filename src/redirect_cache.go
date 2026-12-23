package proxy

import (
	"container/list"
	"log"
	"sync"
	"time"
)

type cachedLink struct {
	slug    string
	dest    link
	expires time.Time
}

type lookup struct {
	ready chan struct{}
	dest  link
	err   error
}

type resolver struct {
	store   *linkStore
	now     func() time.Time
	mu      sync.Mutex
	recent  list.List
	cache   map[string]*list.Element
	pending map[string]*lookup
}

func newResolver(store *linkStore) *resolver {
	return &resolver{store: store, now: time.Now, cache: make(map[string]*list.Element), pending: make(map[string]*lookup)}
}

// Only the request that fetched a destination from Notion fills shared KV.
// Other requests for the same slug share its result, including lookup errors.
func (s *resolver) resolve(slug string) (dest link, fill bool, err error) {
	s.mu.Lock()
	if e := s.cache[slug]; e != nil {
		hit := e.Value.(cachedLink)
		if s.now().Before(hit.expires) {
			s.recent.MoveToBack(e)
			s.mu.Unlock()
			return hit.dest, false, nil
		}
		s.recent.Remove(e)
		delete(s.cache, slug)
	}
	if p := s.pending[slug]; p != nil {
		s.mu.Unlock()
		<-p.ready
		return p.dest, false, p.err
	}
	p := &lookup{ready: make(chan struct{})}
	s.pending[slug] = p
	s.mu.Unlock()

	dest, err = s.store.get(slug)
	if err != nil {
		log.Printf("Redirect cache read failed: %v", err)
	}
	if err != nil || dest.Link == "" {
		dest, err = s.store.query(slug)
		fill = err == nil && dest.Link != ""
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if err == nil && dest.Link != "" {
		if s.recent.Len() >= 500 {
			oldest := s.recent.Remove(s.recent.Front()).(cachedLink)
			delete(s.cache, oldest.slug)
		}
		s.cache[slug] = s.recent.PushBack(cachedLink{slug, dest, s.now().Add(time.Minute)})
	}
	p.dest, p.err = dest, err
	delete(s.pending, slug)
	close(p.ready)
	return dest, fill, err
}
