package orders

import "errors"

var (
	ErrNotFound            = errors.New("order not found")
	ErrInvalid             = errors.New("invalid order")
	ErrIdempotencyConflict = errors.New("idempotency key reused with a different request")
)
