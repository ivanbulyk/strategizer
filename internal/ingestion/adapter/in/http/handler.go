package http

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/ivanbulyk/strategizer/internal/ingestion/app"
	"github.com/ivanbulyk/strategizer/internal/ingestion/domain"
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
	mux.HandleFunc("POST /v1/documents", h.ingest)
	mux.HandleFunc("DELETE /v1/documents/{clientID}/{documentID}", h.delete)
	return mux
}

func (h *Handler) ingest(w http.ResponseWriter, r *http.Request) {
	var doc domain.Document
	if err := json.NewDecoder(r.Body).Decode(&doc); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	res, err := h.svc.Ingest(r.Context(), doc)
	if err != nil {
		h.log.WarnContext(r.Context(), "ingest failed", "error", err, "client_id", doc.ClientID)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusAccepted, res)
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	clientID := r.PathValue("clientID")
	docID := r.PathValue("documentID")
	n, err := h.svc.DeleteDocument(r.Context(), clientID, docID)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": n})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}