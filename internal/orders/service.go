package orders

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

const (
	DefaultListLimit        = 20
	MaxListLimit            = 100
	maxIdempotencyKeyLength = 255
	idempotencyKeyRetention = 24 * time.Hour
)

type cursorPayload struct {
	CreatedAt string `json:"created_at"`
	ID        string `json:"id"`
}

type ListResult struct {
	Items      []Order
	NextCursor string
}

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

func (s *Service) Create(ctx context.Context, idempotencyKey string, req CreateOrderRequest) (CreateOrderResult, error) {
	customerID := strings.TrimSpace(req.CustomerID)
	if customerID == "" || req.TotalCents <= 0 {
		return CreateOrderResult{}, fmt.Errorf("%w: customer_id and positive total_cents are required", ErrInvalid)
	}
	idempotencyKey = strings.TrimSpace(idempotencyKey)
	if idempotencyKey == "" || len(idempotencyKey) > maxIdempotencyKeyLength {
		return CreateOrderResult{}, fmt.Errorf("%w: Idempotency-Key is required and must be at most %d characters", ErrInvalid, maxIdempotencyKeyLength)
	}
	now := s.now()
	id, err := newUUIDv4()
	if err != nil {
		return CreateOrderResult{}, fmt.Errorf("generate order id: %w", err)
	}

	order := Order{
		ID:         id,
		CustomerID: customerID,
		TotalCents: req.TotalCents,
		Status:     StatusPending,
		CreatedAt:  now,
	}

	canonicalRequest, err := json.Marshal(CreateOrderRequest{
		CustomerID: customerID,
		TotalCents: req.TotalCents,
	})
	if err != nil {
		return CreateOrderResult{}, fmt.Errorf("marshal canonical order request: %w", err)
	}
	requestHash := sha256.Sum256(canonicalRequest)

	responseBody, err := json.Marshal(ToResponse(order))
	if err != nil {
		return CreateOrderResult{}, fmt.Errorf("marshal order response: %w", err)
	}
	responseBody = append(responseBody, '\n')

	return s.store.Create(ctx, order, idempotencyKey, requestHash, http.StatusCreated, responseBody, now.Add(idempotencyKeyRetention))
}

func (s *Service) GetByID(ctx context.Context, id string) (Order, error) {
	if strings.TrimSpace(id) == "" {
		return Order{}, fmt.Errorf("%w: id is required", ErrInvalid)
	}
	return s.store.GetByID(ctx, id)
}

func (s *Service) List(ctx context.Context, cursor string, limit int) (ListResult, error) {
	if limit < 1 {
		limit = 1
	} else if limit > MaxListLimit {
		limit = MaxListLimit
	}

	var afterCreatedAt *time.Time
	var afterID string
	if strings.TrimSpace(cursor) != "" {
		var err error
		afterCreatedAt, afterID, err = decodeCursor(cursor)
		if err != nil {
			return ListResult{}, fmt.Errorf("%w: invalid cursor", ErrInvalid)
		}
	}

	items, err := s.store.List(ctx, afterCreatedAt, afterID, limit)
	if err != nil {
		return ListResult{}, err
	}

	hasMore := len(items) > limit
	if hasMore {
		items = items[:limit]
	}

	result := ListResult{Items: items}
	if hasMore {
		last := items[len(items)-1]
		result.NextCursor = encodeCursor(last.CreatedAt, last.ID)
	}
	return result, nil
}

func encodeCursor(createdAt time.Time, id string) string {
	payload, _ := json.Marshal(cursorPayload{
		CreatedAt: createdAt.UTC().Format(time.RFC3339Nano),
		ID:        id,
	})
	return base64.RawURLEncoding.EncodeToString(payload)
}

func decodeCursor(cursor string) (*time.Time, string, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return nil, "", err
	}

	var payload cursorPayload
	if err := json.Unmarshal(decoded, &payload); err != nil {
		return nil, "", err
	}
	createdAt, err := time.Parse(time.RFC3339Nano, payload.CreatedAt)
	if err != nil || strings.TrimSpace(payload.ID) == "" {
		return nil, "", fmt.Errorf("invalid cursor payload")
	}
	createdAt = createdAt.UTC()
	return &createdAt, payload.ID, nil
}
