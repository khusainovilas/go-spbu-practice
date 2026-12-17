package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/khusainovilas/go-spbu-practice/internal/domain"
)

type recordingObserver struct {
	loaded    []domain.Movie
	loadErrs  []int
	syncCalls int
	syncErr   error
	catalogs  [][]domain.Movie
}

func (o *recordingObserver) ObserveMovieLoaded(_ context.Context, movie domain.Movie) {
	o.loaded = append(o.loaded, movie)
}

func (o *recordingObserver) ObserveMovieLoadError(_ context.Context, id int, _ error) {
	o.loadErrs = append(o.loadErrs, id)
}

func (o *recordingObserver) ObserveCatalogSync(_ context.Context, _ time.Duration, err error) {
	o.syncCalls++
	o.syncErr = err
}

func (o *recordingObserver) ObserveCatalog(_ context.Context, movies []domain.Movie) {
	o.catalogs = append(o.catalogs, movies)
}

func TestServiceObserver(t *testing.T) {
	provider := providerFunc(func(_ context.Context, id int) (domain.Movie, error) {
		if id >= 1 && id <= 3 {
			return domain.Movie{ID: id, Title: "Movie", Director: "Director"}, nil
		}
		return domain.Movie{}, domain.ErrNotFound
	})

	t.Run("sync reports loaded movies", func(t *testing.T) {
		observer := &recordingObserver{}
		repo := &fakeRepository{
			listIDs:               func(context.Context) ([]int, error) { return []int{}, nil },
			listIDsMissingDetails: func(context.Context) ([]int, error) { return nil, nil },
			upsert:                func(context.Context, domain.Movie) error { return nil },
		}
		service := NewService(provider, repo, nil, observer)
		if err := service.Sync(context.Background()); err != nil {
			t.Fatal(err)
		}
		if len(observer.loaded) != 3 || observer.syncCalls != 1 || observer.syncErr != nil {
			t.Fatalf("unexpected observer state: %+v", observer)
		}
	})

	t.Run("sync error is observed", func(t *testing.T) {
		want := errors.New("list ids failed")
		observer := &recordingObserver{}
		repo := &fakeRepository{listIDs: func(context.Context) ([]int, error) { return nil, want }}
		service := NewService(provider, repo, nil, observer)
		if err := service.Sync(context.Background()); !errors.Is(err, want) {
			t.Fatalf("expected %v, got %v", want, err)
		}
		if observer.syncCalls != 1 || !errors.Is(observer.syncErr, want) {
			t.Fatalf("unexpected observer state: %+v", observer)
		}
	})

	t.Run("upsert error is observed", func(t *testing.T) {
		want := errors.New("upsert failed")
		observer := &recordingObserver{}
		repo := &fakeRepository{
			listIDs:               func(context.Context) ([]int, error) { return []int{}, nil },
			listIDsMissingDetails: func(context.Context) ([]int, error) { return nil, nil },
			upsert:                func(context.Context, domain.Movie) error { return want },
		}
		service := NewService(provider, repo, nil, observer)
		if err := service.Sync(context.Background()); !errors.Is(err, want) {
			t.Fatalf("expected %v, got %v", want, err)
		}
		if len(observer.loadErrs) != 1 || observer.loadErrs[0] != 1 {
			t.Fatalf("unexpected load errors: %v", observer.loadErrs)
		}
	})

	t.Run("index rebuild reports catalog", func(t *testing.T) {
		observer := &recordingObserver{}
		repo := &fakeRepository{
			listIDs:   func(context.Context) ([]int, error) { return []int{1}, nil },
			listByIDs: func(context.Context, []int) ([]domain.Movie, error) { return []domain.Movie{{ID: 1, Year: 1972}}, nil },
		}
		search := &fakeSearchStore{replaceIndex: func(context.Context, map[string][]int) error { return nil }}
		service := NewService(nil, repo, search, observer)
		if err := service.RebuildSearchIndex(context.Background()); err != nil {
			t.Fatal(err)
		}
		if len(observer.catalogs) != 1 || len(observer.catalogs[0]) != 1 {
			t.Fatalf("unexpected catalogs: %+v", observer.catalogs)
		}
	})
}
