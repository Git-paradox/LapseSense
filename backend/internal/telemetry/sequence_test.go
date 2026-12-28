package telemetry

import "testing"

func TestSequenceTrackerScopesRunsAndDeduplicatesEventIDs(t *testing.T) {
	tracker := NewSequenceTracker()
	base := Event{
		EventID:   "018f3e2a-7b4c-7d91-8e6f-1234567890ab",
		RunID:     "018f3e2a-7b4c-7d91-8e6f-1234567890cd",
		MachineID: "MACHINE-001",
		Sequence:  1,
	}
	if got := tracker.Observe(base); got != SequenceFirst {
		t.Fatalf("first event = %q, want %q", got, SequenceFirst)
	}
	if got := tracker.Observe(base); got != SequenceDuplicate {
		t.Fatalf("replayed event = %q, want %q", got, SequenceDuplicate)
	}

	next := base
	next.EventID = "018f3e2a-7b4c-7d91-8e6f-1234567890ef"
	next.Sequence = 2
	if got := tracker.Observe(next); got != SequenceNext {
		t.Fatalf("next event = %q, want %q", got, SequenceNext)
	}

	gap := next
	gap.EventID = "018f3e2a-7b4c-7d91-8e6f-1234567890a1"
	gap.Sequence = 5
	if got := tracker.Observe(gap); got != SequenceGap {
		t.Fatalf("gap event = %q, want %q", got, SequenceGap)
	}

	newRun := base
	newRun.EventID = "018f3e2a-7b4c-7d91-8e6f-1234567890a2"
	newRun.RunID = "018f3e2a-7b4c-7d91-8e6f-1234567890a3"
	if got := tracker.Observe(newRun); got != SequenceFirst {
		t.Fatalf("first event of new run = %q, want %q", got, SequenceFirst)
	}
}
