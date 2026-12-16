package usecase

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/khusainovilas/go-spbu-practice/internal/domain"
)

type fakeRepository struct {
	getLast   func(context.Context) (domain.Movie, error)
	listRange func(context.Context, int, int) ([]domain.Movie, error)
	listByIDs func(context.Context, []int) ([]domain.Movie, error)
	listIDs   func(context.Context) ([]int, error)
	upsert    func(context.Context, domain.Movie) error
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

func (f *fakeRepository) Upsert(ctx context.Context, movie domain.Movie) error {
	if f.upsert == nil {
		return errors.New("unexpected Upsert")
	}
	return f.upsert(ctx, movie)
}

type fakeSearchStore struct {
	replaceIndex func(context.Context, map[string][]int) error
	addMovie     func(context.Context, int, []string) error
	clearCache   func(context.Context) error
	findIDs      func(context.Context, []string) ([]int, error)
}

func (f *fakeSearchStore) ReplaceIndex(ctx context.Context, index map[string][]int) error {
	if f.replaceIndex == nil {
		return errors.New("unexpected ReplaceIndex")
	}
	return f.replaceIndex(ctx, index)
}

func (f *fakeSearchStore) AddMovie(ctx context.Context, id int, words []string) error {
	if f.addMovie == nil {
		return errors.New("unexpected AddMovie")
	}
	return f.addMovie(ctx, id, words)
}

func (f *fakeSearchStore) ClearCache(ctx context.Context) error {
	if f.clearCache == nil {
		return errors.New("unexpected ClearCache")
	}
	return f.clearCache(ctx)
}

func (f *fakeSearchStore) FindIDs(ctx context.Context, words []string) ([]int, error) {
	if f.findIDs == nil {
		return nil, errors.New("unexpected FindIDs")
	}
	return f.findIDs(ctx, words)
}

type fakeTaskPublisher struct {
	publishTask func(context.Context, int) error
}

func (f *fakeTaskPublisher) PublishTask(ctx context.Context, lastID int) error {
	if f.publishTask == nil {
		return errors.New("unexpected PublishTask")
	}
	return f.publishTask(ctx, lastID)
}

func newTestService(repository MovieRepository, search SearchStore, tasks DownloadTaskPublisher) *Service {
	return NewService(repository, search, tasks)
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
		service := newTestService(repo, nil, nil)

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
		service := newTestService(&fakeRepository{}, nil, nil)
		if _, err := service.LoadMovies(context.Background(), 2, 1); !errors.Is(err, domain.ErrInvalidRange) {
			t.Fatalf("expected invalid range, got %v", err)
		}
	})

	t.Run("repository error", func(t *testing.T) {
		want := errors.New("db error")
		repo := &fakeRepository{listRange: func(context.Context, int, int) ([]domain.Movie, error) {
			return nil, want
		}}
		service := newTestService(repo, nil, nil)
		if _, err := service.LoadMovies(context.Background(), 1, 3); !errors.Is(err, want) {
			t.Fatalf("expected %v, got %v", want, err)
		}
	})
}

func TestGetLastMovie(t *testing.T) {
	want := domain.Movie{ID: 3, Title: "The Grand Budapest Hotel"}
	service := newTestService(&fakeRepository{getLast: func(context.Context) (domain.Movie, error) {
		return want, nil
	}}, nil, nil)
	got, err := service.GetLastMovie(context.Background())
	if err != nil || got.ID != want.ID {
		t.Fatalf("got %+v, err %v", got, err)
	}

	wantErr := errors.New("last failed")
	service = newTestService(&fakeRepository{getLast: func(context.Context) (domain.Movie, error) {
		return domain.Movie{}, wantErr
	}}, nil, nil)
	if _, err := service.GetLastMovie(context.Background()); !errors.Is(err, wantErr) {
		t.Fatalf("expected %v, got %v", wantErr, err)
	}
}

func TestRequestSync(t *testing.T) {
	t.Run("empty database requests from zero", func(t *testing.T) {
		repo := &fakeRepository{getLast: func(context.Context) (domain.Movie, error) {
			return domain.Movie{}, domain.ErrNotFound
		}}
		var gotLastID int
		tasks := &fakeTaskPublisher{publishTask: func(_ context.Context, lastID int) error {
			gotLastID = lastID
			return nil
		}}
		if err := newTestService(repo, nil, tasks).RequestSync(context.Background()); err != nil {
			t.Fatal(err)
		}
		if gotLastID != 0 {
			t.Fatalf("expected last_id 0, got %d", gotLastID)
		}
	})

	t.Run("existing database requests max id", func(t *testing.T) {
		repo := &fakeRepository{getLast: func(context.Context) (domain.Movie, error) {
			return domain.Movie{ID: 7}, nil
		}}
		var gotLastID int
		tasks := &fakeTaskPublisher{publishTask: func(_ context.Context, lastID int) error {
			gotLastID = lastID
			return nil
		}}
		if err := newTestService(repo, nil, tasks).RequestSync(context.Background()); err != nil {
			t.Fatal(err)
		}
		if gotLastID != 7 {
			t.Fatalf("expected last_id 7, got %d", gotLastID)
		}
	})

	t.Run("repository error", func(t *testing.T) {
		want := errors.New("db error")
		repo := &fakeRepository{getLast: func(context.Context) (domain.Movie, error) {
			return domain.Movie{}, want
		}}
		if err := newTestService(repo, nil, &fakeTaskPublisher{}).RequestSync(context.Background()); !errors.Is(err, want) {
			t.Fatalf("expected %v, got %v", want, err)
		}
	})

	t.Run("publisher error", func(t *testing.T) {
		want := errors.New("publish error")
		repo := &fakeRepository{getLast: func(context.Context) (domain.Movie, error) {
			return domain.Movie{ID: 3}, nil
		}}
		tasks := &fakeTaskPublisher{publishTask: func(context.Context, int) error { return want }}
		if err := newTestService(repo, nil, tasks).RequestSync(context.Background()); !errors.Is(err, want) {
			t.Fatalf("expected %v, got %v", want, err)
		}
	})
}

func TestSaveDownloadedMovie(t *testing.T) {
	var calls []string
	movie := domain.Movie{ID: 7, Title: "Apollo 18", Director: "Gonzalo Lopez-Gallego"}
	repo := &fakeRepository{upsert: func(_ context.Context, got domain.Movie) error {
		calls = append(calls, "upsert")
		if got.ID != movie.ID {
			t.Fatalf("unexpected movie: %+v", got)
		}
		return nil
	}}
	search := &fakeSearchStore{
		addMovie: func(_ context.Context, id int, words []string) error {
			calls = append(calls, "index")
			if id != 7 {
				t.Fatalf("unexpected id: %d", id)
			}
			wantWords := []string{"apollo", "18", "gonzalo", "lopez", "gallego"}
			if !reflect.DeepEqual(words, wantWords) {
				t.Fatalf("got words %v, want %v", words, wantWords)
			}
			return nil
		},
		clearCache: func(context.Context) error {
			calls = append(calls, "cache")
			return nil
		},
	}
	if err := newTestService(repo, search, nil).SaveDownloadedMovie(context.Background(), movie); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(calls, []string{"upsert", "index", "cache"}) {
		t.Fatalf("unexpected call order: %v", calls)
	}

	t.Run("invalid id", func(t *testing.T) {
		if err := newTestService(&fakeRepository{}, &fakeSearchStore{}, nil).SaveDownloadedMovie(context.Background(), domain.Movie{}); err == nil {
			t.Fatal("expected invalid id error")
		}
	})

	t.Run("upsert error", func(t *testing.T) {
		want := errors.New("upsert error")
		repo := &fakeRepository{upsert: func(context.Context, domain.Movie) error { return want }}
		if err := newTestService(repo, &fakeSearchStore{}, nil).SaveDownloadedMovie(context.Background(), movie); !errors.Is(err, want) {
			t.Fatalf("expected %v, got %v", want, err)
		}
	})

	t.Run("index error", func(t *testing.T) {
		want := errors.New("index error")
		repo := &fakeRepository{upsert: func(context.Context, domain.Movie) error { return nil }}
		search := &fakeSearchStore{addMovie: func(context.Context, int, []string) error { return want }}
		if err := newTestService(repo, search, nil).SaveDownloadedMovie(context.Background(), movie); !errors.Is(err, want) {
			t.Fatalf("expected %v, got %v", want, err)
		}
	})

	t.Run("cache error", func(t *testing.T) {
		want := errors.New("cache error")
		repo := &fakeRepository{upsert: func(context.Context, domain.Movie) error { return nil }}
		search := &fakeSearchStore{
			addMovie:   func(context.Context, int, []string) error { return nil },
			clearCache: func(context.Context) error { return want },
		}
		if err := newTestService(repo, search, nil).SaveDownloadedMovie(context.Background(), movie); !errors.Is(err, want) {
			t.Fatalf("expected %v, got %v", want, err)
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
	if err := newTestService(repo, search, nil).RebuildSearchIndex(context.Background()); err != nil {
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
		if err := newTestService(repo, nil, nil).RebuildSearchIndex(context.Background()); !errors.Is(err, want) {
			t.Fatalf("expected %v, got %v", want, err)
		}
	})

	t.Run("list movies error", func(t *testing.T) {
		want := errors.New("movies error")
		repo := &fakeRepository{
			listIDs:   func(context.Context) ([]int, error) { return []int{1}, nil },
			listByIDs: func(context.Context, []int) ([]domain.Movie, error) { return nil, want },
		}
		if err := newTestService(repo, nil, nil).RebuildSearchIndex(context.Background()); !errors.Is(err, want) {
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
		if err := newTestService(repo, search, nil).RebuildSearchIndex(context.Background()); !errors.Is(err, want) {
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
		movies, err := newTestService(repo, search, nil).Search(context.Background(), "Solaris")
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(gotWords, []string{"solaris"}) || len(movies) != 1 {
			t.Fatalf("got words %v, movies %+v", gotWords, movies)
		}
	})

	t.Run("empty query", func(t *testing.T) {
		movies, err := newTestService(&fakeRepository{}, &fakeSearchStore{}, nil).Search(context.Background(), "   ")
		if err != nil || len(movies) != 0 {
			t.Fatalf("got movies %+v, err %v", movies, err)
		}
	})

	t.Run("no ids", func(t *testing.T) {
		search := &fakeSearchStore{findIDs: func(context.Context, []string) ([]int, error) { return nil, nil }}
		movies, err := newTestService(&fakeRepository{}, search, nil).Search(context.Background(), "unknown")
		if err != nil || len(movies) != 0 {
			t.Fatalf("got movies %+v, err %v", movies, err)
		}
	})

	t.Run("find ids error", func(t *testing.T) {
		want := errors.New("redis error")
		search := &fakeSearchStore{findIDs: func(context.Context, []string) ([]int, error) { return nil, want }}
		if _, err := newTestService(&fakeRepository{}, search, nil).Search(context.Background(), "solaris"); !errors.Is(err, want) {
			t.Fatalf("expected %v, got %v", want, err)
		}
	})

	t.Run("repository error", func(t *testing.T) {
		want := errors.New("db error")
		search := &fakeSearchStore{findIDs: func(context.Context, []string) ([]int, error) { return []int{1}, nil }}
		repo := &fakeRepository{listByIDs: func(context.Context, []int) ([]domain.Movie, error) { return nil, want }}
		if _, err := newTestService(repo, search, nil).Search(context.Background(), "solaris"); !errors.Is(err, want) {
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
