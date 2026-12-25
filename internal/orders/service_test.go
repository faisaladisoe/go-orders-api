package orders

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"
)

type fakeIdempotencyKey struct {
	customerID string
	key        string
}

type fakeIdempotencyRecord struct {
	requestHash [32]byte
	result      CreateOrderResult
}

type fakeStore struct {
	createCalls    int
	created        Order
	createErr      error
	createAttempts int
	idempotency    map[fakeIdempotencyKey]fakeIdempotencyRecord

	getByIDCalls int
	gotID        string
	order        Order
	getErr       error

	listCalls   int
	listOrders  []Order
	listErr     error
	listAfter   *time.Time
	listAfterID string
	listLimit   int
}

func (s *fakeStore) Create(
	_ context.Context,
	order Order,
	key string,
	requestHash [32]byte,
	responseStatus int,
	responseBody []byte,
	_ time.Time,
) (CreateOrderResult, error) {
	s.createAttempts++
	if s.idempotency == nil {
		s.idempotency = make(map[fakeIdempotencyKey]fakeIdempotencyRecord)
	}
	idemKey := fakeIdempotencyKey{customerID: order.CustomerID, key: key}
	if record, ok := s.idempotency[idemKey]; ok {
		if record.requestHash != requestHash {
			return CreateOrderResult{}, ErrIdempotencyConflict
		}
		result := record.result
		result.Replayed = true
		return result, nil
	}
	if s.createErr != nil {
		return CreateOrderResult{}, s.createErr
	}
	s.createCalls++
	s.created = order
	result := CreateOrderResult{StatusCode: responseStatus, Body: responseBody}
	s.idempotency[idemKey] = fakeIdempotencyRecord{requestHash: requestHash, result: result}
	return result, nil
}

func (s *fakeStore) GetByID(_ context.Context, id string) (Order, error) {
	s.getByIDCalls++
	s.gotID = id
	return s.order, s.getErr
}

func (s *fakeStore) List(_ context.Context, after *time.Time, afterID string, limit int) ([]Order, error) {
	s.listCalls++
	s.listAfter = after
	s.listAfterID = afterID
	s.listLimit = limit
	return s.listOrders, s.listErr
}

func TestServiceCreate(t *testing.T) {
	store := &fakeStore{}
	service := NewService(store)
	now := time.Date(2026, time.December, 23, 12, 0, 0, 0, time.UTC)
	service.now = func() time.Time { return now }

	result, err := service.Create(context.Background(), "create-key", CreateOrderRequest{
		CustomerID: " customer-123 ",
		TotalCents: 2500,
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	var response OrderResponse
	if err := json.Unmarshal(result.Body, &response); err != nil {
		t.Fatalf("decode Create() response: %v", err)
	}

	if response.ID == "" {
		t.Error("Create() response has an empty ID")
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
	if result.StatusCode != 201 || result.Replayed {
		t.Errorf("Create() result = %+v, want first-time 201 response", result)
	}
	if store.createCalls != 1 {
		t.Errorf("stored orders = %d, want 1", store.createCalls)
	}
	if store.created.ID != response.ID {
		t.Errorf("stored order ID = %q, want response ID %q", store.created.ID, response.ID)
	}
}

func TestServiceCreateInvalidRequest(t *testing.T) {
	tests := []struct {
		name string
		req  CreateOrderRequest
	}{
		{
			name: "empty customer ID",
			req:  CreateOrderRequest{TotalCents: 100},
		},
		{
			name: "whitespace customer ID",
			req:  CreateOrderRequest{CustomerID: "  ", TotalCents: 100},
		},
		{
			name: "zero total",
			req:  CreateOrderRequest{CustomerID: "customer-123"},
		},
		{
			name: "negative total",
			req:  CreateOrderRequest{CustomerID: "customer-123", TotalCents: -1},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &fakeStore{}
			service := NewService(store)

			_, err := service.Create(context.Background(), "create-key", tt.req)
			if !errors.Is(err, ErrInvalid) {
				t.Errorf("Create() error = %v, want %v", err, ErrInvalid)
			}
			if store.createAttempts != 0 {
				t.Errorf("idempotent store calls = %d, want 0", store.createAttempts)
			}
		})
	}

	t.Run("requires idempotency key", func(t *testing.T) {
		store := &fakeStore{}
		service := NewService(store)
		_, err := service.Create(context.Background(), " ", CreateOrderRequest{
			CustomerID: "customer-123",
			TotalCents: 100,
		})
		if !errors.Is(err, ErrInvalid) {
			t.Errorf("Create() error = %v, want %v", err, ErrInvalid)
		}
		if store.createAttempts != 0 {
			t.Errorf("idempotent store calls = %d, want 0", store.createAttempts)
		}
	})
}

func TestServiceCreateStoreError(t *testing.T) {
	storeErr := errors.New("database unavailable")
	store := &fakeStore{createErr: storeErr}
	service := NewService(store)

	_, err := service.Create(context.Background(), "create-key", CreateOrderRequest{
		CustomerID: "customer-123",
		TotalCents: 100,
	})
	if !errors.Is(err, storeErr) {
		t.Errorf("Create() error = %v, want wrapped %v", err, storeErr)
	}
	if store.createAttempts != 1 {
		t.Errorf("idempotent store calls = %d, want 1", store.createAttempts)
	}
}

func TestServiceGetByID(t *testing.T) {
	want := Order{ID: "order-123", CustomerID: "customer-123"}
	store := &fakeStore{order: want}
	service := NewService(store)

	got, err := service.GetByID(context.Background(), "order-123")
	if err != nil {
		t.Fatalf("GetByID() error = %v", err)
	}
	if got != want {
		t.Errorf("GetByID() = %+v, want %+v", got, want)
	}
	if store.getByIDCalls != 1 {
		t.Errorf("store GetByID() calls = %d, want 1", store.getByIDCalls)
	}
	if store.gotID != "order-123" {
		t.Errorf("store GetByID() ID = %q, want %q", store.gotID, "order-123")
	}

	store.getByIDCalls = 0
	_, err = service.GetByID(context.Background(), "  ")
	if !errors.Is(err, ErrInvalid) {
		t.Errorf("GetByID() with blank ID error = %v, want %v", err, ErrInvalid)
	}
	if store.getByIDCalls != 0 {
		t.Errorf("store GetByID() calls for blank ID = %d, want 0", store.getByIDCalls)
	}
}

func TestServiceList(t *testing.T) {
	first := time.Date(2026, time.December, 25, 9, 0, 0, 0, time.UTC)
	second := first.Add(-time.Minute)
	store := &fakeStore{listOrders: []Order{
		{ID: "b3fa1f80-8c31-4f4f-9f4f-5f2e25a63d11", CreatedAt: first},
		{ID: "b3fa1f80-8c31-4f4f-9f4f-5f2e25a63d12", CreatedAt: second},
		{ID: "b3fa1f80-8c31-4f4f-9f4f-5f2e25a63d13", CreatedAt: second.Add(-time.Minute)},
	}}
	service := NewService(store)

	result, err := service.List(context.Background(), "", 2)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(result.Items) != 2 {
		t.Fatalf("List() items = %d, want 2", len(result.Items))
	}
	if result.NextCursor == "" {
		t.Fatal("List() next cursor is empty")
	}
	if store.listLimit != 2 {
		t.Errorf("store List() limit = %d, want 2", store.listLimit)
	}
	if store.listAfter != nil || store.listAfterID != "" {
		t.Errorf("first page cursor = (%v, %q), want empty", store.listAfter, store.listAfterID)
	}

	after, id, err := decodeCursor(result.NextCursor)
	if err != nil {
		t.Fatalf("decode cursor: %v", err)
	}
	if after == nil || id != "b3fa1f80-8c31-4f4f-9f4f-5f2e25a63d12" {
		t.Errorf("decoded cursor = (%v, %q), want second order", after, id)
	}
}
