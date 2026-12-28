package proxy

// UsageRecorder records request and token usage for a model.
type UsageRecorder interface {
	IncrementRequestCount(modelID int) error
	AddTokenUsage(modelID int, inputTokens int, outputTokens int, timestamp int) error
}
