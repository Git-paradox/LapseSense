package api

import (
	"testing"
	"time"
)

func TestStreamHubFiltersByMachineAndUnsubscribes(t *testing.T) {
	hub := NewStreamHub()
	updates, unsubscribe := hub.Subscribe("MACHINE-001")
	hub.Publish("MACHINE-002", []byte(`{"event_id":"ignored"}`))
	hub.Publish("MACHINE-001", []byte(`{"event_id":"expected"}`))
	select {
	case payload := <-updates:
		if string(payload) != `{"event_id":"expected"}` {
			t.Fatalf("payload = %s", payload)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for matching machine event")
	}
	unsubscribe()
	unsubscribe()
	hub.Publish("MACHINE-001", []byte("after unsubscribe"))
}

func TestStreamHubDoesNotBlockOnSlowSubscriber(t *testing.T) {
	hub := NewStreamHub()
	_, unsubscribe := hub.Subscribe("MACHINE-001")
	defer unsubscribe()
	done := make(chan struct{})
	go func() {
		for i := 0; i < 1000; i++ {
			hub.Publish("MACHINE-001", []byte("event"))
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("publishing blocked on a slow subscriber")
	}
}
