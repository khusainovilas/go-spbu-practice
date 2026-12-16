package kafkacatalog

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/khusainovilas/go-spbu-practice/internal/contract"
	"github.com/khusainovilas/go-spbu-practice/internal/domain"
)

type Service interface {
	SaveDownloadedMovie(ctx context.Context, movie domain.Movie) error
}

type Handler struct {
	service Service
}

func New(service Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) Handle(ctx context.Context, value []byte) error {
	var message contract.DownloadedMovie
	if err := json.Unmarshal(value, &message); err != nil {
		return fmt.Errorf("decode downloaded movie: %w", err)
	}
	movie, err := message.ToDomain()
	if err != nil {
		return fmt.Errorf("decode downloaded movie: %w", err)
	}
	return h.service.SaveDownloadedMovie(ctx, movie)
}
