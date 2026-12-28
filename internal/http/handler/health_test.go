package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

type fakeHealthChecker struct {
	err   error
	calls int
}

func (f *fakeHealthChecker) PingContext(ctx context.Context) error {
	f.calls++
	return f.err
}

func TestHealthHandlerHealthy(t *testing.T) {
	checker := &fakeHealthChecker{}
	handler := NewHealthHandler(checker)

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	handler.Check(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if checker.calls != 1 {
		t.Fatalf("checker calls = %d, want 1", checker.calls)
	}
	var response map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if response["status"] != "ok" {
		t.Fatalf("status field = %q, want ok", response["status"])
	}
}

func TestHealthHandlerUnavailable(t *testing.T) {
	checker := &fakeHealthChecker{err: errors.New("db unreachable")}
	handler := NewHealthHandler(checker)

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	handler.Check(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
	var response map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if response["status"] != "unavailable" {
		t.Fatalf("status field = %q, want unavailable", response["status"])
	}
	if _, leaked := response["error"]; leaked {
		t.Fatalf("health response should not expose internal error details: %v", response)
	}
}

func TestHealthHandlerWithoutChecker(t *testing.T) {
	handler := NewHealthHandler(nil)
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	handler.Check(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
}
