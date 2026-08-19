package domain

import "errors"

var (
	ErrNotFound            = errors.New("resource not found")
	ErrForbidden           = errors.New("resource access denied")
	ErrConflict            = errors.New("resource state conflict")
	ErrExpired             = errors.New("package expired")
	ErrRevoked             = errors.New("package revoked")
	ErrQuotaExceeded       = errors.New("quota exceeded")
	ErrInvalidState        = errors.New("invalid state transition")
	ErrIdempotencyConflict = errors.New("idempotency key already used with different request")
	ErrIntegrity           = errors.New("package integrity check failed")
	ErrPlanExpired         = errors.New("cleanup plan expired")
	ErrValidation          = errors.New("validation failed")
)
