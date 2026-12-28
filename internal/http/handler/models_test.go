package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/cezarychodun/freellms/internal/modules/modelgroups"
)

type fakeGroupLister struct {
	groups []modelgroups.ModelGroup
	err    error
	calls  int
}

func (f *fakeGroupLister) ListAll() ([]modelgroups.ModelGroup, error) {
	f.calls++
	return f.groups, f.err
}

func TestModelsHandlerListModels(t *testing.T) {
	lister := &fakeGroupLister{groups: []modelgroups.ModelGroup{
		{ID: 1, Name: "flash"},
		{ID: 2, Name: "large"},
	}}
	handler := NewModelsHandler(lister)

	req := httptest.NewRequest(http.MethodGet, "/v1/models", nil)
	rec := httptest.NewRecorder()
	handler.ListModels(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if rec.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("Content-Type = %q", rec.Header().Get("Content-Type"))
	}

	var response struct {
		Object string `json:"object"`
		Data   []struct {
			ID      string `json:"id"`
			Object  string `json:"object"`
			Created int64  `json:"created"`
			OwnedBy string `json:"owned_by"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("decoding response: %v", err)
	}
	if response.Object != "list" {
		t.Fatalf("object = %q, want list", response.Object)
	}
	if len(response.Data) != 3 {
		t.Fatalf("data length = %d, want 3", len(response.Data))
	}
	if response.Data[0].ID != "all" {
		t.Fatalf("first model = %q, want all", response.Data[0].ID)
	}
	if response.Data[1].ID != "flash" || response.Data[2].ID != "large" {
		t.Fatalf("unexpected groups: %+v", response.Data)
	}
	for _, entry := range response.Data {
		if entry.Object != "model" || entry.OwnedBy != "freellm" || entry.Created == 0 {
			t.Fatalf("unexpected entry: %+v", entry)
		}
	}
}

func TestModelsHandlerListModelsError(t *testing.T) {
	lister := &fakeGroupLister{err: errors.New("database down")}
	handler := NewModelsHandler(lister)

	req := httptest.NewRequest(http.MethodGet, "/v1/models", nil)
	rec := httptest.NewRecorder()
	handler.ListModels(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if rec.Body.String() != "database down\n" {
		t.Fatalf("body = %q", rec.Body.String())
	}
}
