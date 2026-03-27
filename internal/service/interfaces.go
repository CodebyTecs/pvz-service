package service

import (
	"context"
	"time"

	"github.com/tecs/pvz-service/internal/domain"
)

type AuthRepo interface {
	CreateUser(ctx context.Context, email string, passwordHash string, role domain.Role) (domain.User, error)
	GetUserByEmail(ctx context.Context, email string) (domain.User, error)
}

type PVZRepo interface {
	CreatePVZ(ctx context.Context, city domain.City) (domain.PVZ, error)
	ListPVZReports(ctx context.Context, startDate *time.Time, endDate *time.Time, page int, limit int) ([]domain.PVZReport, error)
	ListPVZ(ctx context.Context) ([]domain.PVZ, error)
	CreateReception(ctx context.Context, pvzID string) (domain.Reception, error)
	AddProductToOpenReception(ctx context.Context, pvzID string, productType domain.ProductType) (domain.Product, error)
	DeleteLastProductFromOpenReception(ctx context.Context, pvzID string) error
	CloseOpenReception(ctx context.Context, pvzID string) (domain.Reception, error)
}

type TokenIssuer interface {
	Issue(userID string, role domain.Role) (string, error)
}
