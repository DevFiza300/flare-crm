package events

import (
	"sync"

	"github.com/robinov/flare/internal/domain"
)

type Hub struct {
	mu   sync.RWMutex
	subs map[int64]map[chan domain.LiveEvent]struct{}
}

func NewHub() *Hub {
	return &Hub{subs: make(map[int64]map[chan domain.LiveEvent]struct{})}
}

func (h *Hub) Subscribe(orgID int64) chan domain.LiveEvent {
	ch := make(chan domain.LiveEvent, 16)
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.subs[orgID] == nil {
		h.subs[orgID] = make(map[chan domain.LiveEvent]struct{})
	}
	h.subs[orgID][ch] = struct{}{}
	return ch
}

func (h *Hub) Unsubscribe(orgID int64, ch chan domain.LiveEvent) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if set, ok := h.subs[orgID]; ok {
		delete(set, ch)
		close(ch)
		if len(set) == 0 {
			delete(h.subs, orgID)
		}
	}
}

func (h *Hub) Publish(ev domain.LiveEvent) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for ch := range h.subs[ev.OrganizationID] {
		select {
		case ch <- ev:
		default:
		}
	}
}
