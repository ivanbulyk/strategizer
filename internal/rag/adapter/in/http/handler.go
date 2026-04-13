package http

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/ivanbulyk/strategizer/internal/rag/app"
	"github.com/ivanbulyk/strategizer/internal/rag/domain"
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
	mux.HandleFunc("POST /v1/answer", h.answer)
	return mux
}

func (h *Handler) answer(w http.ResponseWriter, r *http.Request) {
	var q domain.Query
	if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	ans, err := h.svc.Answer(r.Context(), q)
	if err != nil {
		h.log.WarnContext(r.Context(), "answer failed", "error", err, "client_id", q.ClientID)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, ans)
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}