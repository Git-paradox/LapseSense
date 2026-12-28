package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDecodeJSONBodyReturnsPayloadTooLarge(t *testing.T) {
	body := "{\"value\":\"" + strings.Repeat("x", 128) + "\"}"
	request := httptest.NewRequest(http.MethodPost, "/api/v1/example", strings.NewReader(body))
	response := httptest.NewRecorder()
	var target map[string]any
	if decodeJSONBody(response, request, 32, &target, "invalid_json", "multiple_json_values") {
		t.Fatal("oversized body unexpectedly decoded")
	}
	if response.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413; body=%s", response.Code, response.Body.String())
	}
}

func TestDecodeJSONBodyRejectsUnknownAndTrailingValues(t *testing.T) {
	for _, test := range []struct {
		name string
		body string
		want string
	}{
		{"unknown field", "{\"known\":true,\"unknown\":true}", "invalid_json"},
		{"trailing value", "{\"known\":true} {\"known\":false}", "multiple_json_values"},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/api/v1/example", strings.NewReader(test.body))
			response := httptest.NewRecorder()
			var target struct {
				Known bool
			}
			if decodeJSONBody(response, request, 1024, &target, "invalid_json", "multiple_json_values") {
				t.Fatal("invalid body unexpectedly decoded")
			}
			if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), test.want) {
				t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
			}
		})
	}
}
