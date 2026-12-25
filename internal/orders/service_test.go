package orders

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fakeStore struct {
	createCalls int
	created     Order
	createErr   error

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

func (s *fakeStore) Create(_ context.Context, order Order) error {
	s.createCalls++
	s.created = order
	return s.createErr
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

	order, err := service.Create(context.Background(), CreateOrderRequest{
		CustomerID: " customer-123 ",
		TotalCents: 2500,
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	if order.ID == "" {
		t.Error("Create() returned an empty ID")
	}
	if order.CustomerID != "customer-123" {
		t.Errorf("CustomerID = %q, want %q", order.CustomerID, "customer-123")
	}
	if order.TotalCents != 2500 {
		t.Errorf("TotalCents = %d, want 2500", order.TotalCents)
	}
	if order.Status != StatusPending {
		t.Errorf("Status = %q, want %q", order.Status, StatusPending)
	}
	if !order.CreatedAt.Equal(now) {
		t.Errorf("CreatedAt = %v, want %v", order.CreatedAt, now)
	}
	if store.createCalls != 1 {
		t.Errorf("store Create() calls = %d, want 1", store.createCalls)
	}
	if store.created != order {
		t.Errorf("stored order = %+v, want %+v", store.created, order)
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

			_, err := service.Create(context.Background(), tt.req)
			if !errors.Is(err, ErrInvalid) {
				t.Errorf("Create() error = %v, want %v", err, ErrInvalid)
			}
			if store.createCalls != 0 {
				t.Errorf("store Create() calls = %d, want 0", store.createCalls)
			}
		})
	}
}

func TestServiceCreateStoreError(t *testing.T) {
	storeErr := errors.New("database unavailable")
	store := &fakeStore{createErr: storeErr}
	service := NewService(store)

	_, err := service.Create(context.Background(), CreateOrderRequest{
		CustomerID: "customer-123",
		TotalCents: 100,
	})
	if !errors.Is(err, storeErr) {
		t.Errorf("Create() error = %v, want wrapped %v", err, storeErr)
	}
	if store.createCalls != 1 {
		t.Errorf("store Create() calls = %d, want 1", store.createCalls)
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
