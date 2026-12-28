package handler

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
)

// HealthChecker verifies that the application's dependencies are reachable.
type HealthChecker interface {
	PingContext(ctx context.Context) error
}

type HealthHandler struct {
	checker HealthChecker
}

func NewHealthHandler(checker HealthChecker) *HealthHandler {
	return &HealthHandler{checker: checker}
}

func (h *HealthHandler) Check(w http.ResponseWriter, r *http.Request) {
	statusCode := http.StatusOK
	response := map[string]string{"status": "ok"}

	if h.checker != nil {
		if err := h.checker.PingContext(r.Context()); err != nil {
			log.Printf("health check failed: %v", err)
			statusCode = http.StatusServiceUnavailable
			response = map[string]string{"status": "unavailable"}
		}
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	_ = json.NewEncoder(w).Encode(response)
}
