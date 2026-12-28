package proxy

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/cezarychodun/freellms/internal/modules/models"
)

type selectionCall struct {
	groupName string
	excluded  []int
}

type fakeSelector struct {
	models []models.Model
	calls  []selectionCall
	err    error
}

func (f *fakeSelector) SelectExcluding(groupName string, excludedIDs []int) (models.Model, error) {
	copied := append([]int(nil), excludedIDs...)
	f.calls = append(f.calls, selectionCall{groupName: groupName, excluded: copied})
	if f.err != nil {
		return models.Model{}, f.err
	}
	for _, model := range f.models {
		excluded := false
		for _, id := range excludedIDs {
			if id == model.ID {
				excluded = true
				break
			}
		}
		if !excluded {
			return model, nil
		}
	}
	return models.Model{}, ErrNoAvailableModel
}

type recordedUsageCall struct {
	modelID      int
	inputTokens  int
	outputTokens int
	timestamp    int
}

type recordingUsageRepo struct {
	incrementIDs []int
	tokenCalls   []recordedUsageCall
	incErr       error
	addErr       error
}

func (r *recordingUsageRepo) IncrementRequestCount(modelID int) error {
	r.incrementIDs = append(r.incrementIDs, modelID)
	return r.incErr
}

func (r *recordingUsageRepo) AddTokenUsage(modelID int, inputTokens int, outputTokens int, timestamp int) error {
	r.tokenCalls = append(r.tokenCalls, recordedUsageCall{
		modelID:      modelID,
		inputTokens:  inputTokens,
		outputTokens: outputTokens,
		timestamp:    timestamp,
	})
	return r.addErr
}

func newTestProxy(t *testing.T, targetURL string, selector ModelSelectorService, usageRepo UsageRecorder) http.Handler {
	t.Helper()
	parsed, err := url.Parse(targetURL)
	if err != nil {
		t.Fatalf("parsing target URL: %v", err)
	}
	return NewReverseProxy(parsed, usageRepo, selector)
}

func TestReverseProxyRewritesRequestAndForwardsResponse(t *testing.T) {
	var (
		gotPath          string
		gotQuery         string
		gotAuth          string
		gotContentType   string
		gotRequestModel  string
		gotRequestMethod string
	)

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotQuery = r.URL.RawQuery
		gotAuth = r.Header.Get("Authorization")
		gotContentType = r.Header.Get("Content-Type")
		gotRequestMethod = r.Method

		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("decoding upstream body: %v", err)
		}
		gotRequestModel, _ = payload["model"].(string)

		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Upstream", "yes")
		w.Header().Set("Connection", "keep-alive")
		_, _ = w.Write([]byte(`{"model":"gemini-2.5-flash","usage":{"prompt_tokens":12,"completion_tokens":34},"created":1700000000}`))
	}))
	defer upstream.Close()

	selector := &fakeSelector{models: []models.Model{
		{ID: 7, Name: "gemini-2.5-flash", Provider: "gemini"},
	}}
	usageRepo := &recordingUsageRepo{}
	proxyHandler := newTestProxy(t, upstream.URL, selector, usageRepo)

	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions?x=1", strings.NewReader(`{"model":"flash","messages":[{"role":"user","content":"hi"}]}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer secret")
	rec := httptest.NewRecorder()

	proxyHandler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	if gotRequestMethod != http.MethodPost || gotPath != "/v1/chat/completions" || gotQuery != "x=1" {
		t.Fatalf("upstream request = %s %s?%s", gotRequestMethod, gotPath, gotQuery)
	}
	if gotAuth != "Bearer secret" || gotContentType != "application/json" {
		t.Fatalf("upstream headers auth=%q content-type=%q", gotAuth, gotContentType)
	}
	if gotRequestModel != "gemini-2.5-flash" {
		t.Fatalf("upstream model = %q, want gemini-2.5-flash", gotRequestModel)
	}
	if rec.Header().Get("X-Upstream") != "yes" {
		t.Fatalf("X-Upstream header not forwarded: %v", rec.Header())
	}
	if rec.Header().Get("Connection") != "" {
		t.Fatalf("Connection header should not be forwarded: %v", rec.Header())
	}
	if rec.Header().Get("Content-Length") != fmt.Sprintf("%d", rec.Body.Len()) {
		t.Fatalf("Content-Length = %q, want %d", rec.Header().Get("Content-Length"), rec.Body.Len())
	}
	if rec.Body.String() != `{"model":"gemini-2.5-flash","usage":{"prompt_tokens":12,"completion_tokens":34},"created":1700000000}` {
		t.Fatalf("unexpected response body: %s", rec.Body.String())
	}

	if len(usageRepo.incrementIDs) != 1 || usageRepo.incrementIDs[0] != 7 {
		t.Fatalf("increments = %v, want [7]", usageRepo.incrementIDs)
	}
	if len(usageRepo.tokenCalls) != 1 {
		t.Fatalf("token calls = %v, want one", usageRepo.tokenCalls)
	}
	call := usageRepo.tokenCalls[0]
	if call.modelID != 7 || call.inputTokens != 12 || call.outputTokens != 34 || call.timestamp != 1700000000 {
		t.Fatalf("unexpected token call: %+v", call)
	}
	if len(selector.calls) != 1 || selector.calls[0].groupName != "flash" {
		t.Fatalf("selector calls = %+v, want group flash", selector.calls)
	}
}

func TestReverseProxyRetriesRetryableStatuses(t *testing.T) {
	for _, status := range []int{http.StatusTooManyRequests, http.StatusInternalServerError, http.StatusBadGateway, http.StatusServiceUnavailable} {
		t.Run(fmt.Sprintf("status_%d", status), func(t *testing.T) {
			var seenModels []string
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var payload map[string]any
				_ = json.NewDecoder(r.Body).Decode(&payload)
				modelName, _ := payload["model"].(string)
				seenModels = append(seenModels, modelName)
				if modelName == "model-a" {
					w.WriteHeader(status)
					_, _ = w.Write([]byte(`{"error":"retry me"}`))
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"model":"model-b","usage":{"prompt_tokens":1,"completion_tokens":2},"created":42}`))
			}))
			defer upstream.Close()

			selector := &fakeSelector{models: []models.Model{
				{ID: 1, Name: "model-a", Provider: "p"},
				{ID: 2, Name: "model-b", Provider: "p"},
			}}
			usageRepo := &recordingUsageRepo{}
			proxyHandler := newTestProxy(t, upstream.URL, selector, usageRepo)

			req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"group","messages":[]}`))
			rec := httptest.NewRecorder()
			proxyHandler.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
			}
			if len(seenModels) != 2 || seenModels[0] != "model-a" || seenModels[1] != "model-b" {
				t.Fatalf("upstream models = %v, want [model-a model-b]", seenModels)
			}
			if len(selector.calls) != 2 || len(selector.calls[1].excluded) != 1 || selector.calls[1].excluded[0] != 1 {
				t.Fatalf("selector calls = %+v", selector.calls)
			}
			if len(usageRepo.incrementIDs) != 2 || usageRepo.incrementIDs[0] != 1 || usageRepo.incrementIDs[1] != 2 {
				t.Fatalf("increments = %v, want [1 2]", usageRepo.incrementIDs)
			}
			if len(usageRepo.tokenCalls) != 1 || usageRepo.tokenCalls[0].modelID != 2 {
				t.Fatalf("token calls = %+v, want only model 2", usageRepo.tokenCalls)
			}
		})
	}
}

func TestReverseProxyForwardsNonRetryableClientError(t *testing.T) {
	attempts := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"bad request"}`))
	}))
	defer upstream.Close()

	selector := &fakeSelector{models: []models.Model{{ID: 1, Name: "model-a", Provider: "p"}}}
	usageRepo := &recordingUsageRepo{}
	proxyHandler := newTestProxy(t, upstream.URL, selector, usageRepo)

	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"model-a","messages":[]}`))
	rec := httptest.NewRecorder()
	proxyHandler.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	if attempts != 1 {
		t.Fatalf("attempts = %d, want 1", attempts)
	}
	if rec.Body.String() != `{"error":"bad request"}` {
		t.Fatalf("body = %s", rec.Body.String())
	}
	if len(usageRepo.incrementIDs) != 1 {
		t.Fatalf("increments = %v, want one attempt", usageRepo.incrementIDs)
	}
	if len(usageRepo.tokenCalls) != 0 {
		t.Fatalf("token calls = %v, want none", usageRepo.tokenCalls)
	}
}

func TestReverseProxyStreamsEventStreamResponses(t *testing.T) {
	chunks := []string{
		"data: {\"model\":\"stream-model\",\"usage\":{\"prompt_tokens\":10,\"completion_tokens\":5},\"created\":1700000000}\n\n",
		"data: [DONE]\n\n",
	}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("X-Stream", "yes")
		w.WriteHeader(http.StatusOK)
		flusher, _ := w.(http.Flusher)
		for _, chunk := range chunks {
			_, _ = io.WriteString(w, chunk)
			if flusher != nil {
				flusher.Flush()
			}
		}
	}))
	defer upstream.Close()

	selector := &fakeSelector{models: []models.Model{{ID: 3, Name: "stream-model", Provider: "p"}}}
	usageRepo := &recordingUsageRepo{}
	proxyHandler := newTestProxy(t, upstream.URL, selector, usageRepo)

	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"group","stream":true}`))
	rec := httptest.NewRecorder()
	proxyHandler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if !rec.Flushed {
		t.Fatal("streaming response was not flushed")
	}
	if rec.Header().Get("Content-Type") != "text/event-stream" {
		t.Fatalf("Content-Type = %q", rec.Header().Get("Content-Type"))
	}
	if rec.Header().Get("X-Stream") != "yes" {
		t.Fatalf("X-Stream header missing: %v", rec.Header())
	}
	if rec.Header().Get("Content-Length") != "" {
		t.Fatalf("streaming response should not set Content-Length: %v", rec.Header())
	}
	if rec.Body.String() != strings.Join(chunks, "") {
		t.Fatalf("body = %q, want %q", rec.Body.String(), strings.Join(chunks, ""))
	}
	if len(usageRepo.incrementIDs) != 1 || usageRepo.incrementIDs[0] != 3 {
		t.Fatalf("increments = %v, want [3]", usageRepo.incrementIDs)
	}
	if len(usageRepo.tokenCalls) != 1 {
		t.Fatalf("token calls = %v, want one", usageRepo.tokenCalls)
	}
	call := usageRepo.tokenCalls[0]
	if call.modelID != 3 || call.inputTokens != 10 || call.outputTokens != 5 || call.timestamp != 1700000000 {
		t.Fatalf("unexpected token call: %+v", call)
	}
}

func TestReverseProxyReturnsServiceUnavailableWhenNoModelAvailable(t *testing.T) {
	selector := &fakeSelector{models: nil}
	usageRepo := &recordingUsageRepo{}
	proxyHandler := newTestProxy(t, "http://127.0.0.1:1", selector, usageRepo)

	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"group"}`))
	rec := httptest.NewRecorder()
	proxyHandler.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "no available model") {
		t.Fatalf("body = %q", rec.Body.String())
	}
	if len(usageRepo.incrementIDs) != 0 {
		t.Fatalf("increments = %v, want none", usageRepo.incrementIDs)
	}
}

func TestReverseProxyRetriesTransportErrorsThenFails(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	targetURL := upstream.URL
	upstream.Close()

	selector := &fakeSelector{models: []models.Model{{ID: 1, Name: "model-a", Provider: "p"}}}
	usageRepo := &recordingUsageRepo{}
	proxyHandler := newTestProxy(t, targetURL, selector, usageRepo)

	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"model-a","messages":[]}`))
	rec := httptest.NewRecorder()
	proxyHandler.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
	if len(selector.calls) != 2 {
		t.Fatalf("selector calls = %d, want 2 (initial + after blacklist)", len(selector.calls))
	}
	if len(usageRepo.incrementIDs) != 1 || usageRepo.incrementIDs[0] != 1 {
		t.Fatalf("increments = %v, want [1]", usageRepo.incrementIDs)
	}
}
