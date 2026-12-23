package orders

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

type Service struct {
	store Store
	now   func() time.Time
}

func NewService(store Store) *Service {
	return &Service{
		store: store,
		now:   func() time.Time { return time.Now().UTC() },
	}
}

func newUUIDv4() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	hexStr := hex.EncodeToString(b[:])
	return fmt.Sprintf("%s-%s-%s-%s-%s", hexStr[0:8], hexStr[8:12], hexStr[12:16], hexStr[16:20], hexStr[20:32]), nil
}

func (s *Service) Create(ctx context.Context, req CreateOrderRequest) (Order, error) {
	customerID := strings.TrimSpace(req.CustomerID)
	if customerID == "" || req.TotalCents <= 0 {
		return Order{}, fmt.Errorf("%w: customer_id and positive total_cents are required", ErrInvalid)
	}
	id, err := newUUIDv4()
	if err != nil {
		return Order{}, fmt.Errorf("generate order id: %w", err)
	}

	order := Order{
		ID:         id,
		CustomerID: customerID,
		TotalCents: req.TotalCents,
		Status:     StatusPending,
		CreatedAt:  s.now(),
	}

	if err := s.store.Create(ctx, order); err != nil {
		return Order{}, err
	}
	return order, nil
}

func (s *Service) GetByID(ctx context.Context, id string) (Order, error) {
	if strings.TrimSpace(id) == "" {
		return Order{}, fmt.Errorf("%w: id is required", ErrInvalid)
	}
	return s.store.GetByID(ctx, id)
}
