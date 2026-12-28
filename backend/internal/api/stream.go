package api

import "sync"

// StreamHub fans newly persisted telemetry out to bounded per-machine subscribers.
type StreamHub struct {
	mu          sync.Mutex
	nextID      uint64
	subscribers map[uint64]subscriber
}

type subscriber struct {
	machineID string
	updates   chan []byte
}

func NewStreamHub() *StreamHub {
	return &StreamHub{subscribers: make(map[uint64]subscriber)}
}

func (hub *StreamHub) Subscribe(machineID string) (<-chan []byte, func()) {
	hub.mu.Lock()
	hub.nextID++
	id := hub.nextID
	updates := make(chan []byte, 32)
	hub.subscribers[id] = subscriber{machineID: machineID, updates: updates}
	hub.mu.Unlock()

	return updates, func() {
		hub.mu.Lock()
		if sub, ok := hub.subscribers[id]; ok {
			delete(hub.subscribers, id)
			close(sub.updates)
		}
		hub.mu.Unlock()
	}
}

// Publish never blocks ingestion; an overloaded subscriber drops the newest frame.
func (hub *StreamHub) Publish(machineID string, payload []byte) {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	for _, sub := range hub.subscribers {
		if sub.machineID != machineID {
			continue
		}
		copyPayload := append([]byte(nil), payload...)
		select {
		case sub.updates <- copyPayload:
		default:
		}
	}
}
