package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"github.com/tecs/pvz-service/internal/domain"
	"github.com/tecs/pvz-service/internal/observability"
	"golang.org/x/crypto/bcrypt"
)

type authRepoStub struct {
	createFn func(ctx context.Context, email string, passwordHash string, role domain.Role) (domain.User, error)
	getFn    func(ctx context.Context, email string) (domain.User, error)
}

func (s authRepoStub) CreateUser(ctx context.Context, email string, passwordHash string, role domain.Role) (domain.User, error) {
	if s.createFn == nil {
		return domain.User{}, nil
	}
	return s.createFn(ctx, email, passwordHash, role)
}
func (s authRepoStub) GetUserByEmail(ctx context.Context, email string) (domain.User, error) {
	if s.getFn == nil {
		return domain.User{}, nil
	}
	return s.getFn(ctx, email)
}

type pvzRepoStub struct {
	createPVZFn       func(context.Context, domain.City) (domain.PVZ, error)
	listReportsFn     func(context.Context, *time.Time, *time.Time, int, int) ([]domain.PVZReport, error)
	listPVZFn         func(context.Context) ([]domain.PVZ, error)
	createReceptionFn func(context.Context, string) (domain.Reception, error)
	addProductFn      func(context.Context, string, domain.ProductType) (domain.Product, error)
	deleteProductFn   func(context.Context, string) error
	closeReceptionFn  func(context.Context, string) (domain.Reception, error)
}

func (s pvzRepoStub) CreatePVZ(ctx context.Context, city domain.City) (domain.PVZ, error) {
	if s.createPVZFn == nil {
		return domain.PVZ{}, nil
	}
	return s.createPVZFn(ctx, city)
}
func (s pvzRepoStub) ListPVZReports(ctx context.Context, startDate *time.Time, endDate *time.Time, page int, limit int) ([]domain.PVZReport, error) {
	if s.listReportsFn == nil {
		return nil, nil
	}
	return s.listReportsFn(ctx, startDate, endDate, page, limit)
}
func (s pvzRepoStub) ListPVZ(ctx context.Context) ([]domain.PVZ, error) {
	if s.listPVZFn == nil {
		return nil, nil
	}
	return s.listPVZFn(ctx)
}
func (s pvzRepoStub) CreateReception(ctx context.Context, pvzID string) (domain.Reception, error) {
	if s.createReceptionFn == nil {
		return domain.Reception{}, nil
	}
	return s.createReceptionFn(ctx, pvzID)
}
func (s pvzRepoStub) AddProductToOpenReception(ctx context.Context, pvzID string, productType domain.ProductType) (domain.Product, error) {
	if s.addProductFn == nil {
		return domain.Product{}, nil
	}
	return s.addProductFn(ctx, pvzID, productType)
}
func (s pvzRepoStub) DeleteLastProductFromOpenReception(ctx context.Context, pvzID string) error {
	if s.deleteProductFn == nil {
		return nil
	}
	return s.deleteProductFn(ctx, pvzID)
}
func (s pvzRepoStub) CloseOpenReception(ctx context.Context, pvzID string) (domain.Reception, error) {
	if s.closeReceptionFn == nil {
		return domain.Reception{}, nil
	}
	return s.closeReceptionFn(ctx, pvzID)
}

type tokenStub struct {
	issueFn func(userID string, role domain.Role) (string, error)
}

func (s tokenStub) Issue(userID string, role domain.Role) (string, error) {
	return s.issueFn(userID, role)
}

func newSvc(a AuthRepo, p PVZRepo, t TokenIssuer) *Service {
	return NewService(a, p, t, observability.NewMetrics(prometheus.NewRegistry()))
}

func TestDummyLoginInvalidRole(t *testing.T) {
	svc := newSvc(authRepoStub{}, pvzRepoStub{}, tokenStub{issueFn: func(userID string, role domain.Role) (string, error) {
		return "", nil
	}})
	_, err := svc.DummyLogin(context.Background(), "client")
	require.ErrorIs(t, err, domain.ErrInvalidRole)
}

func TestRegisterAndLogin(t *testing.T) {
	storedHash := ""
	svc := newSvc(
		authRepoStub{
			createFn: func(ctx context.Context, email string, passwordHash string, role domain.Role) (domain.User, error) {
				storedHash = passwordHash
				return domain.User{ID: "u1", Email: email, PasswordHash: passwordHash, Role: role}, nil
			},
			getFn: func(ctx context.Context, email string) (domain.User, error) {
				return domain.User{ID: "u1", Email: email, PasswordHash: storedHash, Role: domain.RoleEmployee}, nil
			},
		},
		pvzRepoStub{},
		tokenStub{issueFn: func(userID string, role domain.Role) (string, error) {
			return "tok", nil
		}},
	)

	u, err := svc.Register(context.Background(), "Test@Example.com", "pass123", domain.RoleEmployee)
	require.NoError(t, err)
	require.Equal(t, "test@example.com", u.Email)
	require.NotEqual(t, "pass123", storedHash)
	require.NoError(t, bcrypt.CompareHashAndPassword([]byte(storedHash), []byte("pass123")))

	token, err := svc.Login(context.Background(), "test@example.com", "pass123")
	require.NoError(t, err)
	require.Equal(t, "tok", token)

	_, err = svc.Login(context.Background(), "test@example.com", "wrong")
	require.ErrorIs(t, err, domain.ErrInvalidCredentials)
}

func TestCreatePVZValidation(t *testing.T) {
	svc := newSvc(authRepoStub{}, pvzRepoStub{createPVZFn: func(ctx context.Context, city domain.City) (domain.PVZ, error) {
		return domain.PVZ{ID: "p1", City: city, RegistrationDate: time.Now().UTC()}, nil
	}}, tokenStub{issueFn: func(userID string, role domain.Role) (string, error) { return "", nil }})

	_, err := svc.CreatePVZ(context.Background(), domain.RoleEmployee, domain.CityMoscow)
	require.ErrorIs(t, err, domain.ErrForbidden)

	_, err = svc.CreatePVZ(context.Background(), domain.RoleModerator, "Томск")
	require.ErrorIs(t, err, domain.ErrInvalidCity)

	pvz, err := svc.CreatePVZ(context.Background(), domain.RoleModerator, domain.CityMoscow)
	require.NoError(t, err)
	require.Equal(t, domain.CityMoscow, pvz.City)
}

func TestListPVZReportsValidation(t *testing.T) {
	svc := newSvc(authRepoStub{}, pvzRepoStub{listReportsFn: func(ctx context.Context, startDate *time.Time, endDate *time.Time, page int, limit int) ([]domain.PVZReport, error) {
		return []domain.PVZReport{}, nil
	}}, tokenStub{issueFn: func(userID string, role domain.Role) (string, error) { return "", nil }})

	now := time.Now().UTC()
	past := now.Add(-time.Hour)

	_, err := svc.ListPVZReports(context.Background(), "client", nil, nil, 1, 10)
	require.ErrorIs(t, err, domain.ErrForbidden)

	_, err = svc.ListPVZReports(context.Background(), domain.RoleModerator, nil, nil, 0, 10)
	require.ErrorIs(t, err, domain.ErrInvalidPagination)

	_, err = svc.ListPVZReports(context.Background(), domain.RoleModerator, &now, &past, 1, 10)
	require.ErrorIs(t, err, domain.ErrInvalidDateRange)
}

func TestReceptionAndProductRoleChecks(t *testing.T) {
	svc := newSvc(authRepoStub{}, pvzRepoStub{
		createReceptionFn: func(context.Context, string) (domain.Reception, error) { return domain.Reception{}, nil },
		addProductFn: func(context.Context, string, domain.ProductType) (domain.Product, error) {
			return domain.Product{}, nil
		},
		deleteProductFn:  func(context.Context, string) error { return nil },
		closeReceptionFn: func(context.Context, string) (domain.Reception, error) { return domain.Reception{}, nil },
	}, tokenStub{issueFn: func(userID string, role domain.Role) (string, error) { return "", nil }})

	_, err := svc.CreateReception(context.Background(), domain.RoleModerator, "pvz")
	require.ErrorIs(t, err, domain.ErrForbidden)

	_, err = svc.AddProduct(context.Background(), domain.RoleEmployee, "pvz", "unknown")
	require.ErrorIs(t, err, domain.ErrInvalidProductType)

	err = svc.DeleteLastProduct(context.Background(), domain.RoleModerator, "pvz")
	require.ErrorIs(t, err, domain.ErrForbidden)

	_, err = svc.CloseReception(context.Background(), domain.RoleModerator, "pvz")
	require.ErrorIs(t, err, domain.ErrForbidden)
}

func TestRegisterErrorPassThrough(t *testing.T) {
	svc := newSvc(
		authRepoStub{createFn: func(ctx context.Context, email string, passwordHash string, role domain.Role) (domain.User, error) {
			return domain.User{}, domain.ErrUserAlreadyExists
		}},
		pvzRepoStub{},
		tokenStub{issueFn: func(userID string, role domain.Role) (string, error) { return "", nil }},
	)
	_, err := svc.Register(context.Background(), "a@b.c", "p", domain.RoleEmployee)
	require.ErrorIs(t, err, domain.ErrUserAlreadyExists)
}

func TestCloseReceptionPassThrough(t *testing.T) {
	svc := newSvc(authRepoStub{}, pvzRepoStub{closeReceptionFn: func(context.Context, string) (domain.Reception, error) {
		return domain.Reception{}, errors.New("db")
	}}, tokenStub{issueFn: func(userID string, role domain.Role) (string, error) { return "", nil }})
	_, err := svc.CloseReception(context.Background(), domain.RoleEmployee, "p")
	require.EqualError(t, err, "db")
}

func TestDummyLoginSuccess(t *testing.T) {
	svc := newSvc(authRepoStub{}, pvzRepoStub{}, tokenStub{issueFn: func(userID string, role domain.Role) (string, error) {
		return "ok", nil
	}})
	token, err := svc.DummyLogin(context.Background(), domain.RoleEmployee)
	require.NoError(t, err)
	require.Equal(t, "ok", token)
}

func TestHappyPathOperations(t *testing.T) {
	svc := newSvc(authRepoStub{}, pvzRepoStub{
		listPVZFn: func(context.Context) ([]domain.PVZ, error) {
			return []domain.PVZ{{ID: "1", City: domain.CityMoscow, RegistrationDate: time.Now().UTC()}}, nil
		},
		createReceptionFn: func(context.Context, string) (domain.Reception, error) {
			return domain.Reception{ID: "r1", PVZID: "p1", Status: domain.ReceptionInProgress, DateTime: time.Now().UTC()}, nil
		},
		addProductFn: func(context.Context, string, domain.ProductType) (domain.Product, error) {
			return domain.Product{ID: "pr1", Type: domain.ProductElectronics, ReceptionID: "r1", DateTime: time.Now().UTC()}, nil
		},
		deleteProductFn: func(context.Context, string) error { return nil },
		closeReceptionFn: func(context.Context, string) (domain.Reception, error) {
			return domain.Reception{ID: "r1", PVZID: "p1", Status: domain.ReceptionClose, DateTime: time.Now().UTC()}, nil
		},
	}, tokenStub{issueFn: func(userID string, role domain.Role) (string, error) { return "", nil }})

	list, err := svc.ListPVZ(context.Background())
	require.NoError(t, err)
	require.Len(t, list, 1)

	rec, err := svc.CreateReception(context.Background(), domain.RoleEmployee, "p1")
	require.NoError(t, err)
	require.Equal(t, domain.ReceptionInProgress, rec.Status)

	pr, err := svc.AddProduct(context.Background(), domain.RoleEmployee, "p1", domain.ProductElectronics)
	require.NoError(t, err)
	require.Equal(t, domain.ProductElectronics, pr.Type)

	err = svc.DeleteLastProduct(context.Background(), domain.RoleEmployee, "p1")
	require.NoError(t, err)

	closed, err := svc.CloseReception(context.Background(), domain.RoleEmployee, "p1")
	require.NoError(t, err)
	require.Equal(t, domain.ReceptionClose, closed.Status)
}
