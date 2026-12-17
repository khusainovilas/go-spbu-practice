package usecase

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"

	"github.com/khusainovilas/go-spbu-practice/internal/domain"
)

const (
	defaultWorkers   = 32
	LastMovieProbeID = 99999
)

type MovieSource interface {
	GetMovie(ctx context.Context, id int) (domain.Movie, error)
}

type MoviePublisher interface {
	PublishMovie(ctx context.Context, movie domain.Movie) error
}

type Downloader struct {
	source    MovieSource
	publisher MoviePublisher
	workers   int
}

func NewDownloader(source MovieSource, publisher MoviePublisher) *Downloader {
	return &Downloader{source: source, publisher: publisher, workers: defaultWorkers}
}

// DownloadAfter loads movies with ids in [lastID+1; last available] and publishes them.
func (d *Downloader) DownloadAfter(ctx context.Context, lastID int) error {
	if lastID < 0 {
		return fmt.Errorf("invalid last id %d", lastID)
	}

	last, err := d.findLastMovie(ctx)
	if errors.Is(err, domain.ErrNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("find last movie: %w", err)
	}
	if last.ID <= lastID {
		return nil
	}

	ids := make([]int, 0, last.ID-lastID)
	for id := lastID + 1; id <= last.ID; id++ {
		ids = append(ids, id)
	}

	result, err := d.fetchMovies(ctx, ids)
	if err != nil {
		return err
	}

	for _, failed := range result.Failed {
		if !errors.Is(failed.Err, domain.ErrNotFound) {
			return failed.Err
		}
	}

	for _, movie := range result.Movies {
		if err := d.publisher.PublishMovie(ctx, movie); err != nil {
			return err
		}
	}
	return nil
}

// fetchMovies loads the given movie ids from the stand using a small worker pool.
func (d *Downloader) fetchMovies(ctx context.Context, ids []int) (domain.LoadResult, error) {
	var result domain.LoadResult

	type jobResult struct {
		id    int
		movie domain.Movie
		err   error
	}

	jobs := make(chan int)
	results := make(chan jobResult)

	var wg sync.WaitGroup
	for i := 0; i < d.workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for id := range jobs {
				item, err := d.source.GetMovie(ctx, id)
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

// findLastMovie finds the last movie on the stand using the consecutive ids rule.
func (d *Downloader) findLastMovie(ctx context.Context) (domain.Movie, error) {
	last, err := d.source.GetMovie(ctx, LastMovieProbeID)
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
		item, err := d.source.GetMovie(ctx, mid)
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
