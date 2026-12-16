package kafka

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"

	gokafka "github.com/segmentio/kafka-go"
)

func EnsureTopics(ctx context.Context, brokers []string, topics []string) error {
	if len(brokers) == 0 {
		return errors.New("no Kafka brokers configured")
	}

	conn, err := gokafka.DialContext(ctx, "tcp", brokers[0])
	if err != nil {
		return fmt.Errorf("connect to Kafka: %w", err)
	}
	defer conn.Close()

	controller, err := conn.Controller()
	if err != nil {
		return fmt.Errorf("find Kafka controller: %w", err)
	}

	controllerConn, err := gokafka.DialContext(ctx, "tcp", net.JoinHostPort(controller.Host, strconv.Itoa(controller.Port)))
	if err != nil {
		return fmt.Errorf("connect to Kafka controller: %w", err)
	}
	defer controllerConn.Close()

	for _, topic := range topics {
		err := controllerConn.CreateTopics(gokafka.TopicConfig{
			Topic:             topic,
			NumPartitions:     1,
			ReplicationFactor: 1,
		})
		if err == nil || isTopicAlreadyExists(err) {
			continue
		}
		return fmt.Errorf("create topic %s: %w", topic, err)
	}
	return nil
}

func isTopicAlreadyExists(err error) bool {
	var kafkaErr gokafka.Error
	return errors.As(err, &kafkaErr) && kafkaErr == gokafka.TopicAlreadyExists
}
