package telemetry

import "sync"

type SequenceStatus string

const (
	SequenceFirst      SequenceStatus = "first"
	SequenceNext       SequenceStatus = "next"
	SequenceGap        SequenceStatus = "gap"
	SequenceDuplicate  SequenceStatus = "duplicate"
	SequenceOutOfOrder SequenceStatus = "out_of_order"
)

type SequenceTracker struct {
	mu       sync.Mutex
	lastSeen map[string]uint64
	eventIDs map[string]struct{}
}

func NewSequenceTracker() *SequenceTracker {
	return &SequenceTracker{
		lastSeen: make(map[string]uint64),
		eventIDs: make(map[string]struct{}),
	}
}

// Observe tracks event identity and sequence per machine/run in process memory.
// Durable deduplication across restarts is intentionally deferred to Phase 2.
func (tracker *SequenceTracker) Observe(event Event) SequenceStatus {
	tracker.mu.Lock()
	defer tracker.mu.Unlock()

	if _, exists := tracker.eventIDs[event.EventID]; exists {
		return SequenceDuplicate
	}
	tracker.eventIDs[event.EventID] = struct{}{}

	key := event.MachineID + "\x00" + event.RunID
	last, exists := tracker.lastSeen[key]
	if !exists {
		tracker.lastSeen[key] = event.Sequence
		return SequenceFirst
	}

	switch {
	case event.Sequence <= last:
		return SequenceOutOfOrder
	case event.Sequence > last+1:
		tracker.lastSeen[key] = event.Sequence
		return SequenceGap
	default:
		tracker.lastSeen[key] = event.Sequence
		return SequenceNext
	}
}
