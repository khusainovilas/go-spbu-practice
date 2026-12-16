package usecase

import (
	"context"
	"errors"
	"reflect"
	"sort"
	"sync"
	"testing"

	"github.com/khusainovilas/go-spbu-practice/internal/domain"
)

type providerFunc func(context.Context, int) (domain.Movie, error)

func (f providerFunc) GetMovie(ctx context.Context, id int) (domain.Movie, error) {
	return f(ctx, id)
}

type fakeRepository struct {
	getLast               func(context.Context) (domain.Movie, error)
	listRange             func(context.Context, int, int) ([]domain.Movie, error)
	listByIDs             func(context.Context, []int) ([]domain.Movie, error)
	listIDs               func(context.Context) ([]int, error)
	listIDsMissingDetails func(context.Context) ([]int, error)
	upsert                func(context.Context, domain.Movie) error
}

func (f *fakeRepository) GetLast(ctx context.Context) (domain.Movie, error) {
	if f.getLast == nil {
		return domain.Movie{}, errors.New("unexpected GetLast")
	}
	return f.getLast(ctx)
}

func (f *fakeRepository) ListRange(ctx context.Context, from, to int) ([]domain.Movie, error) {
	if f.listRange == nil {
		return nil, errors.New("unexpected ListRange")
	}
	return f.listRange(ctx, from, to)
}

func (f *fakeRepository) ListByIDs(ctx context.Context, ids []int) ([]domain.Movie, error) {
	if f.listByIDs == nil {
		return nil, errors.New("unexpected ListByIDs")
	}
	return f.listByIDs(ctx, ids)
}

func (f *fakeRepository) ListIDs(ctx context.Context) ([]int, error) {
	if f.listIDs == nil {
		return nil, errors.New("unexpected ListIDs")
	}
	return f.listIDs(ctx)
}

func (f *fakeRepository) ListIDsMissingDetails(ctx context.Context) ([]int, error) {
	if f.listIDsMissingDetails == nil {
		return nil, errors.New("unexpected ListIDsMissingDetails")
	}
	return f.listIDsMissingDetails(ctx)
}

func (f *fakeRepository) Upsert(ctx context.Context, movie domain.Movie) error {
	if f.upsert == nil {
		return errors.New("unexpected Upsert")
	}
	return f.upsert(ctx, movie)
}

type fakeSearchStore struct {
	replaceIndex func(context.Context, map[string][]int) error
	findIDs      func(context.Context, []string) ([]int, error)
}

func (f *fakeSearchStore) ReplaceIndex(ctx context.Context, index map[string][]int) error {
	if f.replaceIndex == nil {
		return errors.New("unexpected ReplaceIndex")
	}
	return f.replaceIndex(ctx, index)
}

func (f *fakeSearchStore) FindIDs(ctx context.Context, words []string) ([]int, error) {
	if f.findIDs == nil {
		return nil, errors.New("unexpected FindIDs")
	}
	return f.findIDs(ctx, words)
}

func newTestService(provider MovieProvider, repository MovieRepository, search SearchStore) *Service {
	return NewService(provider, repository, search)
}

func TestValidateRange(t *testing.T) {
	tests := []struct {
		name    string
		from    int
		to      int
		wantErr bool
	}{
		{name: "valid", from: 1, to: 3},
		{name: "zero from", from: 0, to: 3, wantErr: true},
		{name: "zero to", from: 1, to: 0, wantErr: true},
		{name: "reversed", from: 3, to: 1, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateRange(tt.from, tt.to)
			if tt.wantErr && !errors.Is(err, domain.ErrInvalidRange) {
				t.Fatalf("expected ErrInvalidRange, got %v", err)
			}
			if !tt.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestLoadMovies(t *testing.T) {
	t.Run("returns found and missing movies", func(t *testing.T) {
		repo := &fakeRepository{listRange: func(_ context.Context, from, to int) ([]domain.Movie, error) {
			if from != 1 || to != 3 {
				t.Fatalf("unexpected range %d..%d", from, to)
			}
			return []domain.Movie{{ID: 1, Title: "Solaris"}, {ID: 3, Title: "Third"}}, nil
		}}
		service := newTestService(nil, repo, nil)

		result, err := service.LoadMovies(context.Background(), 1, 3)
		if err != nil {
			t.Fatal(err)
		}
		if len(result.Movies) != 2 || result.Movies[0].ID != 1 || result.Movies[1].ID != 3 {
			t.Fatalf("unexpected movies: %+v", result.Movies)
		}
		if len(result.Failed) != 1 || result.Failed[0].ID != 2 || !errors.Is(result.Failed[0].Err, domain.ErrNotFound) {
			t.Fatalf("unexpected failed: %+v", result.Failed)
		}
	})

	t.Run("invalid range", func(t *testing.T) {
		service := newTestService(nil, &fakeRepository{}, nil)
		if _, err := service.LoadMovies(context.Background(), 2, 1); !errors.Is(err, domain.ErrInvalidRange) {
			t.Fatalf("expected invalid range, got %v", err)
		}
	})

	t.Run("repository error", func(t *testing.T) {
		want := errors.New("db error")
		repo := &fakeRepository{listRange: func(context.Context, int, int) ([]domain.Movie, error) {
			return nil, want
		}}
		service := newTestService(nil, repo, nil)
		if _, err := service.LoadMovies(context.Background(), 1, 3); !errors.Is(err, want) {
			t.Fatalf("expected %v, got %v", want, err)
		}
	})
}

func TestGetLastMovie(t *testing.T) {
	want := domain.Movie{ID: 3, Title: "The Grand Budapest Hotel"}
	service := newTestService(nil, &fakeRepository{getLast: func(context.Context) (domain.Movie, error) {
		return want, nil
	}}, nil)
	got, err := service.GetLastMovie(context.Background())
	if err != nil || got.ID != want.ID {
		t.Fatalf("got %+v, err %v", got, err)
	}

	wantErr := errors.New("last failed")
	service = newTestService(nil, &fakeRepository{getLast: func(context.Context) (domain.Movie, error) {
		return domain.Movie{}, wantErr
	}}, nil)
	if _, err := service.GetLastMovie(context.Background()); !errors.Is(err, wantErr) {
		t.Fatalf("expected %v, got %v", wantErr, err)
	}
}

func TestFindLastMovie(t *testing.T) {
	t.Run("probe returns last movie", func(t *testing.T) {
		provider := providerFunc(func(_ context.Context, id int) (domain.Movie, error) {
			if id == LastMovieProbeID {
				return domain.Movie{ID: LastMovieProbeID}, nil
			}
			return domain.Movie{}, domain.ErrNotFound
		})
		got, err := newTestService(provider, nil, nil).findLastMovie(context.Background())
		if err != nil || got.ID != LastMovieProbeID {
			t.Fatalf("got %+v, err %v", got, err)
		}
	})

	t.Run("probe error", func(t *testing.T) {
		provider := providerFunc(func(context.Context, int) (domain.Movie, error) {
			return domain.Movie{}, domain.ErrUpstream
		})
		if _, err := newTestService(provider, nil, nil).findLastMovie(context.Background()); !errors.Is(err, domain.ErrUpstream) {
			t.Fatalf("expected upstream error, got %v", err)
		}
	})

	t.Run("binary search finds last", func(t *testing.T) {
		provider := providerFunc(func(_ context.Context, id int) (domain.Movie, error) {
			if id >= 1 && id <= 3 {
				return domain.Movie{ID: id}, nil
			}
			return domain.Movie{}, domain.ErrNotFound
		})
		got, err := newTestService(provider, nil, nil).findLastMovie(context.Background())
		if err != nil || got.ID != 3 {
			t.Fatalf("got %+v, err %v", got, err)
		}
	})

	t.Run("stand has no movies", func(t *testing.T) {
		provider := providerFunc(func(context.Context, int) (domain.Movie, error) {
			return domain.Movie{}, domain.ErrNotFound
		})
		if _, err := newTestService(provider, nil, nil).findLastMovie(context.Background()); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("expected not found, got %v", err)
		}
	})

	t.Run("binary search error", func(t *testing.T) {
		provider := providerFunc(func(_ context.Context, id int) (domain.Movie, error) {
			if id == LastMovieProbeID {
				return domain.Movie{}, domain.ErrNotFound
			}
			return domain.Movie{}, domain.ErrUpstream
		})
		if _, err := newTestService(provider, nil, nil).findLastMovie(context.Background()); !errors.Is(err, domain.ErrUpstream) {
			t.Fatalf("expected upstream error, got %v", err)
		}
	})

	t.Run("canceled context", func(t *testing.T) {
		provider := providerFunc(func(context.Context, int) (domain.Movie, error) {
			return domain.Movie{}, domain.ErrNotFound
		})
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, err := newTestService(provider, nil, nil).findLastMovie(ctx); !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context canceled, got %v", err)
		}
	})
}

func TestSync(t *testing.T) {
	provider := providerFunc(func(_ context.Context, id int) (domain.Movie, error) {
		if id >= 1 && id <= 3 {
			return domain.Movie{ID: id, Title: "Movie", Director: "Director"}, nil
		}
		return domain.Movie{}, domain.ErrNotFound
	})

	t.Run("upserts every movie", func(t *testing.T) {
		var mu sync.Mutex
		upserted := make([]int, 0)
		repo := &fakeRepository{
			listIDs:               func(context.Context) ([]int, error) { return []int{}, nil },
			listIDsMissingDetails: func(context.Context) ([]int, error) { return nil, nil },
			upsert: func(_ context.Context, movie domain.Movie) error {
				mu.Lock()
				defer mu.Unlock()
				upserted = append(upserted, movie.ID)
				return nil
			},
		}
		if err := newTestService(provider, repo, nil).Sync(context.Background()); err != nil {
			t.Fatal(err)
		}
		sort.Ints(upserted)
		if !reflect.DeepEqual(upserted, []int{1, 2, 3}) {
			t.Fatalf("unexpected upserted ids: %v", upserted)
		}
	})

	t.Run("skips not found movie", func(t *testing.T) {
		withHole := providerFunc(func(_ context.Context, id int) (domain.Movie, error) {
			if id == 2 {
				return domain.Movie{}, domain.ErrNotFound
			}
			if id >= 1 && id <= 3 {
				return domain.Movie{ID: id}, nil
			}
			return domain.Movie{}, domain.ErrNotFound
		})
		upserted := make([]int, 0)
		repo := &fakeRepository{
			listIDs:               func(context.Context) ([]int, error) { return []int{}, nil },
			listIDsMissingDetails: func(context.Context) ([]int, error) { return nil, nil },
			upsert: func(_ context.Context, movie domain.Movie) error {
				upserted = append(upserted, movie.ID)
				return nil
			},
		}
		if err := newTestService(withHole, repo, nil).Sync(context.Background()); err != nil {
			t.Fatal(err)
		}
		sort.Ints(upserted)
		if !reflect.DeepEqual(upserted, []int{1, 3}) {
			t.Fatalf("unexpected upserted ids: %v", upserted)
		}
	})

	t.Run("non not found error stops sync", func(t *testing.T) {
		broken := providerFunc(func(_ context.Context, id int) (domain.Movie, error) {
			if id == 2 {
				return domain.Movie{}, domain.ErrUpstream
			}
			if id >= 1 && id <= 3 {
				return domain.Movie{ID: id}, nil
			}
			return domain.Movie{}, domain.ErrNotFound
		})
		repo := &fakeRepository{
			listIDs:               func(context.Context) ([]int, error) { return []int{}, nil },
			listIDsMissingDetails: func(context.Context) ([]int, error) { return nil, nil },
			upsert:                func(context.Context, domain.Movie) error { return nil },
		}
		if err := newTestService(broken, repo, nil).Sync(context.Background()); !errors.Is(err, domain.ErrUpstream) {
			t.Fatalf("expected upstream error, got %v", err)
		}
	})

	t.Run("find last error", func(t *testing.T) {
		broken := providerFunc(func(context.Context, int) (domain.Movie, error) {
			return domain.Movie{}, domain.ErrUpstream
		})
		if err := newTestService(broken, &fakeRepository{}, nil).Sync(context.Background()); !errors.Is(err, domain.ErrUpstream) {
			t.Fatalf("expected upstream error, got %v", err)
		}
	})

	t.Run("no movies on stand", func(t *testing.T) {
		empty := providerFunc(func(context.Context, int) (domain.Movie, error) {
			return domain.Movie{}, domain.ErrNotFound
		})
		if err := newTestService(empty, &fakeRepository{}, nil).Sync(context.Background()); err != nil {
			t.Fatalf("expected nil, got %v", err)
		}
	})

	t.Run("refreshes existing movies with missing details", func(t *testing.T) {
		upserted := make([]int, 0)
		repo := &fakeRepository{
			listIDs:               func(context.Context) ([]int, error) { return []int{1, 2, 3}, nil },
			listIDsMissingDetails: func(context.Context) ([]int, error) { return []int{2}, nil },
			upsert: func(_ context.Context, movie domain.Movie) error {
				upserted = append(upserted, movie.ID)
				return nil
			},
		}
		if err := newTestService(provider, repo, nil).Sync(context.Background()); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(upserted, []int{2}) {
			t.Fatalf("unexpected upserted ids: %v", upserted)
		}
	})

	t.Run("list ids error", func(t *testing.T) {
		want := errors.New("list ids failed")
		repo := &fakeRepository{listIDs: func(context.Context) ([]int, error) { return nil, want }}
		if err := newTestService(provider, repo, nil).Sync(context.Background()); !errors.Is(err, want) {
			t.Fatalf("expected %v, got %v", want, err)
		}
	})

	t.Run("list missing details error", func(t *testing.T) {
		want := errors.New("missing details failed")
		repo := &fakeRepository{
			listIDs:               func(context.Context) ([]int, error) { return []int{}, nil },
			listIDsMissingDetails: func(context.Context) ([]int, error) { return nil, want },
		}
		if err := newTestService(provider, repo, nil).Sync(context.Background()); !errors.Is(err, want) {
			t.Fatalf("expected %v, got %v", want, err)
		}
	})

	t.Run("upsert error", func(t *testing.T) {
		want := errors.New("upsert failed")
		repo := &fakeRepository{
			listIDs:               func(context.Context) ([]int, error) { return []int{}, nil },
			listIDsMissingDetails: func(context.Context) ([]int, error) { return nil, nil },
			upsert:                func(context.Context, domain.Movie) error { return want },
		}
		if err := newTestService(provider, repo, nil).Sync(context.Background()); !errors.Is(err, want) {
			t.Fatalf("expected %v, got %v", want, err)
		}
	})
}

func TestFetchMovies(t *testing.T) {
	t.Run("collects movies and errors", func(t *testing.T) {
		provider := providerFunc(func(_ context.Context, id int) (domain.Movie, error) {
			if id == 2 {
				return domain.Movie{}, errors.New("boom")
			}
			return domain.Movie{ID: id}, nil
		})
		result, err := newTestService(provider, nil, nil).fetchMovies(context.Background(), []int{3, 1, 2})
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
		provider := providerFunc(func(ctx context.Context, _ int) (domain.Movie, error) {
			return domain.Movie{}, ctx.Err()
		})
		if _, err := newTestService(provider, nil, nil).fetchMovies(ctx, []int{1}); !errors.Is(err, context.Canceled) {
			t.Fatalf("expected canceled, got %v", err)
		}
	})
}

func TestRebuildSearchIndex(t *testing.T) {
	repo := &fakeRepository{
		listIDs: func(context.Context) ([]int, error) { return []int{1}, nil },
		listByIDs: func(_ context.Context, ids []int) ([]domain.Movie, error) {
			if !reflect.DeepEqual(ids, []int{1}) {
				t.Fatalf("unexpected ids: %v", ids)
			}
			return []domain.Movie{{ID: 1, Title: "Solaris", Director: "Andrei Tarkovsky"}}, nil
		},
	}
	var gotIndex map[string][]int
	search := &fakeSearchStore{replaceIndex: func(_ context.Context, index map[string][]int) error {
		gotIndex = index
		return nil
	}}
	if err := newTestService(nil, repo, search).RebuildSearchIndex(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, word := range []string{"solaris", "andrei", "tarkovsky"} {
		if !reflect.DeepEqual(gotIndex[word], []int{1}) {
			t.Fatalf("word %q: got %v", word, gotIndex[word])
		}
	}

	t.Run("list ids error", func(t *testing.T) {
		want := errors.New("ids error")
		repo := &fakeRepository{listIDs: func(context.Context) ([]int, error) { return nil, want }}
		if err := newTestService(nil, repo, nil).RebuildSearchIndex(context.Background()); !errors.Is(err, want) {
			t.Fatalf("expected %v, got %v", want, err)
		}
	})

	t.Run("list movies error", func(t *testing.T) {
		want := errors.New("movies error")
		repo := &fakeRepository{
			listIDs:   func(context.Context) ([]int, error) { return []int{1}, nil },
			listByIDs: func(context.Context, []int) ([]domain.Movie, error) { return nil, want },
		}
		if err := newTestService(nil, repo, nil).RebuildSearchIndex(context.Background()); !errors.Is(err, want) {
			t.Fatalf("expected %v, got %v", want, err)
		}
	})

	t.Run("replace error", func(t *testing.T) {
		want := errors.New("replace error")
		repo := &fakeRepository{
			listIDs:   func(context.Context) ([]int, error) { return []int{}, nil },
			listByIDs: func(context.Context, []int) ([]domain.Movie, error) { return []domain.Movie{}, nil },
		}
		search := &fakeSearchStore{replaceIndex: func(context.Context, map[string][]int) error { return want }}
		if err := newTestService(nil, repo, search).RebuildSearchIndex(context.Background()); !errors.Is(err, want) {
			t.Fatalf("expected %v, got %v", want, err)
		}
	})
}

func TestSearch(t *testing.T) {
	t.Run("returns movies by ids", func(t *testing.T) {
		var gotWords []string
		search := &fakeSearchStore{findIDs: func(_ context.Context, words []string) ([]int, error) {
			gotWords = words
			return []int{1}, nil
		}}
		repo := &fakeRepository{listByIDs: func(_ context.Context, ids []int) ([]domain.Movie, error) {
			if !reflect.DeepEqual(ids, []int{1}) {
				t.Fatalf("unexpected ids: %v", ids)
			}
			return []domain.Movie{{ID: 1, Title: "Solaris"}}, nil
		}}
		movies, err := newTestService(nil, repo, search).Search(context.Background(), "Solaris")
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(gotWords, []string{"solaris"}) || len(movies) != 1 {
			t.Fatalf("got words %v, movies %+v", gotWords, movies)
		}
	})

	t.Run("empty query", func(t *testing.T) {
		movies, err := newTestService(nil, &fakeRepository{}, &fakeSearchStore{}).Search(context.Background(), "   ")
		if err != nil || len(movies) != 0 {
			t.Fatalf("got movies %+v, err %v", movies, err)
		}
	})

	t.Run("no ids", func(t *testing.T) {
		search := &fakeSearchStore{findIDs: func(context.Context, []string) ([]int, error) { return nil, nil }}
		movies, err := newTestService(nil, &fakeRepository{}, search).Search(context.Background(), "unknown")
		if err != nil || len(movies) != 0 {
			t.Fatalf("got movies %+v, err %v", movies, err)
		}
	})

	t.Run("find ids error", func(t *testing.T) {
		want := errors.New("redis error")
		search := &fakeSearchStore{findIDs: func(context.Context, []string) ([]int, error) { return nil, want }}
		if _, err := newTestService(nil, &fakeRepository{}, search).Search(context.Background(), "solaris"); !errors.Is(err, want) {
			t.Fatalf("expected %v, got %v", want, err)
		}
	})

	t.Run("repository error", func(t *testing.T) {
		want := errors.New("db error")
		search := &fakeSearchStore{findIDs: func(context.Context, []string) ([]int, error) { return []int{1}, nil }}
		repo := &fakeRepository{listByIDs: func(context.Context, []int) ([]domain.Movie, error) { return nil, want }}
		if _, err := newTestService(nil, repo, search).Search(context.Background(), "solaris"); !errors.Is(err, want) {
			t.Fatalf("expected %v, got %v", want, err)
		}
	})
}

func TestSearchWords(t *testing.T) {
	got := searchWords("Solaris-1972, «Андрей»!")
	want := []string{"solaris", "1972", "андрей"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
