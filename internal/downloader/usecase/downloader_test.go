package usecase

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"

	"github.com/khusainovilas/go-spbu-practice/internal/domain"
)

type sourceFunc func(context.Context, int) (domain.Movie, error)

func (f sourceFunc) GetMovie(ctx context.Context, id int) (domain.Movie, error) {
	return f(ctx, id)
}

type fakePublisher struct {
	mu     sync.Mutex
	movies []int
	err    error
}

func (f *fakePublisher) PublishMovie(_ context.Context, movie domain.Movie) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.movies = append(f.movies, movie.ID)
	return f.err
}

func testDownloader(source MovieSource, publisher MoviePublisher) *Downloader {
	return NewDownloader(source, publisher)
}

func TestDownloadAfter(t *testing.T) {
	source := sourceFunc(func(_ context.Context, id int) (domain.Movie, error) {
		if id >= 1 && id <= 3 {
			return domain.Movie{ID: id, Title: "Movie"}, nil
		}
		return domain.Movie{}, domain.ErrNotFound
	})

	t.Run("downloads all movies after zero", func(t *testing.T) {
		publisher := &fakePublisher{}
		if err := testDownloader(source, publisher).DownloadAfter(context.Background(), 0); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(publisher.movies, []int{1, 2, 3}) {
			t.Fatalf("unexpected published movies: %v", publisher.movies)
		}
	})

	t.Run("downloads only newer movies", func(t *testing.T) {
		publisher := &fakePublisher{}
		if err := testDownloader(source, publisher).DownloadAfter(context.Background(), 2); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(publisher.movies, []int{3}) {
			t.Fatalf("unexpected published movies: %v", publisher.movies)
		}
	})

	t.Run("nothing to download", func(t *testing.T) {
		publisher := &fakePublisher{}
		if err := testDownloader(source, publisher).DownloadAfter(context.Background(), 3); err != nil {
			t.Fatal(err)
		}
		if len(publisher.movies) != 0 {
			t.Fatalf("unexpected published movies: %v", publisher.movies)
		}
	})

	t.Run("skips not found movie", func(t *testing.T) {
		withHole := sourceFunc(func(_ context.Context, id int) (domain.Movie, error) {
			if id == 2 {
				return domain.Movie{}, domain.ErrNotFound
			}
			if id >= 1 && id <= 3 {
				return domain.Movie{ID: id}, nil
			}
			return domain.Movie{}, domain.ErrNotFound
		})
		publisher := &fakePublisher{}
		if err := testDownloader(withHole, publisher).DownloadAfter(context.Background(), 0); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(publisher.movies, []int{1, 3}) {
			t.Fatalf("unexpected published movies: %v", publisher.movies)
		}
	})

	t.Run("invalid last id", func(t *testing.T) {
		if err := testDownloader(source, &fakePublisher{}).DownloadAfter(context.Background(), -1); err == nil {
			t.Fatal("expected invalid last id error")
		}
	})

	t.Run("find last error", func(t *testing.T) {
		broken := sourceFunc(func(context.Context, int) (domain.Movie, error) {
			return domain.Movie{}, domain.ErrUpstream
		})
		if err := testDownloader(broken, &fakePublisher{}).DownloadAfter(context.Background(), 0); !errors.Is(err, domain.ErrUpstream) {
			t.Fatalf("expected upstream error, got %v", err)
		}
	})

	t.Run("no movies on stand", func(t *testing.T) {
		empty := sourceFunc(func(context.Context, int) (domain.Movie, error) {
			return domain.Movie{}, domain.ErrNotFound
		})
		publisher := &fakePublisher{}
		if err := testDownloader(empty, publisher).DownloadAfter(context.Background(), 0); err != nil {
			t.Fatalf("expected nil, got %v", err)
		}
		if len(publisher.movies) != 0 {
			t.Fatalf("unexpected published movies: %v", publisher.movies)
		}
	})

	t.Run("fetch error stops publishing", func(t *testing.T) {
		broken := sourceFunc(func(_ context.Context, id int) (domain.Movie, error) {
			if id == 2 {
				return domain.Movie{}, domain.ErrUpstream
			}
			if id >= 1 && id <= 3 {
				return domain.Movie{ID: id}, nil
			}
			return domain.Movie{}, domain.ErrNotFound
		})
		publisher := &fakePublisher{}
		if err := testDownloader(broken, publisher).DownloadAfter(context.Background(), 0); !errors.Is(err, domain.ErrUpstream) {
			t.Fatalf("expected upstream error, got %v", err)
		}
		if len(publisher.movies) != 0 {
			t.Fatalf("unexpected published movies: %v", publisher.movies)
		}
	})

	t.Run("publisher error", func(t *testing.T) {
		want := errors.New("publish failed")
		publisher := &fakePublisher{err: want}
		if err := testDownloader(source, publisher).DownloadAfter(context.Background(), 0); !errors.Is(err, want) {
			t.Fatalf("expected %v, got %v", want, err)
		}
	})
}

func TestFindLastMovie(t *testing.T) {
	t.Run("probe returns last movie", func(t *testing.T) {
		source := sourceFunc(func(_ context.Context, id int) (domain.Movie, error) {
			if id == LastMovieProbeID {
				return domain.Movie{ID: LastMovieProbeID}, nil
			}
			return domain.Movie{}, domain.ErrNotFound
		})
		got, err := testDownloader(source, nil).findLastMovie(context.Background())
		if err != nil || got.ID != LastMovieProbeID {
			t.Fatalf("got %+v, err %v", got, err)
		}
	})

	t.Run("probe error", func(t *testing.T) {
		source := sourceFunc(func(context.Context, int) (domain.Movie, error) {
			return domain.Movie{}, domain.ErrUpstream
		})
		if _, err := testDownloader(source, nil).findLastMovie(context.Background()); !errors.Is(err, domain.ErrUpstream) {
			t.Fatalf("expected upstream error, got %v", err)
		}
	})

	t.Run("binary search finds last", func(t *testing.T) {
		source := sourceFunc(func(_ context.Context, id int) (domain.Movie, error) {
			if id >= 1 && id <= 3 {
				return domain.Movie{ID: id}, nil
			}
			return domain.Movie{}, domain.ErrNotFound
		})
		got, err := testDownloader(source, nil).findLastMovie(context.Background())
		if err != nil || got.ID != 3 {
			t.Fatalf("got %+v, err %v", got, err)
		}
	})

	t.Run("stand has no movies", func(t *testing.T) {
		source := sourceFunc(func(context.Context, int) (domain.Movie, error) {
			return domain.Movie{}, domain.ErrNotFound
		})
		if _, err := testDownloader(source, nil).findLastMovie(context.Background()); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("expected not found, got %v", err)
		}
	})

	t.Run("binary search error", func(t *testing.T) {
		source := sourceFunc(func(_ context.Context, id int) (domain.Movie, error) {
			if id == LastMovieProbeID {
				return domain.Movie{}, domain.ErrNotFound
			}
			return domain.Movie{}, domain.ErrUpstream
		})
		if _, err := testDownloader(source, nil).findLastMovie(context.Background()); !errors.Is(err, domain.ErrUpstream) {
			t.Fatalf("expected upstream error, got %v", err)
		}
	})

	t.Run("canceled context", func(t *testing.T) {
		source := sourceFunc(func(context.Context, int) (domain.Movie, error) {
			return domain.Movie{}, domain.ErrNotFound
		})
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, err := testDownloader(source, nil).findLastMovie(ctx); !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context canceled, got %v", err)
		}
	})
}

func TestFetchMovies(t *testing.T) {
	t.Run("collects movies and errors", func(t *testing.T) {
		source := sourceFunc(func(_ context.Context, id int) (domain.Movie, error) {
			if id == 2 {
				return domain.Movie{}, errors.New("boom")
			}
			return domain.Movie{ID: id}, nil
		})
		result, err := testDownloader(source, nil).fetchMovies(context.Background(), []int{3, 1, 2})
		if err != nil {
			t.Fatal(err)
		}
		if len(result.Movies) != 2 || result.Movies[0].ID != 1 || result.Movies[1].ID != 3 {
			t.Fatalf("unexpected movies: %+v", result.Movies)
		}
		if len(result.Failed) != 1 || result.Failed[0].ID != 2 {
			t.Fatalf("unexpected failed: %+v", result.Failed)
		}
	})

	t.Run("canceled context", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		source := sourceFunc(func(ctx context.Context, _ int) (domain.Movie, error) {
			return domain.Movie{}, ctx.Err()
		})
		if _, err := testDownloader(source, nil).fetchMovies(ctx, []int{1}); !errors.Is(err, context.Canceled) {
			t.Fatalf("expected canceled, got %v", err)
		}
	})
}
