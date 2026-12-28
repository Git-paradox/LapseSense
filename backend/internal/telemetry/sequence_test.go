package telemetry

import "testing"

func TestSequenceTracker(t *testing.T) {
	tracker := NewSequenceTracker()

	cases := []struct {
		machine  string
		sequence uint64
		want     SequenceStatus
	}{
		{"MACHINE-001", 1, SequenceFirst},
		{"MACHINE-001", 2, SequenceNext},
		{"MACHINE-001", 2, SequenceDuplicate},
		{"MACHINE-001", 5, SequenceGap},
		{"MACHINE-001", 4, SequenceOutOfOrder},
		{"MACHINE-002", 1, SequenceFirst},
	}

	for _, test := range cases {
		got := tracker.Observe(test.machine, test.sequence)
		if got != test.want {
			t.Errorf("Observe(%q, %d) = %q, want %q",
				test.machine, test.sequence, got, test.want)
		}
	}
}
