package orders

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"

	"github.com/faisaladisoe/go-orders-api/internal/platform/httpserver"
)

const maxBodyBytes = 1 << 20 // 1 MiB

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /orders", h.CreateOrder)
	mux.HandleFunc("GET /orders", h.ListOrders)
	mux.HandleFunc("GET /orders/{id}", h.GetOrder)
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

	result, err := h.svc.Create(r.Context(), r.Header.Get("Idempotency-Key"), req)
	if err != nil {
		h.writeError(w, err)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(result.StatusCode)
	_, _ = w.Write(result.Body)
}

func (h *Handler) writeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrInvalid):
		httpserver.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	case errors.Is(err, ErrNotFound):
		httpserver.WriteJSON(w, http.StatusNotFound, map[string]string{"error": "order not found"})
	case errors.Is(err, ErrIdempotencyConflict):
		httpserver.WriteJSON(w, http.StatusConflict, map[string]string{"error": "Idempotency-Key was already used with a different request"})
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

func (h *Handler) ListOrders(w http.ResponseWriter, r *http.Request) {
	limit := DefaultListLimit
	if rawLimit := r.URL.Query().Get("limit"); rawLimit != "" {
		parsed, err := strconv.Atoi(rawLimit)
		if err != nil {
			h.writeError(w, fmt.Errorf("%w: limit must be an integer", ErrInvalid))
			return
		}
		limit = parsed
	}
	if limit < 1 {
		limit = 1
	} else if limit > MaxListLimit {
		limit = MaxListLimit
	}

	result, err := h.svc.List(r.Context(), r.URL.Query().Get("cursor"), limit)
	if err != nil {
		h.writeError(w, err)
		return
	}

	items := make([]OrderResponse, 0, len(result.Items))
	for _, order := range result.Items {
		items = append(items, ToResponse(order))
	}
	httpserver.WriteJSON(w, http.StatusOK, ListOrdersResponse{
		Items:      items,
		NextCursor: result.NextCursor,
	})
}
