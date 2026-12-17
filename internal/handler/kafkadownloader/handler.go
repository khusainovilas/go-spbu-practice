package kafkadownloader

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/khusainovilas/go-spbu-practice/internal/contract"
)

type Service interface {
	DownloadAfter(ctx context.Context, lastID int) error
}

type Handler struct {
	service Service
}

func New(service Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) Handle(ctx context.Context, value []byte) error {
	var task contract.DownloadTask
	if err := json.Unmarshal(value, &task); err != nil {
		return fmt.Errorf("decode download task: %w", err)
	}
	if task.LastID < 0 {
		return fmt.Errorf("invalid last_id %d", task.LastID)
	}
	return h.service.DownloadAfter(ctx, task.LastID)
}
