package http

import (
	"context"
	"encoding/json"
	"io"
	nethttp "net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/cezarychodun/freellms/internal/modules/modelgroups"
	"github.com/cezarychodun/freellms/internal/modules/models"
)

type testGroupLister struct {
	groups []modelgroups.ModelGroup
}

func (l testGroupLister) ListAll() ([]modelgroups.ModelGroup, error) {
	return l.groups, nil
}

type testHealthChecker struct {
	err error
}

func (c testHealthChecker) PingContext(ctx context.Context) error {
	return c.err
}

type testUsageRecorder struct {
	increments []int
}

func (r *testUsageRecorder) IncrementRequestCount(modelID int) error {
	r.increments = append(r.increments, modelID)
	return nil
}

func (r *testUsageRecorder) AddTokenUsage(modelID int, inputTokens int, outputTokens int, timestamp int) error {
	return nil
}

type testModelSelector struct {
	model models.Model
	calls int
}

func (s *testModelSelector) SelectExcluding(groupName string, excludedIDs []int) (models.Model, error) {
	s.calls++
	return s.model, nil
}

func TestRouterHealthEndpoints(t *testing.T) {
	router := NewRouter(nil, nil, testGroupLister{}, testHealthChecker{})

	for _, path := range []string{"/health", "/healthz"} {
		req := httptest.NewRequest(nethttp.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != nethttp.StatusOK {
			t.Fatalf("%s status = %d, want 200", path, rec.Code)
		}
	}
}

func TestRouterHealthEndpointUnavailable(t *testing.T) {
	router := NewRouter(nil, nil, testGroupLister{}, testHealthChecker{err: io.ErrUnexpectedEOF})

	req := httptest.NewRequest(nethttp.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != nethttp.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
}

func TestRouterModelsEndpoints(t *testing.T) {
	router := NewRouter(nil, nil, testGroupLister{groups: []modelgroups.ModelGroup{{ID: 1, Name: "flash"}}}, testHealthChecker{})

	for _, path := range []string{"/models", "/v1/models"} {
		req := httptest.NewRequest(nethttp.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != nethttp.StatusOK {
			t.Fatalf("%s status = %d, want 200", path, rec.Code)
		}
		var response struct {
			Data []struct {
				ID string `json:"id"`
			} `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
			t.Fatalf("%s decoding response: %v", path, err)
		}
		if len(response.Data) != 2 || response.Data[0].ID != "all" || response.Data[1].ID != "flash" {
			t.Fatalf("%s unexpected models: %+v", path, response.Data)
		}
	}
}

func TestRouterForwardsAndStripsPrefix(t *testing.T) {
	var upstreamPath, upstreamModel string
	upstream := httptest.NewServer(nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		upstreamPath = r.URL.Path
		body, _ := io.ReadAll(r.Body)
		var payload map[string]any
		_ = json.Unmarshal(body, &payload)
		upstreamModel, _ = payload["model"].(string)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer upstream.Close()

	t.Setenv("LITELLM_URL", upstream.URL)

	usageRepo := &testUsageRecorder{}
	selector := &testModelSelector{model: models.Model{ID: 5, Name: "actual-model", Provider: "p"}}
	router := NewRouter(usageRepo, selector, testGroupLister{}, testHealthChecker{})

	req := httptest.NewRequest(nethttp.MethodPost, "/forward/v1/chat/completions", strings.NewReader(`{"model":"group","messages":[]}`))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != nethttp.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	if upstreamPath != "/v1/chat/completions" {
		t.Fatalf("upstream path = %q, want /v1/chat/completions", upstreamPath)
	}
	if upstreamModel != "actual-model" {
		t.Fatalf("upstream model = %q, want actual-model", upstreamModel)
	}
	if len(usageRepo.increments) != 1 || usageRepo.increments[0] != 5 {
		t.Fatalf("increments = %v, want [5]", usageRepo.increments)
	}
}
