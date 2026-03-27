package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"github.com/tecs/pvz-service/internal/auth"
	"github.com/tecs/pvz-service/internal/domain"
	"github.com/tecs/pvz-service/internal/observability"
	"github.com/tecs/pvz-service/internal/repository/postgres"
	"github.com/tecs/pvz-service/internal/service"
	grpctransport "github.com/tecs/pvz-service/internal/transport/grpc"
	pb "github.com/tecs/pvz-service/internal/transport/grpc/pvzv1"
	httptransport "github.com/tecs/pvz-service/internal/transport/httpserver"
	"google.golang.org/grpc"
	"google.golang.org/grpc/test/bufconn"
)

func TestIntegrationReceptionFlow(t *testing.T) {
	dsn := os.Getenv("TEST_DB_DSN")
	if dsn == "" {
		t.Skip("TEST_DB_DSN is not set")
	}
	ctx := context.Background()
	repo, err := postgres.New(ctx, dsn)
	require.NoError(t, err)
	defer repo.Close()

	require.NoError(t, postgres.ApplyMigrations(ctx, repo.Pool(), "../migrations"))
	_, _ = repo.Pool().Exec(ctx, "DELETE FROM products")
	_, _ = repo.Pool().Exec(ctx, "DELETE FROM receptions")
	_, _ = repo.Pool().Exec(ctx, "DELETE FROM pvz")
	_, _ = repo.Pool().Exec(ctx, "DELETE FROM users")

	reg := prometheus.NewRegistry()
	metrics := observability.NewMetrics(reg)
	jwtManager := auth.NewJWTManager("secret", time.Hour)
	svc := service.NewService(repo, repo, jwtManager, metrics)
	h := httptransport.NewHandler(svc, jwtManager)
	router := metrics.Middleware(h.Router())

	moderatorToken, err := jwtManager.Issue("m1", domain.RoleModerator)
	require.NoError(t, err)
	employeeToken, err := jwtManager.Issue("e1", domain.RoleEmployee)
	require.NoError(t, err)

	pvzID := createPVZ(t, router, moderatorToken)
	createReception(t, router, employeeToken, pvzID)
	for i := 0; i < 50; i++ {
		addProduct(t, router, employeeToken, pvzID)
	}
	closeReception(t, router, employeeToken, pvzID)

	grpcSrv := grpc.NewServer()
	pb.RegisterPVZServiceServer(grpcSrv, grpctransport.NewServer(svc))
	lis := bufconn.Listen(1024 * 1024)
	go func() {
		_ = grpcSrv.Serve(lis)
	}()
	defer grpcSrv.Stop()

	conn, err := grpc.DialContext(ctx, "bufnet", grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) {
		return lis.Dial()
	}), grpc.WithInsecure())
	require.NoError(t, err)
	defer conn.Close()

	client := pb.NewPVZServiceClient(conn)
	grpcRes, err := client.GetPVZList(ctx, &pb.GetPVZListRequest{})
	require.NoError(t, err)
	require.NotEmpty(t, grpcRes.Pvzs)

	metricFamilies, err := reg.Gather()
	require.NoError(t, err)
	require.NotEmpty(t, metricFamilies)
}

func createPVZ(t *testing.T, h http.Handler, token string) string {
	body := map[string]any{"city": "Москва"}
	res := doJSON(t, h, http.MethodPost, "/pvz", body, token)
	require.Equal(t, http.StatusCreated, res.Code)
	var out map[string]any
	require.NoError(t, json.NewDecoder(res.Body).Decode(&out))
	id, _ := out["id"].(string)
	require.NotEmpty(t, id)
	return id
}

func createReception(t *testing.T, h http.Handler, token, pvzID string) {
	body := map[string]any{"pvzId": pvzID}
	res := doJSON(t, h, http.MethodPost, "/receptions", body, token)
	require.Equal(t, http.StatusCreated, res.Code)
}

func addProduct(t *testing.T, h http.Handler, token, pvzID string) {
	body := map[string]any{"pvzId": pvzID, "type": "электроника"}
	res := doJSON(t, h, http.MethodPost, "/products", body, token)
	require.Equal(t, http.StatusCreated, res.Code)
}

func closeReception(t *testing.T, h http.Handler, token, pvzID string) {
	res := doJSON(t, h, http.MethodPost, "/pvz/"+pvzID+"/close_last_reception", nil, token)
	require.Equal(t, http.StatusOK, res.Code)
	var out map[string]any
	require.NoError(t, json.NewDecoder(res.Body).Decode(&out))
	require.Equal(t, "close", out["status"])
}

func doJSON(t *testing.T, h http.Handler, method, path string, body any, token string) *httptest.ResponseRecorder {
	t.Helper()
	var payload []byte
	if body != nil {
		var err error
		payload, err = json.Marshal(body)
		require.NoError(t, err)
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}
