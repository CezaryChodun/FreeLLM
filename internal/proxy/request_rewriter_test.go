package proxy

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
)

func TestRewriteBody(t *testing.T) {
	t.Run("rewrites top-level model", func(t *testing.T) {
		input := []byte(`{"model":"group","messages":[{"role":"user","content":"hi"}]}`)
		out := rewriteBody(input, "provider/actual-model")

		var payload map[string]any
		if err := json.Unmarshal(out, &payload); err != nil {
			t.Fatalf("unmarshaling rewritten body: %v", err)
		}
		if payload["model"] != "provider/actual-model" {
			t.Fatalf("model = %v, want provider/actual-model", payload["model"])
		}
		messages, ok := payload["messages"].([]any)
		if !ok || len(messages) != 1 {
			t.Fatalf("unexpected messages: %#v", payload["messages"])
		}
	})

	t.Run("rewrites nested model fields", func(t *testing.T) {
		input := []byte(`{"model":"outer","nested":{"model":"inner"},"list":[{"model":"item"}]}`)
		out := rewriteBody(input, "replacement")
		text := string(out)
		if strings.Count(text, `"model":"replacement"`) != 3 {
			t.Fatalf("expected all model fields to be replaced, got %s", text)
		}
	})

	t.Run("returns original body for invalid JSON", func(t *testing.T) {
		input := []byte("not json")
		if out := rewriteBody(input, "replacement"); string(out) != string(input) {
			t.Fatalf("got %q, want original body", out)
		}
	})

	t.Run("returns empty body unchanged", func(t *testing.T) {
		if out := rewriteBody(nil, "replacement"); len(out) != 0 {
			t.Fatalf("got %q, want empty", out)
		}
	})
}

func TestExtractModelFromBody(t *testing.T) {
	if got := extractModelFromBody([]byte(`{"model":"flash"}`)); got != "flash" {
		t.Fatalf("got %q, want flash", got)
	}
	if got := extractModelFromBody([]byte(`invalid`)); got != "" {
		t.Fatalf("got %q, want empty", got)
	}
	if got := extractModelFromBody(nil); got != "" {
		t.Fatalf("got %q, want empty", got)
	}
}

func TestRewriteModelInRequest(t *testing.T) {
	t.Run("rewrites JSON request body and content length", func(t *testing.T) {
		body := `{"model":"group","messages":[]}`
		req, err := http.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
		if err != nil {
			t.Fatalf("creating request: %v", err)
		}
		req.Header.Set("Content-Type", "application/json")
		originalLength := req.ContentLength

		RewriteModelInRequest(req, "provider/model")

		rewritten, err := io.ReadAll(req.Body)
		if err != nil {
			t.Fatalf("reading body: %v", err)
		}
		if !strings.Contains(string(rewritten), `"model":"provider/model"`) {
			t.Fatalf("body was not rewritten: %s", rewritten)
		}
		if req.ContentLength != int64(len(rewritten)) {
			t.Fatalf("ContentLength = %d, want %d", req.ContentLength, len(rewritten))
		}
		if originalLength == req.ContentLength {
			t.Fatal("expected Content-Length header/field to be updated")
		}
		if req.Header.Get("Content-Length") != strconv.Itoa(len(rewritten)) {
			t.Fatalf("header Content-Length = %q, want %d", req.Header.Get("Content-Length"), len(rewritten))
		}
	})

	t.Run("leaves non-JSON content type untouched", func(t *testing.T) {
		body := `{"model":"group"}`
		req, _ := http.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
		req.Header.Set("Content-Type", "text/plain")

		RewriteModelInRequest(req, "provider/model")
		rewritten, _ := io.ReadAll(req.Body)
		if string(rewritten) != body {
			t.Fatalf("body = %q, want unchanged %q", rewritten, body)
		}
	})

	t.Run("leaves invalid JSON untouched", func(t *testing.T) {
		body := `not json`
		req, _ := http.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")

		RewriteModelInRequest(req, "provider/model")
		rewritten, _ := io.ReadAll(req.Body)
		if string(rewritten) != body {
			t.Fatalf("body = %q, want unchanged %q", rewritten, body)
		}
	})

	t.Run("handles nil body", func(t *testing.T) {
		req, _ := http.NewRequest(http.MethodGet, "/v1/models", nil)
		RewriteModelInRequest(req, "provider/model")
	})
}
