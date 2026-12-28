package telemetry

import "sync"

type SequenceStatus string

const (
	SequenceFirst       SequenceStatus = "first"
	SequenceNext        SequenceStatus = "next"
	SequenceGap         SequenceStatus = "gap"
	SequenceDuplicate   SequenceStatus = "duplicate"
	SequenceOutOfOrder  SequenceStatus = "out_of_order"
)

type SequenceTracker struct {
	mu       sync.Mutex
	lastSeen map[string]uint64
}

func NewSequenceTracker() *SequenceTracker {
	return &SequenceTracker{
		lastSeen: make(map[string]uint64),
	}
}

// Observe records an event sequence for a machine and classifies its position.
// This tracker is process-local; durable sequence tracking will come with storage.
func (tracker *SequenceTracker) Observe(machineID string, sequence uint64) SequenceStatus {
	tracker.mu.Lock()
	defer tracker.mu.Unlock()

	last, exists := tracker.lastSeen[machineID]
	if !exists {
		tracker.lastSeen[machineID] = sequence
		return SequenceFirst
	}

	switch {
	case sequence == last:
		return SequenceDuplicate
	case sequence < last:
		return SequenceOutOfOrder
	case sequence > last+1:
		tracker.lastSeen[machineID] = sequence
		return SequenceGap
	default:
		tracker.lastSeen[machineID] = sequence
		return SequenceNext
	}
}
