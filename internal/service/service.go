package service

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/tecs/pvz-service/internal/domain"
	"github.com/tecs/pvz-service/internal/observability"
	"golang.org/x/crypto/bcrypt"
)

type Service struct {
	authRepo AuthRepo
	pvzRepo  PVZRepo
	tokens   TokenIssuer
	metrics  *observability.Metrics
}

func NewService(authRepo AuthRepo, pvzRepo PVZRepo, tokens TokenIssuer, metrics *observability.Metrics) *Service {
	return &Service{authRepo: authRepo, pvzRepo: pvzRepo, tokens: tokens, metrics: metrics}
}

func (s *Service) DummyLogin(ctx context.Context, role domain.Role) (string, error) {
	if !domain.IsAllowedRole(role) {
		return "", domain.ErrInvalidRole
	}
	return s.tokens.Issue(uuid.NewString(), role)
}

func (s *Service) Register(ctx context.Context, email, password string, role domain.Role) (domain.User, error) {
	email = strings.TrimSpace(strings.ToLower(email))
	if email == "" || password == "" {
		return domain.User{}, domain.ErrBadRequest
	}
	if !domain.IsAllowedRole(role) {
		return domain.User{}, domain.ErrInvalidRole
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return domain.User{}, err
	}
	user, err := s.authRepo.CreateUser(ctx, email, string(hash), role)
	if err != nil {
		return domain.User{}, err
	}
	return user, nil
}

func (s *Service) Login(ctx context.Context, email, password string) (string, error) {
	email = strings.TrimSpace(strings.ToLower(email))
	if email == "" || password == "" {
		return "", domain.ErrInvalidCredentials
	}
	user, err := s.authRepo.GetUserByEmail(ctx, email)
	if err != nil {
		return "", err
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)) != nil {
		return "", domain.ErrInvalidCredentials
	}
	return s.tokens.Issue(user.ID, user.Role)
}

func (s *Service) CreatePVZ(ctx context.Context, role domain.Role, city domain.City) (domain.PVZ, error) {
	if role != domain.RoleModerator {
		return domain.PVZ{}, domain.ErrForbidden
	}
	if !domain.IsAllowedCity(city) {
		return domain.PVZ{}, domain.ErrInvalidCity
	}
	pvz, err := s.pvzRepo.CreatePVZ(ctx, city)
	if err != nil {
		return domain.PVZ{}, err
	}
	s.metrics.PVZCreatedTotal.Inc()
	return pvz, nil
}

func (s *Service) ListPVZReports(ctx context.Context, role domain.Role, startDate, endDate *time.Time, page, limit int) ([]domain.PVZReport, error) {
	if role != domain.RoleEmployee && role != domain.RoleModerator {
		return nil, domain.ErrForbidden
	}
	if page < 1 || limit < 1 || limit > 30 {
		return nil, domain.ErrInvalidPagination
	}
	if startDate != nil && endDate != nil && endDate.Before(*startDate) {
		return nil, domain.ErrInvalidDateRange
	}
	return s.pvzRepo.ListPVZReports(ctx, startDate, endDate, page, limit)
}

func (s *Service) ListPVZ(ctx context.Context) ([]domain.PVZ, error) {
	return s.pvzRepo.ListPVZ(ctx)
}

func (s *Service) CreateReception(ctx context.Context, role domain.Role, pvzID string) (domain.Reception, error) {
	if role != domain.RoleEmployee {
		return domain.Reception{}, domain.ErrForbidden
	}
	reception, err := s.pvzRepo.CreateReception(ctx, pvzID)
	if err != nil {
		return domain.Reception{}, err
	}
	s.metrics.ReceptionsCreated.Inc()
	return reception, nil
}

func (s *Service) AddProduct(ctx context.Context, role domain.Role, pvzID string, productType domain.ProductType) (domain.Product, error) {
	if role != domain.RoleEmployee {
		return domain.Product{}, domain.ErrForbidden
	}
	if !domain.IsAllowedProductType(productType) {
		return domain.Product{}, domain.ErrInvalidProductType
	}
	product, err := s.pvzRepo.AddProductToOpenReception(ctx, pvzID, productType)
	if err != nil {
		return domain.Product{}, err
	}
	s.metrics.ProductsAdded.Inc()
	return product, nil
}

func (s *Service) DeleteLastProduct(ctx context.Context, role domain.Role, pvzID string) error {
	if role != domain.RoleEmployee {
		return domain.ErrForbidden
	}
	return s.pvzRepo.DeleteLastProductFromOpenReception(ctx, pvzID)
}

func (s *Service) CloseReception(ctx context.Context, role domain.Role, pvzID string) (domain.Reception, error) {
	if role != domain.RoleEmployee {
		return domain.Reception{}, domain.ErrForbidden
	}
	reception, err := s.pvzRepo.CloseOpenReception(ctx, pvzID)
	if err != nil {
		if errors.Is(err, domain.ErrReceptionAlreadyClosed) {
			return domain.Reception{}, domain.ErrReceptionAlreadyClosed
		}
		return domain.Reception{}, err
	}
	return reception, nil
}
