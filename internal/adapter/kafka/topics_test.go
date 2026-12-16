package kafka

import (
	"context"
	"errors"
	"testing"

	gokafka "github.com/segmentio/kafka-go"
)

func TestTaskPublisherRejectsNegativeLastID(t *testing.T) {
	publisher := NewTaskPublisher(nil)
	if err := publisher.PublishTask(context.Background(), -1); err == nil {
		t.Fatal("expected invalid last_id error")
	}
}

func TestEnsureTopicsWithoutBrokers(t *testing.T) {
	if err := EnsureTopics(context.Background(), nil, nil); err == nil {
		t.Fatal("expected error for empty brokers")
	}
}

func TestIsTopicAlreadyExists(t *testing.T) {
	if !isTopicAlreadyExists(gokafka.TopicAlreadyExists) {
		t.Fatal("expected TopicAlreadyExists to be recognized")
	}
	if isTopicAlreadyExists(errors.New("other")) {
		t.Fatal("unexpected error recognition")
	}
}
