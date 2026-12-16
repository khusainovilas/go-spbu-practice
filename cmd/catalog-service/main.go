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
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	moviev1 "github.com/khusainovilas/go-spbu-practice/api/movie/v1"
	_ "github.com/khusainovilas/go-spbu-practice/docs"
	"github.com/khusainovilas/go-spbu-practice/internal/adapter/kafka"
	"github.com/khusainovilas/go-spbu-practice/internal/adapter/postgres"
	redisstore "github.com/khusainovilas/go-spbu-practice/internal/adapter/redis"
	"github.com/khusainovilas/go-spbu-practice/internal/config"
	"github.com/khusainovilas/go-spbu-practice/internal/contract"
	"github.com/khusainovilas/go-spbu-practice/internal/handler/grpcapi"
	"github.com/khusainovilas/go-spbu-practice/internal/handler/httpapi"
	"github.com/khusainovilas/go-spbu-practice/internal/handler/kafkacatalog"
	"github.com/khusainovilas/go-spbu-practice/internal/usecase"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	httpAddr := config.Env("HTTP_ADDR", ":8080")
	grpcAddr := config.Env("GRPC_ADDR", ":9090")
	databaseURL, err := config.Required("DATABASE_URL")
	if err != nil {
		return err
	}
	redisAddr, err := config.Required("REDIS_ADDR")
	if err != nil {
		return err
	}
	brokers, err := config.KafkaBrokers()
	if err != nil {
		return err
	}

	startupCtx, cancelStartup := context.WithTimeout(ctx, 30*time.Minute)
	defer cancelStartup()

	pool, err := postgres.Open(startupCtx, databaseURL)
	if err != nil {
		return fmt.Errorf("connect to PostgreSQL: %w", err)
	}
	defer pool.Close()

	if err := postgres.ApplyMigrations(startupCtx, pool); err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}

	redisClient, err := redisstore.Open(startupCtx, redisAddr)
	if err != nil {
		return fmt.Errorf("connect to Redis: %w", err)
	}
	defer redisClient.Close()

	if err := kafka.EnsureTopics(startupCtx, brokers, contract.AllTopics); err != nil {
		return fmt.Errorf("prepare Kafka topics: %w", err)
	}

	publisher := kafka.NewPublisher(brokers)
	defer publisher.Close()

	movieService := usecase.NewService(
		postgres.NewRepository(pool),
		redisClient,
		kafka.NewTaskPublisher(publisher),
	)

	if err := movieService.RebuildSearchIndex(startupCtx); err != nil {
		return fmt.Errorf("build search index: %w", err)
	}

	consumer := kafka.NewConsumer(
		brokers,
		"catalog-service",
		contract.TopicDownloaded,
		contract.TopicDownloadedDLQ,
		publisher,
	)
	defer consumer.Close()

	downloadedHandler := kafkacatalog.New(movieService)
	consumerDone := make(chan error, 1)
	go func() {
		consumerDone <- consumer.Consume(ctx, downloadedHandler.Handle)
	}()

	if err := movieService.RequestSync(startupCtx); err != nil {
		return fmt.Errorf("request movie download: %w", err)
	}
	cancelStartup()

	httpServer := &http.Server{
		Addr:    httpAddr,
		Handler: httpapi.New(movieService, redisClient).Routes(),
	}

	listener, err := net.Listen("tcp", grpcAddr)
	if err != nil {
		return fmt.Errorf("listen gRPC on %s: %w", grpcAddr, err)
	}
	grpcServer := grpc.NewServer()
	moviev1.RegisterMovieServiceServer(grpcServer, grpcapi.New(movieService))
	reflection.Register(grpcServer)

	go func() {
		log.Printf("HTTP on %s, gRPC on %s", httpAddr, grpcAddr)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("HTTP server: %v", err)
		}
	}()
	go func() {
		if err := grpcServer.Serve(listener); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			log.Fatalf("gRPC server: %v", err)
		}
	}()

	select {
	case <-ctx.Done():
	case err := <-consumerDone:
		if err != nil {
			return fmt.Errorf("consume downloaded movies: %w", err)
		}
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(shutdownCtx)
	grpcServer.GracefulStop()
	return nil
}
