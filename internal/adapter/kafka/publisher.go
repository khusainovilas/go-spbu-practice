package kafka

import (
	"context"
	"fmt"
	"time"

	gokafka "github.com/segmentio/kafka-go"
)

type Publisher struct {
	writer *gokafka.Writer
}

func NewPublisher(brokers []string) *Publisher {
	return &Publisher{
		writer: &gokafka.Writer{
			Addr:                   gokafka.TCP(brokers...),
			RequiredAcks:           gokafka.RequireAll,
			AllowAutoTopicCreation: false,
			BatchTimeout:           10 * time.Millisecond,
		},
	}
}

func (p *Publisher) Publish(ctx context.Context, topic string, value []byte) error {
	if err := p.writer.WriteMessages(ctx, gokafka.Message{Topic: topic, Value: value}); err != nil {
		return fmt.Errorf("publish to %s: %w", topic, err)
	}
	return nil
}

func (p *Publisher) Close() error {
	return p.writer.Close()
}
