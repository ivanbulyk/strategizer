package http

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/ivanbulyk/strategizer/internal/llmgateway/app"
	"github.com/ivanbulyk/strategizer/internal/llmgateway/domain"
)

type Handler struct {
	svc *app.Service
	log *slog.Logger
}

func NewHandler(svc *app.Service, log *slog.Logger) *Handler {
	return &Handler{svc: svc, log: log}
}

func (h *Handler) Routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/complete", h.complete)
	mux.HandleFunc("GET /v1/providers", h.providers)
	return mux
}

func (h *Handler) complete(w http.ResponseWriter, r *http.Request) {
	var req domain.CompletionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	resp, err := h.svc.Complete(r.Context(), req)
	if err != nil {
		h.log.WarnContext(r.Context(), "complete failed", "error", err, "provider", req.Provider)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (h *Handler) providers(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"providers": h.svc.Providers()})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}