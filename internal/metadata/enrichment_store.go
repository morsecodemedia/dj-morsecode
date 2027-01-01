package metadata

import (
	"sync"
	"time"
)

const enrichmentStoreLimit = 512

type EnrichmentStore struct {
	mu sync.RWMutex

	matches map[string]EnrichmentMatch
	order   []string
	next    int
}

func NewEnrichmentStore() *EnrichmentStore {

	return &EnrichmentStore{
		matches: make(
			map[string]EnrichmentMatch,
		),
	}

}

func (s *EnrichmentStore) Get(
	artist string,
	title string,
) (EnrichmentMatch, bool) {

	key := EnrichmentCacheKey(
		artist,
		title,
	)

	s.mu.RLock()
	defer s.mu.RUnlock()

	match, ok := s.matches[key]

	return match, ok

}

func (s *EnrichmentStore) Put(
	artist string,
	title string,
	match EnrichmentMatch,
) {

	key := EnrichmentCacheKey(
		artist,
		title,
	)

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.matches[key]; !exists {
		if len(s.order) == enrichmentStoreLimit {
			delete(s.matches, s.order[s.next])
			s.order[s.next] = key
			s.next = (s.next + 1) % enrichmentStoreLimit
		} else {
			s.order = append(s.order, key)
		}
	}
	s.matches[key] = match

}

func (s *EnrichmentStore) GetPlayback(item PlaybackItem) (EnrichmentMatch, bool) {
	return s.Get(item.Artist, playbackEnrichmentVersion(item))
}

func (s *EnrichmentStore) PutPlayback(item PlaybackItem, match EnrichmentMatch) {
	s.Put(item.Artist, playbackEnrichmentVersion(item), match)
}

func playbackEnrichmentVersion(item PlaybackItem) string {
	if item.Album == "" && item.Duration <= 0 {
		return item.Title
	}
	return normalizeEnrichmentKeyPart(item.Title) + "\x00" + normalizeEnrichmentKeyPart(item.Album) + "\x00" +
		item.Duration.Round(time.Second).String()
}
