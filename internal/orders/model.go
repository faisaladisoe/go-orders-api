package orders

import "time"

type Status string

const (
	StatusPending Status = "pending"
)

type Order struct {
	ID         string
	CustomerID string
	TotalCents int
	Status     Status
	CreatedAt  time.Time
}

type CreateOrderRequest struct {
	CustomerID string `json:"customer_id"`
	TotalCents int    `json:"total_cents"`
}

type OrderResponse struct {
	ID         string    `json:"id"`
	CustomerID string    `json:"customer_id"`
	TotalCents int       `json:"total_cents"`
	Status     Status    `json:"status"`
	CreatedAt  time.Time `json:"created_at"`
}

type CreateOrderResult struct {
	StatusCode int
	Body       []byte
	Replayed   bool
}

type ListOrdersResponse struct {
	Items      []OrderResponse `json:"items"`
	NextCursor string          `json:"next_cursor,omitempty"`
}

func ToResponse(o Order) OrderResponse {
	return OrderResponse{
		ID:         o.ID,
		CustomerID: o.CustomerID,
		TotalCents: o.TotalCents,
		Status:     o.Status,
		CreatedAt:  o.CreatedAt,
	}
}
