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
		omitKey    bool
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
		{
			name:       "requires idempotency key",
			body:       `{"customer_id":"customer-123","total_cents":2500}`,
			wantStatus: http.StatusBadRequest,
			omitKey:    true,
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
			if !tt.omitKey {
				req.Header.Set("Idempotency-Key", "test-key")
			}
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

func TestHandlerCreateOrderIdempotency(t *testing.T) {
	store := &fakeStore{}
	mux := http.NewServeMux()
	NewHandler(NewService(store)).Register(mux)

	send := func(body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/orders", strings.NewReader(body))
		req.Header.Set("Idempotency-Key", "same-key")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}

	first := send(`{"customer_id":" customer-123 ","total_cents":2500}`)
	if first.Code != http.StatusCreated {
		t.Fatalf("first status = %d, want %d; body: %s", first.Code, http.StatusCreated, first.Body.String())
	}

	replay := send("{\n  \"total_cents\": 2500,\n  \"customer_id\": \"customer-123\"\n}")
	if replay.Code != http.StatusCreated {
		t.Fatalf("replay status = %d, want %d; body: %s", replay.Code, http.StatusCreated, replay.Body.String())
	}
	if replay.Body.String() != first.Body.String() {
		t.Errorf("replay body = %q, want original body %q", replay.Body.String(), first.Body.String())
	}
	if store.createCalls != 1 {
		t.Errorf("created orders = %d, want 1", store.createCalls)
	}

	conflict := send(`{"customer_id":"customer-123","total_cents":3000}`)
	if conflict.Code != http.StatusConflict {
		t.Fatalf("conflict status = %d, want %d; body: %s", conflict.Code, http.StatusConflict, conflict.Body.String())
	}
	if store.createCalls != 1 {
		t.Errorf("created orders after conflict = %d, want 1", store.createCalls)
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

func TestHandlerListOrders(t *testing.T) {
	times := []time.Time{
		time.Date(2026, time.December, 25, 12, 0, 0, 0, time.UTC),
		time.Date(2026, time.December, 25, 11, 0, 0, 0, time.UTC),
		time.Date(2026, time.December, 25, 10, 0, 0, 0, time.UTC),
	}
	store := &fakeStore{listOrders: []Order{
		{ID: "b3fa1f80-8c31-4f4f-9f4f-5f2e25a63d11", CustomerID: "customer-1", TotalCents: 1000, Status: StatusPending, CreatedAt: times[0]},
		{ID: "b3fa1f80-8c31-4f4f-9f4f-5f2e25a63d12", CustomerID: "customer-2", TotalCents: 2000, Status: StatusPending, CreatedAt: times[1]},
		{ID: "b3fa1f80-8c31-4f4f-9f4f-5f2e25a63d13", CustomerID: "customer-3", TotalCents: 3000, Status: StatusPending, CreatedAt: times[2]},
	}}

	mux := http.NewServeMux()
	NewHandler(NewService(store)).Register(mux)

	req := httptest.NewRequest(http.MethodGet, "/orders?limit=2", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body: %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if store.listCalls != 1 {
		t.Errorf("store List() calls = %d, want 1", store.listCalls)
	}
	if store.listLimit != 2 {
		t.Errorf("store List() limit = %d, want 2", store.listLimit)
	}

	var response ListOrdersResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(response.Items) != 2 {
		t.Errorf("items = %d, want 2", len(response.Items))
	}
	if response.NextCursor == "" {
		t.Error("next_cursor is empty, want another page")
	}
}

func TestHandlerListOrdersClampsLimitAndRejectsInvalidCursor(t *testing.T) {
	t.Run("clamps limit", func(t *testing.T) {
		store := &fakeStore{}
		mux := http.NewServeMux()
		NewHandler(NewService(store)).Register(mux)

		req := httptest.NewRequest(http.MethodGet, "/orders?limit=500", nil)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
		}
		if store.listLimit != MaxListLimit {
			t.Errorf("store List() limit = %d, want %d", store.listLimit, MaxListLimit)
		}
	})

	t.Run("rejects invalid cursor", func(t *testing.T) {
		store := &fakeStore{}
		mux := http.NewServeMux()
		NewHandler(NewService(store)).Register(mux)

		req := httptest.NewRequest(http.MethodGet, "/orders?cursor=not-a-cursor", nil)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
		}
		if store.listCalls != 0 {
			t.Errorf("store List() calls = %d, want 0", store.listCalls)
		}
	})
}
