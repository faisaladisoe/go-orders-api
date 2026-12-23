package orders

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/faisaladisoe/go-orders-api/internal/platform/httpserver"
)

const maxBodyBytes = 1 << 20 // 1 MiB

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) CreateOrder(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)

	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	var req CreateOrderRequest
	if err := dec.Decode(&req); err != nil {
		httpserver.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json body"})
		return
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		httpserver.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "body must contain a single JSON object"})
		return
	}

	order, err := h.svc.Create(r.Context(), req)
	if err != nil {
		h.writeError(w, err)
		return
	}

	httpserver.WriteJSON(w, http.StatusCreated, ToResponse(order))
}

func (h *Handler) writeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrInvalid):
		httpserver.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	case errors.Is(err, ErrNotFound):
		httpserver.WriteJSON(w, http.StatusNotFound, map[string]string{"error": "order not found"})
	default:
		httpserver.WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal server error"})
	}
}

func (h *Handler) GetOrder(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	order, err := h.svc.GetByID(r.Context(), id)
	if err != nil {
		h.writeError(w, err)
		return
	}

	httpserver.WriteJSON(w, http.StatusOK, ToResponse(order))
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /orders", h.CreateOrder)
	mux.HandleFunc("GET /orders/{id}", h.GetOrder)
}
