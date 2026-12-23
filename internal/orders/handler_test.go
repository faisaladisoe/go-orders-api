package orders

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestHandlerCreateOrder(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		wantStatus int
		wantCalls  int
	}{
		{
			name:       "creates order",
			body:       `{"customer_id":"customer-123","total_cents":2500}`,
			wantStatus: http.StatusCreated,
			wantCalls:  1,
		},
		{
			name:       "rejects malformed JSON",
			body:       `{"customer_id":`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "rejects unknown fields",
			body:       `{"customer_id":"customer-123","total_cents":2500,"extra":true}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "rejects multiple JSON values",
			body:       `{"customer_id":"customer-123","total_cents":2500} {}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "rejects invalid order",
			body:       `{"customer_id":" ","total_cents":2500}`,
			wantStatus: http.StatusBadRequest,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &fakeStore{}
			service := NewService(store)
			now := time.Date(2026, time.December, 23, 12, 0, 0, 0, time.UTC)
			service.now = func() time.Time { return now }

			mux := http.NewServeMux()
			NewHandler(service).Register(mux)

			req := httptest.NewRequest(http.MethodPost, "/orders", strings.NewReader(tt.body))
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d; body: %s", rec.Code, tt.wantStatus, rec.Body.String())
			}
			if store.createCalls != tt.wantCalls {
				t.Errorf("store Create() calls = %d, want %d", store.createCalls, tt.wantCalls)
			}

			if tt.wantStatus != http.StatusCreated {
				return
			}

			if got := rec.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
				t.Errorf("Content-Type = %q, want application/json; charset=utf-8", got)
			}

			var response OrderResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if response.ID == "" {
				t.Error("response ID is empty")
			}
			if response.CustomerID != "customer-123" {
				t.Errorf("CustomerID = %q, want %q", response.CustomerID, "customer-123")
			}
			if response.TotalCents != 2500 {
				t.Errorf("TotalCents = %d, want 2500", response.TotalCents)
			}
			if response.Status != StatusPending {
				t.Errorf("Status = %q, want %q", response.Status, StatusPending)
			}
			if !response.CreatedAt.Equal(now) {
				t.Errorf("CreatedAt = %v, want %v", response.CreatedAt, now)
			}
		})
	}
}

func TestHandlerGetOrder(t *testing.T) {
	tests := []struct {
		name       string
		storeErr   error
		wantStatus int
		wantError  string
	}{
		{
			name:       "returns order",
			wantStatus: http.StatusOK,
		},
		{
			name:       "returns not found",
			storeErr:   ErrNotFound,
			wantStatus: http.StatusNotFound,
			wantError:  "order not found",
		},
		{
			name:       "returns internal server error",
			storeErr:   errors.New("database unavailable"),
			wantStatus: http.StatusInternalServerError,
			wantError:  "internal server error",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			wantOrder := Order{
				ID:         "order-123",
				CustomerID: "customer-123",
				TotalCents: 2500,
				Status:     StatusPending,
				CreatedAt:  time.Date(2026, time.December, 23, 12, 0, 0, 0, time.UTC),
			}
			store := &fakeStore{order: wantOrder, getErr: tt.storeErr}
			mux := http.NewServeMux()
			NewHandler(NewService(store)).Register(mux)

			req := httptest.NewRequest(http.MethodGet, "/orders/order-123", nil)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d; body: %s", rec.Code, tt.wantStatus, rec.Body.String())
			}
			if store.getByIDCalls != 1 {
				t.Errorf("store GetByID() calls = %d, want 1", store.getByIDCalls)
			}
			if store.gotID != wantOrder.ID {
				t.Errorf("store GetByID() ID = %q, want %q", store.gotID, wantOrder.ID)
			}

			if tt.wantStatus == http.StatusOK {
				var response OrderResponse
				if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
					t.Fatalf("decode response: %v", err)
				}
				if response.ID != wantOrder.ID || response.CustomerID != wantOrder.CustomerID {
					t.Errorf("response = %+v, want order ID %q and customer ID %q", response, wantOrder.ID, wantOrder.CustomerID)
				}
				return
			}

			var response map[string]string
			if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
				t.Fatalf("decode error response: %v", err)
			}
			if response["error"] != tt.wantError {
				t.Errorf("error = %q, want %q", response["error"], tt.wantError)
			}
		})
	}
}
