package wa

import "sync"

// SentIDs recuerda los últimos IDs enviados por el bot para ignorar su eco (anti-bucle).
type SentIDs struct {
	mu    sync.Mutex
	max   int
	order []string
	set   map[string]struct{}
}

func NewSentIDs(max int) *SentIDs {
	return &SentIDs{max: max, set: map[string]struct{}{}}
}

func (s *SentIDs) Add(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.set[id]; ok {
		return
	}
	s.set[id] = struct{}{}
	s.order = append(s.order, id)
	for len(s.order) > s.max {
		delete(s.set, s.order[0])
		s.order = s.order[1:]
	}
}

func (s *SentIDs) Has(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.set[id]
	return ok
}
