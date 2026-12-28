package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRulesetIsSentOnlyWhenItChanged(t *testing.T) {
	rules, err := sampleRules(500)
	if err != nil {
		t.Fatal(err)
	}
	handler := newHandler(rules)

	first := httptest.NewRecorder()
	handler.ServeHTTP(first, httptest.NewRequest(http.MethodGet, "/v1/ruleset", nil))
	if first.Code != http.StatusOK || first.Body.String() != string(rules) {
		t.Fatalf("first request: got status %d and %d bytes, want 200 and %d bytes",
			first.Code, first.Body.Len(), len(rules))
	}

	tests := []struct {
		name       string
		etag       string
		wantStatus int
	}{
		{"same rules", first.Header().Get("ETag"), http.StatusNotModified},
		{"older rules", `"something-else"`, http.StatusOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/v1/ruleset", nil)
			request.Header.Set("If-None-Match", tt.etag)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != tt.wantStatus {
				t.Errorf("got status %d, want %d", response.Code, tt.wantStatus)
			}
			if tt.wantStatus == http.StatusNotModified && response.Body.Len() != 0 {
				t.Errorf("an unchanged answer had %d bytes, want none", response.Body.Len())
			}
		})
	}
}

func TestOnlyGetIsAllowed(t *testing.T) {
	response := httptest.NewRecorder()
	newHandler(nil).ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/v1/ruleset", nil))
	if response.Code != http.StatusMethodNotAllowed {
		t.Errorf("got status %d, want 405", response.Code)
	}
}
