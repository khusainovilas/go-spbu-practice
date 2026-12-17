package kafka

import (
	"context"
	"fmt"
	"log"
	"time"

	gokafka "github.com/segmentio/kafka-go"
)

type messageReader interface {
	FetchMessage(ctx context.Context) (gokafka.Message, error)
	CommitMessages(ctx context.Context, msgs ...gokafka.Message) error
	Close() error
}

type messagePublisher interface {
	Publish(ctx context.Context, topic string, value []byte) error
}

type Consumer struct {
	reader     messageReader
	dlq        messagePublisher
	dlqTopic   string
	attempts   int
	retryDelay time.Duration
}

func NewConsumer(brokers []string, groupID, topic, dlqTopic string, dlq messagePublisher) *Consumer {
	return &Consumer{
		reader: gokafka.NewReader(gokafka.ReaderConfig{
			Brokers:        brokers,
			GroupID:        groupID,
			Topic:          topic,
			MinBytes:       1,
			MaxBytes:       10 << 20,
			MaxWait:        time.Second,
			StartOffset:    gokafka.FirstOffset,
			CommitInterval: 0,
		}),
		dlq:        dlq,
		dlqTopic:   dlqTopic,
		attempts:   3,
		retryDelay: 100 * time.Millisecond,
	}
}

func (c *Consumer) Close() error {
	return c.reader.Close()
}

func (c *Consumer) Consume(ctx context.Context, handle func(context.Context, []byte) error) error {
	for {
		msg, err := c.reader.FetchMessage(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("fetch message: %w", err)
		}

		if err := c.process(ctx, msg.Value, handle); err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}

		if err := c.reader.CommitMessages(ctx, msg); err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("commit message: %w", err)
		}
	}
}

func (c *Consumer) process(ctx context.Context, value []byte, handle func(context.Context, []byte) error) error {
	var lastErr error
	for attempt := 1; attempt <= c.attempts; attempt++ {
		err := handle(ctx, value)
		if err == nil {
			return nil
		}
		lastErr = err
		if attempt == c.attempts {
			break
		}
		if err := sleep(ctx, c.retryDelay*time.Duration(attempt)); err != nil {
			return err
		}
	}

	if err := c.dlq.Publish(ctx, c.dlqTopic, value); err != nil {
		return fmt.Errorf("publish to DLQ after %d attempts (last error: %v): %w", c.attempts, lastErr, err)
	}
	log.Printf("kafka: message moved to %s after %d attempts: %v", c.dlqTopic, c.attempts, lastErr)
	return nil
}

func sleep(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
