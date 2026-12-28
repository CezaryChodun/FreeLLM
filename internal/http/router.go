package http

import (
	nethttp "net/http"

	"github.com/cezarychodun/freellms/internal/http/handler"
	"github.com/cezarychodun/freellms/internal/proxy"
	"github.com/gorilla/mux"
)

func NewRouter(usageRepo proxy.UsageRecorder, selector proxy.ModelSelectorService, modelGroupRepo handler.ModelGroupLister, healthChecker handler.HealthChecker) *mux.Router {
	router := mux.NewRouter()

	RegisterRoutes(router, usageRepo, selector, modelGroupRepo, healthChecker)

	return router
}

func RegisterRoutes(router *mux.Router, usageRepo proxy.UsageRecorder, selector proxy.ModelSelectorService, modelGroupRepo handler.ModelGroupLister, healthChecker handler.HealthChecker) {
	modelsHandler := handler.NewModelsHandler(modelGroupRepo)
	proxyHandler := handler.NewProxyHandler(usageRepo, selector)
	healthHandler := handler.NewHealthHandler(healthChecker)

	router.HandleFunc("/models", modelsHandler.ListModels).Methods("GET")
	router.HandleFunc("/v1/models", modelsHandler.ListModels).Methods("GET")
	router.HandleFunc("/health", healthHandler.Check).Methods("GET")
	router.HandleFunc("/healthz", healthHandler.Check).Methods("GET")

	router.PathPrefix("/forward/").Handler(nethttp.StripPrefix("/forward", nethttp.HandlerFunc(proxyHandler.Intercept)))

	router.PathPrefix("/").Handler(nethttp.HandlerFunc(proxyHandler.Intercept))
}
