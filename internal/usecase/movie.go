package usecase

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/khusainovilas/go-spbu-practice/internal/domain"
)

const (
	defaultWorkers   = 32
	LastMovieProbeID = 99999
)

type MovieProvider interface {
	GetMovie(ctx context.Context, id int) (domain.Movie, error)
}

type MovieRepository interface {
	GetLast(ctx context.Context) (domain.Movie, error)
	ListRange(ctx context.Context, from, to int) ([]domain.Movie, error)
	ListByIDs(ctx context.Context, ids []int) ([]domain.Movie, error)
	ListIDs(ctx context.Context) ([]int, error)
	ListIDsMissingDetails(ctx context.Context) ([]int, error)
	Upsert(ctx context.Context, movie domain.Movie) error
}

type SearchStore interface {
	ReplaceIndex(ctx context.Context, index map[string][]int) error
	FindIDs(ctx context.Context, words []string) ([]int, error)
}

type Observer interface {
	ObserveMovieLoaded(ctx context.Context, movie domain.Movie)
	ObserveMovieLoadError(ctx context.Context, id int, err error)
	ObserveCatalogSync(ctx context.Context, duration time.Duration, err error)
	ObserveCatalog(ctx context.Context, movies []domain.Movie)
}

type MovieUseCase interface {
	LoadMovies(ctx context.Context, from, to int) (domain.LoadResult, error)
	GetLastMovie(ctx context.Context) (domain.Movie, error)
	Search(ctx context.Context, query string) ([]domain.Movie, error)
}

type Service struct {
	provider   MovieProvider
	repository MovieRepository
	search     SearchStore
	observer   Observer
	workers    int
}

func NewService(provider MovieProvider, repository MovieRepository, search SearchStore, observers ...Observer) *Service {
	var observer Observer
	if len(observers) > 0 {
		observer = observers[0]
	}
	return &Service{provider: provider, repository: repository, search: search, observer: observer, workers: defaultWorkers}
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

// Sync loads missing movies and refreshes existing movies without optional details.
func (s *Service) Sync(ctx context.Context) (err error) {
	start := time.Now()
	defer func() {
		if s.observer != nil {
			s.observer.ObserveCatalogSync(ctx, time.Since(start), err)
		}
	}()

	last, err := s.findLastMovie(ctx)
	if errors.Is(err, domain.ErrNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("find last movie: %w", err)
	}

	existingIDs, err := s.repository.ListIDs(ctx)
	if err != nil {
		return err
	}
	existing := make(map[int]struct{}, len(existingIDs))
	for _, id := range existingIDs {
		existing[id] = struct{}{}
	}

	missingIDs := make([]int, 0)
	for id := 1; id <= last.ID; id++ {
		if _, ok := existing[id]; !ok {
			missingIDs = append(missingIDs, id)
		}
	}

	refreshIDs, err := s.repository.ListIDsMissingDetails(ctx)
	if err != nil {
		return err
	}

	ids := make([]int, 0, len(missingIDs)+len(refreshIDs))
	seen := make(map[int]struct{}, len(missingIDs)+len(refreshIDs))
	for _, id := range missingIDs {
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	for _, id := range refreshIDs {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil
	}
	sort.Ints(ids)

	result, err := s.fetchMovies(ctx, ids)
	if err != nil {
		return err
	}

	var firstErr error
	for _, failed := range result.Failed {
		if errors.Is(failed.Err, domain.ErrNotFound) {
			continue
		}
		if s.observer != nil {
			s.observer.ObserveMovieLoadError(ctx, failed.ID, failed.Err)
		}
		if firstErr == nil {
			firstErr = failed.Err
		}
	}
	if firstErr != nil {
		return firstErr
	}

	for _, movie := range result.Movies {
		if err := s.repository.Upsert(ctx, movie); err != nil {
			if s.observer != nil {
				s.observer.ObserveMovieLoadError(ctx, movie.ID, err)
			}
			return err
		}
		if s.observer != nil {
			s.observer.ObserveMovieLoaded(ctx, movie)
		}
	}
	return nil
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
	if s.observer != nil {
		s.observer.ObserveCatalog(ctx, movies)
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

// fetchMovies loads the given movie ids from the stand using a small worker pool.
func (s *Service) fetchMovies(ctx context.Context, ids []int) (domain.LoadResult, error) {
	var result domain.LoadResult

	type jobResult struct {
		id    int
		movie domain.Movie
		err   error
	}

	jobs := make(chan int)
	results := make(chan jobResult)

	var wg sync.WaitGroup
	for i := 0; i < s.workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for id := range jobs {
				item, err := s.provider.GetMovie(ctx, id)
				select {
				case results <- jobResult{id: id, movie: item, err: err}:
				case <-ctx.Done():
					return
				}
			}
		}()
	}

	go func() {
		defer close(jobs)
		for _, id := range ids {
			select {
			case jobs <- id:
			case <-ctx.Done():
				return
			}
		}
	}()

	go func() {
		wg.Wait()
		close(results)
	}()

	for item := range results {
		if item.err != nil {
			result.Failed = append(result.Failed, domain.FailedMovie{ID: item.id, Err: item.err})
			continue
		}
		result.Movies = append(result.Movies, item.movie)
	}

	sort.Slice(result.Movies, func(i, j int) bool {
		return result.Movies[i].ID < result.Movies[j].ID
	})
	sort.Slice(result.Failed, func(i, j int) bool {
		return result.Failed[i].ID < result.Failed[j].ID
	})

	if err := ctx.Err(); err != nil {
		return result, err
	}
	return result, nil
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

// findLastMovie finds the last movie on the stand using the consecutive ids rule.
func (s *Service) findLastMovie(ctx context.Context) (domain.Movie, error) {
	last, err := s.provider.GetMovie(ctx, LastMovieProbeID)
	if err == nil {
		return last, nil
	}
	if !errors.Is(err, domain.ErrNotFound) {
		return domain.Movie{}, err
	}

	lo, hi := 1, LastMovieProbeID-1
	var found domain.Movie
	foundAny := false

	for lo <= hi {
		if err := ctx.Err(); err != nil {
			return domain.Movie{}, err
		}

		mid := (lo + hi) / 2
		item, err := s.provider.GetMovie(ctx, mid)
		switch {
		case err == nil:
			found = item
			foundAny = true
			lo = mid + 1
		case errors.Is(err, domain.ErrNotFound):
			hi = mid - 1
		default:
			return domain.Movie{}, err
		}
	}

	if !foundAny {
		return domain.Movie{}, fmt.Errorf("%w: the stand has no movies", domain.ErrNotFound)
	}
	return found, nil
}
