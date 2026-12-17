// @title       Movie Service API
// @version     1.0
// @description HTTP and gRPC API backed by PostgreSQL with Redis search.
// @BasePath    /
// @schemes     http
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	moviev1 "github.com/khusainovilas/go-spbu-practice/api/movie/v1"
	_ "github.com/khusainovilas/go-spbu-practice/docs"
	"github.com/khusainovilas/go-spbu-practice/internal/adapter/postgres"
	redisstore "github.com/khusainovilas/go-spbu-practice/internal/adapter/redis"
	"github.com/khusainovilas/go-spbu-practice/internal/adapter/stand"
	"github.com/khusainovilas/go-spbu-practice/internal/handler/grpcapi"
	"github.com/khusainovilas/go-spbu-practice/internal/handler/httpapi"
	"github.com/khusainovilas/go-spbu-practice/internal/observability"
	"github.com/khusainovilas/go-spbu-practice/internal/usecase"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

func main() {
	logger := observability.NewLogger(os.Stdout)
	slog.SetDefault(logger)
	if err := run(logger); err != nil {
		logger.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	movieBaseURL := env("MOVIE_BASE_URL", "https://homeworksite.site")
	httpAddr := env("HTTP_ADDR", ":8080")
	grpcAddr := env("GRPC_ADDR", ":9090")
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		return errors.New("DATABASE_URL is required")
	}
	redisAddr := os.Getenv("REDIS_ADDR")
	if redisAddr == "" {
		return errors.New("REDIS_ADDR is required")
	}

	metrics := observability.NewMetrics()
	telemetry := observability.NewTelemetry(logger, metrics)

	startupCtx, cancelStartup := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancelStartup()
	startupCtx = observability.WithRequestID(startupCtx, observability.NewRequestID())
	startupLog := observability.LoggerFor(startupCtx, logger)
	startupLog.Info("starting", "movie_base_url", movieBaseURL, "http_addr", httpAddr, "grpc_addr", grpcAddr)

	pool, err := postgres.Open(startupCtx, databaseURL)
	if err != nil {
		return fmt.Errorf("connect to PostgreSQL: %w", err)
	}
	defer pool.Close()
	startupLog.Info("postgres connected")

	if err := postgres.ApplyMigrations(startupCtx, pool); err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}
	startupLog.Info("migrations applied")

	redisClient, err := redisstore.Open(startupCtx, redisAddr)
	if err != nil {
		return fmt.Errorf("connect to Redis: %w", err)
	}
	defer redisClient.Close()
	startupLog.Info("redis connected")

	observedRedis := observability.NewRedisStore(redisClient, metrics, logger)
	observedRepo := observability.NewRepository(postgres.NewRepository(pool), metrics, logger)
	standClient := stand.NewClient(movieBaseURL, 5*time.Second, telemetry)
	movieService := usecase.NewService(standClient, observedRepo, observedRedis, telemetry)

	if err := movieService.Sync(startupCtx); err != nil {
		return fmt.Errorf("sync movies: %w", err)
	}
	if err := movieService.RebuildSearchIndex(startupCtx); err != nil {
		return fmt.Errorf("build search index: %w", err)
	}
	cancelStartup()

	appHandler := httpapi.New(movieService, observedRedis, telemetry).Routes()
	rootMux := http.NewServeMux()
	rootMux.Handle("GET /metrics", metrics.Handler())
	rootMux.Handle("/", observability.HTTPMiddleware(logger, metrics)(appHandler))
	httpServer := &http.Server{
		Addr:    httpAddr,
		Handler: rootMux,
	}

	listener, err := net.Listen("tcp", grpcAddr)
	if err != nil {
		return fmt.Errorf("listen gRPC on %s: %w", grpcAddr, err)
	}
	grpcServer := grpc.NewServer(grpc.UnaryInterceptor(observability.UnaryServerInterceptor(logger, metrics)))
	moviev1.RegisterMovieServiceServer(grpcServer, grpcapi.New(movieService))
	reflection.Register(grpcServer)

	go func() {
		logger.Info("HTTP server listening", "http_addr", httpAddr, "grpc_addr", grpcAddr)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("HTTP server failed", "error", err)
			os.Exit(1)
		}
	}()
	go func() {
		if err := grpcServer.Serve(listener); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			logger.Error("gRPC server failed", "error", err)
			os.Exit(1)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	logger.Info("shutting down")
	_ = httpServer.Shutdown(ctx)
	grpcServer.GracefulStop()
	return nil
}

func env(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}
