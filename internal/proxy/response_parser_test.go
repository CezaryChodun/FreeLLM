package proxy

import (
	"errors"
	"testing"

	"github.com/cezarychodun/freellms/internal/modules/usage"
)

type fakeUsageRecorder struct {
	calls []usageRecorderCall
	err   error
}

type usageRecorderCall struct {
	modelID      int
	inputTokens  int
	outputTokens int
	timestamp    int
}

func (f *fakeUsageRecorder) IncrementRequestCount(modelID int) error {
	return nil
}

func (f *fakeUsageRecorder) AddTokenUsage(modelID int, inputTokens int, outputTokens int, timestamp int) error {
	f.calls = append(f.calls, usageRecorderCall{
		modelID:      modelID,
		inputTokens:  inputTokens,
		outputTokens: outputTokens,
		timestamp:    timestamp,
	})
	return f.err
}

func TestExtractUsageFromJSONResponse(t *testing.T) {
	body := []byte(`{"model":"gemini-2.5-flash","usage":{"prompt_tokens":12,"completion_tokens":34},"created":1700000000}`)
	stats := ExtractUsageFromResponse(body)

	if stats.ModelName != "gemini-2.5-flash" {
		t.Fatalf("ModelName = %q", stats.ModelName)
	}
	if stats.InputTokens != 12 || stats.OutputTokens != 34 {
		t.Fatalf("tokens = %d/%d, want 12/34", stats.InputTokens, stats.OutputTokens)
	}
	if stats.Timestamp != 1700000000 {
		t.Fatalf("Timestamp = %d", stats.Timestamp)
	}
}

func TestExtractUsageFromStreamingResponse(t *testing.T) {
	body := []byte(
		"data: {\"model\":\"gemini-2.5-flash\",\"usage\":{\"prompt_tokens\":5,\"completion_tokens\":2},\"created\":100}\n\n" +
			"data: {\"model\":\"gemini-2.5-flash\",\"usage\":{\"prompt_tokens\":7,\"completion_tokens\":3},\"created\":150}\n\n" +
			"data: [DONE]\n\n",
	)
	stats := ExtractUsageFromResponse(body)

	if stats.InputTokens != 12 || stats.OutputTokens != 5 {
		t.Fatalf("tokens = %d/%d, want 12/5", stats.InputTokens, stats.OutputTokens)
	}
	if stats.Timestamp != 150 {
		t.Fatalf("Timestamp = %d, want 150", stats.Timestamp)
	}
	if stats.ModelName != "gemini-2.5-flash" {
		t.Fatalf("ModelName = %q", stats.ModelName)
	}
}

func TestExtractUsageSkipsNonUsageAndInvalidLines(t *testing.T) {
	body := []byte("event: message\n\ninvalid json\n{\"usage\":{\"prompt_tokens\":1,\"completion_tokens\":2}}\n")
	stats := ExtractUsageFromResponse(body)

	if stats.InputTokens != 1 || stats.OutputTokens != 2 {
		t.Fatalf("tokens = %d/%d, want 1/2", stats.InputTokens, stats.OutputTokens)
	}
}

func TestRegisterUsage(t *testing.T) {
	t.Run("skips responses without usage", func(t *testing.T) {
		recorder := &fakeUsageRecorder{}
		RegisterUsage(recorder, 1, usage.Usage{})
		if len(recorder.calls) != 0 {
			t.Fatalf("expected no calls, got %d", len(recorder.calls))
		}
	})

	t.Run("records token usage", func(t *testing.T) {
		recorder := &fakeUsageRecorder{}
		RegisterUsage(recorder, 7, usage.Usage{InputTokens: 10, OutputTokens: 20, Timestamp: 123})
		if len(recorder.calls) != 1 {
			t.Fatalf("expected 1 call, got %d", len(recorder.calls))
		}
		call := recorder.calls[0]
		if call.modelID != 7 || call.inputTokens != 10 || call.outputTokens != 20 || call.timestamp != 123 {
			t.Fatalf("unexpected call: %+v", call)
		}
	})

	t.Run("does not panic on repository error", func(t *testing.T) {
		recorder := &fakeUsageRecorder{err: errors.New("db down")}
		RegisterUsage(recorder, 7, usage.Usage{InputTokens: 10, OutputTokens: 20})
		if len(recorder.calls) != 1 {
			t.Fatalf("expected 1 call, got %d", len(recorder.calls))
		}
	})
}
