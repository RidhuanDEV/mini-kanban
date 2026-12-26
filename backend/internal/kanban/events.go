package kanban

import (
	"sync"
	"time"
)

const (
	eventReplayCapacity  = 64
	subscriberBufferSize = 32
)

type ProjectEvent struct {
	Seq        int64     `json:"seq"`
	ProjectID  string    `json:"projectId"`
	Kind       string    `json:"kind"`
	EntityCode string    `json:"entityCode"`
	Summary    string    `json:"summary"`
	Timestamp  time.Time `json:"timestamp"`
}

type projectStream struct {
	nextSeq int64
	history []ProjectEvent
	subs    map[chan ProjectEvent]struct{}
}

// EventHub distributes monotonic per-project mutation events for SSE clients with bounded replay.
type EventHub struct {
	mu      sync.Mutex
	streams map[string]*projectStream
}

func NewEventHub() *EventHub {
	return &EventHub{
		streams: map[string]*projectStream{},
	}
}

func (h *EventHub) getOrCreateLocked(projectID string) *projectStream {
	st, ok := h.streams[projectID]
	if !ok {
		st = &projectStream{
			history: []ProjectEvent{},
			subs:    map[chan ProjectEvent]struct{}{},
		}
		h.streams[projectID] = st
	}
	return st
}

func (h *EventHub) Publish(projectID string, kind string, entityCode string, summary string) ProjectEvent {
	h.mu.Lock()
	defer h.mu.Unlock()
	st := h.getOrCreateLocked(projectID)
	st.nextSeq++
	ev := ProjectEvent{
		Seq:        st.nextSeq,
		ProjectID:  projectID,
		Kind:       kind,
		EntityCode: entityCode,
		Summary:    summary,
		Timestamp:  time.Now().UTC(),
	}
	st.history = append(st.history, ev)
	if len(st.history) > eventReplayCapacity {
		st.history = st.history[len(st.history)-eventReplayCapacity:]
	}
	for ch := range st.subs {
		select {
		case ch <- ev:
		default:
			// Slow consumer: drop oldest frame by draining one slot before retry; client detects gap via seq.
			select {
			case <-ch:
			default:
			}
			select {
			case ch <- ev:
			default:
			}
		}
	}
	return ev
}

// Subscribe attaches a live listener and returns bounded replay events after lastSeq.
// If lastSeq fell behind the retained buffer, snapshotRequired is true.
func (h *EventHub) Subscribe(projectID string, lastSeq int64) (<-chan ProjectEvent, []ProjectEvent, bool, func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	st := h.getOrCreateLocked(projectID)
	ch := make(chan ProjectEvent, subscriberBufferSize)
	st.subs[ch] = struct{}{}

	replay := []ProjectEvent{}
	snapshotRequired := false
	if lastSeq > 0 {
		if len(st.history) == 0 {
			if lastSeq < st.nextSeq {
				snapshotRequired = true
			}
		} else {
			earliest := st.history[0].Seq
			if lastSeq < earliest-1 || lastSeq > st.nextSeq {
				snapshotRequired = true
			} else {
				for _, ev := range st.history {
					if ev.Seq > lastSeq {
						replay = append(replay, ev)
					}
				}
			}
		}
	}

	var once sync.Once
	unsubscribe := func() {
		once.Do(func() {
			h.mu.Lock()
			defer h.mu.Unlock()
			if cur, ok := h.streams[projectID]; ok {
				delete(cur.subs, ch)
			}
			close(ch)
		})
	}
	return ch, replay, snapshotRequired, unsubscribe
}
