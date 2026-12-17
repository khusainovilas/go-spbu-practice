package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/khusainovilas/go-spbu-practice/internal/adapter/kafka"
	"github.com/khusainovilas/go-spbu-practice/internal/adapter/stand"
	"github.com/khusainovilas/go-spbu-practice/internal/config"
	"github.com/khusainovilas/go-spbu-practice/internal/contract"
	"github.com/khusainovilas/go-spbu-practice/internal/downloader/usecase"
	"github.com/khusainovilas/go-spbu-practice/internal/handler/kafkadownloader"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	movieBaseURL := config.Env("MOVIE_BASE_URL", "https://homeworksite.site")
	brokers, err := config.KafkaBrokers()
	if err != nil {
		return err
	}

	startupCtx, cancelStartup := context.WithTimeout(ctx, 2*time.Minute)
	defer cancelStartup()

	if err := kafka.EnsureTopics(startupCtx, brokers, contract.AllTopics); err != nil {
		return fmt.Errorf("prepare Kafka topics: %w", err)
	}
	cancelStartup()

	publisher := kafka.NewPublisher(brokers)
	defer publisher.Close()

	standClient := stand.NewClient(movieBaseURL, 5*time.Second)
	downloader := usecase.NewDownloader(standClient, kafka.NewMoviePublisher(publisher))
	handler := kafkadownloader.New(downloader)

	consumer := kafka.NewConsumer(
		brokers,
		"downloader-service",
		contract.TopicDownloadTasks,
		contract.TopicDownloadTasksDLQ,
		publisher,
	)
	defer consumer.Close()

	log.Printf("downloader-service is listening for %s", contract.TopicDownloadTasks)
	if err := consumer.Consume(ctx, handler.Handle); err != nil {
		return fmt.Errorf("consume download tasks: %w", err)
	}
	return nil
}
