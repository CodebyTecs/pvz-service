package main

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/tecs/pvz-service/internal/auth"
	"github.com/tecs/pvz-service/internal/config"
	"github.com/tecs/pvz-service/internal/observability"
	"github.com/tecs/pvz-service/internal/repository/postgres"
	"github.com/tecs/pvz-service/internal/service"
	grpctransport "github.com/tecs/pvz-service/internal/transport/grpc"
	pb "github.com/tecs/pvz-service/internal/transport/grpc/pvzv1"
	httptransport "github.com/tecs/pvz-service/internal/transport/httpserver"
	"golang.org/x/sync/errgroup"
	"google.golang.org/grpc"
)

func main() {
	cfg := config.Load()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	repo, err := postgres.New(ctx, cfg.DBDSN)
	if err != nil {
		logger.Error("db connect failed", "err", err)
		os.Exit(1)
	}
	defer repo.Close()

	if err = postgres.ApplyMigrations(ctx, repo.Pool(), "migrations"); err != nil {
		logger.Error("migration failed", "err", err)
		os.Exit(1)
	}

	reg := prometheus.NewRegistry()
	metrics := observability.NewMetrics(reg)
	jwtManager := auth.NewJWTManager(cfg.JWTSecret, cfg.JWTTTL)
	svc := service.NewService(repo, repo, jwtManager, metrics)

	handler := httptransport.NewHandler(svc, jwtManager)
	httpRouter := chi.NewRouter()
	httpRouter.Use(middleware.RequestID)
	httpRouter.Use(middleware.Recoverer)
	httpRouter.Use(metrics.Middleware)
	httpRouter.Mount("/", handler.Router())

	httpSrv := &http.Server{Addr: ":" + cfg.HTTPPort, Handler: httpRouter}
	metricsMux := http.NewServeMux()
	metricsMux.Handle("/metrics", metrics.Handler())
	metricsSrv := &http.Server{Addr: ":" + cfg.MetricsPort, Handler: metricsMux}

	grpcSrv := grpc.NewServer()
	pb.RegisterPVZServiceServer(grpcSrv, grpctransport.NewServer(svc))
	grpcLis, err := net.Listen("tcp", ":"+cfg.GRPCPort)
	if err != nil {
		logger.Error("grpc listen failed", "err", err)
		os.Exit(1)
	}

	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() error {
		logger.Info("http server started", "port", cfg.HTTPPort)
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			return err
		}
		return nil
	})
	g.Go(func() error {
		logger.Info("metrics server started", "port", cfg.MetricsPort)
		if err := metricsSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			return err
		}
		return nil
	})
	g.Go(func() error {
		logger.Info("grpc server started", "port", cfg.GRPCPort)
		if err := grpcSrv.Serve(grpcLis); err != nil {
			return err
		}
		return nil
	})
	g.Go(func() error {
		<-gctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownWait)
		defer cancel()
		grpcSrv.GracefulStop()
		_ = httpSrv.Shutdown(shutdownCtx)
		_ = metricsSrv.Shutdown(shutdownCtx)
		return nil
	})

	if err = g.Wait(); err != nil {
		logger.Error("service stopped with error", "err", err)
		os.Exit(1)
	}
	logger.Info("service stopped", "at", time.Now().UTC())
}
