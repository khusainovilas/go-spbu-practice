package kafka

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/khusainovilas/go-spbu-practice/internal/contract"
	"github.com/khusainovilas/go-spbu-practice/internal/domain"
)

type TaskPublisher struct {
	publisher *Publisher
}

func NewTaskPublisher(publisher *Publisher) *TaskPublisher {
	return &TaskPublisher{publisher: publisher}
}

func (p *TaskPublisher) PublishTask(ctx context.Context, lastID int) error {
	if lastID < 0 {
		return fmt.Errorf("invalid last_id %d", lastID)
	}
	value, err := json.Marshal(contract.DownloadTask{LastID: lastID})
	if err != nil {
		return fmt.Errorf("encode download task: %w", err)
	}
	return p.publisher.Publish(ctx, contract.TopicDownloadTasks, value)
}

type MoviePublisher struct {
	publisher *Publisher
}

func NewMoviePublisher(publisher *Publisher) *MoviePublisher {
	return &MoviePublisher{publisher: publisher}
}

func (p *MoviePublisher) PublishMovie(ctx context.Context, movie domain.Movie) error {
	value, err := json.Marshal(contract.FromDomain(movie))
	if err != nil {
		return fmt.Errorf("encode downloaded movie %d: %w", movie.ID, err)
	}
	return p.publisher.Publish(ctx, contract.TopicDownloaded, value)
}
