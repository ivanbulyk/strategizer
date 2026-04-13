// Package http exposes the vector store's use cases over HTTP/JSON. Each
// handler is a thin shell: parse → call use case → serialize. All
// transport-only concerns (status codes, request ids) live here.
package http

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/ivanbulyk/strategizer/internal/vectorstore/app"
	"github.com/ivanbulyk/strategizer/internal/vectorstore/domain"
)

type Handler struct {
	svc *app.Service
	log *slog.Logger
}

func NewHandler(svc *app.Service, log *slog.Logger) *Handler {
	return &Handler{svc: svc, log: log}
}

// Routes returns a *http.ServeMux with all vector-store endpoints mounted.
// Using the stdlib mux keeps us dependency-free; Go 1.22's pattern syntax
// is expressive enough for this surface.
func (h *Handler) Routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/vectors", h.upsert)
	mux.HandleFunc("POST /v1/search", h.search)
	mux.HandleFunc("DELETE /v1/documents/{clientID}/{documentID}", h.deleteDoc)
	return mux
}

type upsertReq struct {
	Vectors []domain.Vector `json:"vectors"`
}

func (h *Handler) upsert(w http.ResponseWriter, r *http.Request) {
	var req upsertReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := h.svc.UpsertBatch(r.Context(), req.Vectors); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"upserted": len(req.Vectors)})
}

type searchReq struct {
	ClientID  string    `json:"client_id"`
	Embedding []float32 `json:"embedding"`
	K         int       `json:"k"`
}

func (h *Handler) search(w http.ResponseWriter, r *http.Request) {
	var req searchReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	matches, err := h.svc.Search(r.Context(), req.ClientID, req.Embedding, req.K)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"matches": matches})
}

func (h *Handler) deleteDoc(w http.ResponseWriter, r *http.Request) {
	clientID := r.PathValue("clientID")
	docID := r.PathValue("documentID")
	n, err := h.svc.DeleteDocument(r.Context(), clientID, docID)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": n})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, status int, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Error-Status", strconv.Itoa(status))
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}