package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestStreamHubFiltersByMachineAndUnsubscribes(t *testing.T) {
	hub := NewStreamHub()
	updates, unsubscribe := hub.Subscribe("MACHINE-001")
	defer unsubscribe()
	hub.Publish("MACHINE-002", []byte(`{"event_id":"ignored"}`))
	hub.Publish("MACHINE-001", []byte(`{"event_id":"expected"}`))
	select {
	case payload := <-updates:
		if string(payload) != `{"event_id":"expected"}` { t.Fatalf("payload = %s", payload) }
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for matching machine event")
	}
	unsubscribe()
	hub.Publish("MACHINE-001", []byte("after unsubscribe"))
}

func TestStreamEndpointSendsEventsAndClosesOnDisconnect(t *testing.T) {
	hub := NewStreamHub()
	handler := NewHandler(&fakeStore{}, hub)
	request := httptest.NewRequest(http.MethodGet, "/api/v1/machines/MACHINE-001/stream", nil)
	ctx, cancel := context.WithCancel(request.Context())
	request = request.WithContext(ctx)
	response := httptest.NewRecorder()
	done := make(chan struct{})
	go func() { handler.ServeHTTP(response, request); close(done) }()
	deadline := time.Now().Add(time.Second)
	for !strings.Contains(response.Body.String(), ": connected") && time.Now().Before(deadline) { time.Sleep(time.Millisecond) }
	hub.Publish("MACHINE-001", []byte(`{"event_id":"evt-1"}`))
	for !strings.Contains(response.Body.String(), "evt-1") && time.Now().Before(deadline) { time.Sleep(time.Millisecond) }
	if !strings.Contains(response.Body.String(), "evt-1") { cancel(); t.Fatal("stream did not deliver event") }
	if got := response.Header().Get("Content-Type"); got != "text/event-stream" { cancel(); t.Fatalf("content type = %q", got) }
	cancel()
	select { case <-done: case <-time.After(time.Second): t.Fatal("stream did not stop after disconnect") }
}
