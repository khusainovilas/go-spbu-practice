package usecase

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/khusainovilas/go-spbu-practice/internal/domain"
)

type MovieRepository interface {
	GetLast(ctx context.Context) (domain.Movie, error)
	ListRange(ctx context.Context, from, to int) ([]domain.Movie, error)
	ListByIDs(ctx context.Context, ids []int) ([]domain.Movie, error)
	ListIDs(ctx context.Context) ([]int, error)
	Upsert(ctx context.Context, movie domain.Movie) error
}

type SearchStore interface {
	ReplaceIndex(ctx context.Context, index map[string][]int) error
	AddMovie(ctx context.Context, id int, words []string) error
	ClearCache(ctx context.Context) error
	FindIDs(ctx context.Context, words []string) ([]int, error)
}

type DownloadTaskPublisher interface {
	PublishTask(ctx context.Context, lastID int) error
}

type MovieUseCase interface {
	LoadMovies(ctx context.Context, from, to int) (domain.LoadResult, error)
	GetLastMovie(ctx context.Context) (domain.Movie, error)
	Search(ctx context.Context, query string) ([]domain.Movie, error)
}

type Service struct {
	repository MovieRepository
	search     SearchStore
	tasks      DownloadTaskPublisher
}

func NewService(repository MovieRepository, search SearchStore, tasks DownloadTaskPublisher) *Service {
	return &Service{repository: repository, search: search, tasks: tasks}
}

var _ MovieUseCase = (*Service)(nil)

// LoadMovies reads movies in [from; to] from the database.
func (s *Service) LoadMovies(ctx context.Context, from, to int) (domain.LoadResult, error) {
	if err := validateRange(from, to); err != nil {
		return domain.LoadResult{}, err
	}

	movies, err := s.repository.ListRange(ctx, from, to)
	if err != nil {
		return domain.LoadResult{}, err
	}

	byID := make(map[int]domain.Movie, len(movies))
	for _, movie := range movies {
		byID[movie.ID] = movie
	}

	var result domain.LoadResult
	for id := from; id <= to; id++ {
		movie, ok := byID[id]
		if !ok {
			result.Failed = append(result.Failed, domain.FailedMovie{
				ID:  id,
				Err: fmt.Errorf("movie %d: %w", id, domain.ErrNotFound),
			})
			continue
		}
		result.Movies = append(result.Movies, movie)
	}
	return result, nil
}

// RequestSync publishes the maximum movie id from PostgreSQL to Kafka.
func (s *Service) RequestSync(ctx context.Context) error {
	lastID := 0
	last, err := s.repository.GetLast(ctx)
	if err == nil {
		lastID = last.ID
	} else if !errors.Is(err, domain.ErrNotFound) {
		return err
	}
	return s.tasks.PublishTask(ctx, lastID)
}

// SaveDownloadedMovie saves a movie from Kafka, updates the index and clears the search cache.
func (s *Service) SaveDownloadedMovie(ctx context.Context, movie domain.Movie) error {
	if movie.ID <= 0 {
		return fmt.Errorf("invalid movie id %d", movie.ID)
	}
	if err := s.repository.Upsert(ctx, movie); err != nil {
		return err
	}

	words := searchWords(movie.Title + " " + movie.Director)
	if err := s.search.AddMovie(ctx, movie.ID, words); err != nil {
		return err
	}
	return s.search.ClearCache(ctx)
}

// RebuildSearchIndex rebuilds the Redis index from all movies in PostgreSQL.
func (s *Service) RebuildSearchIndex(ctx context.Context) error {
	ids, err := s.repository.ListIDs(ctx)
	if err != nil {
		return err
	}
	movies, err := s.repository.ListByIDs(ctx, ids)
	if err != nil {
		return err
	}

	index := make(map[string][]int)
	for _, movie := range movies {
		for _, word := range searchWords(movie.Title + " " + movie.Director) {
			index[word] = append(index[word], movie.ID)
		}
	}
	return s.search.ReplaceIndex(ctx, index)
}

// Search finds movie ids in Redis and loads the movies from PostgreSQL.
func (s *Service) Search(ctx context.Context, query string) ([]domain.Movie, error) {
	words := searchWords(query)
	if len(words) == 0 {
		return []domain.Movie{}, nil
	}

	ids, err := s.search.FindIDs(ctx, words)
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return []domain.Movie{}, nil
	}
	return s.repository.ListByIDs(ctx, ids)
}

var searchWordPattern = regexp.MustCompile(`[\p{L}\p{N}]+`)

func searchWords(text string) []string {
	return searchWordPattern.FindAllString(strings.ToLower(text), -1)
}

func validateRange(from, to int) error {
	if from <= 0 {
		return fmt.Errorf("%w: from must be greater than zero", domain.ErrInvalidRange)
	}
	if to <= 0 {
		return fmt.Errorf("%w: to must be greater than zero", domain.ErrInvalidRange)
	}
	if from > to {
		return fmt.Errorf("%w: from must not be greater than to", domain.ErrInvalidRange)
	}
	return nil
}

func (s *Service) GetLastMovie(ctx context.Context) (domain.Movie, error) {
	return s.repository.GetLast(ctx)
}
