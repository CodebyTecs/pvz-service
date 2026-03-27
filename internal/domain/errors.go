package domain

import "errors"

var (
	ErrInvalidRole            = errors.New("invalid role")
	ErrInvalidCity            = errors.New("city is not allowed")
	ErrInvalidProductType     = errors.New("invalid product type")
	ErrUnauthorized           = errors.New("unauthorized")
	ErrForbidden              = errors.New("forbidden")
	ErrInvalidCredentials     = errors.New("invalid credentials")
	ErrUserAlreadyExists      = errors.New("user already exists")
	ErrPVZNotFound            = errors.New("pvz not found")
	ErrReceptionAlreadyOpen   = errors.New("reception already in progress")
	ErrReceptionNotFound      = errors.New("active reception not found")
	ErrReceptionAlreadyClosed = errors.New("reception already closed")
	ErrNoProductsToDelete     = errors.New("no products to delete")
	ErrInvalidPagination      = errors.New("invalid pagination")
	ErrInvalidDateRange       = errors.New("invalid date range")
	ErrBadRequest             = errors.New("bad request")
)
