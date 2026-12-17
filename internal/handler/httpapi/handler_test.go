package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/khusainovilas/go-spbu-practice/internal/domain"
)

type serviceFuncs struct {
	loadMovies func(context.Context, int, int) (domain.LoadResult, error)
	getLast    func(context.Context) (domain.Movie, error)
	search     func(context.Context, string) ([]domain.Movie, error)
}

func (f *serviceFuncs) LoadMovies(ctx context.Context, from, to int) (domain.LoadResult, error) {
	if f.loadMovies == nil {
		return domain.LoadResult{}, errors.New("unexpected LoadMovies")
	}
	return f.loadMovies(ctx, from, to)
}

func (f *serviceFuncs) GetLastMovie(ctx context.Context) (domain.Movie, error) {
	if f.getLast == nil {
		return domain.Movie{}, errors.New("unexpected GetLastMovie")
	}
	return f.getLast(ctx)
}

func (f *serviceFuncs) Search(ctx context.Context, query string) ([]domain.Movie, error) {
	if f.search == nil {
		return nil, errors.New("unexpected Search")
	}
	return f.search(ctx, query)
}

type cacheFuncs struct {
	get func(context.Context, string) (string, bool, error)
	set func(context.Context, string, string) error
}

func (f *cacheFuncs) GetCached(ctx context.Context, query string) (string, bool, error) {
	if f.get == nil {
		return "", false, nil
	}
	return f.get(ctx, query)
}

func (f *cacheFuncs) SetCached(ctx context.Context, query, value string) error {
	if f.set == nil {
		return nil
	}
	return f.set(ctx, query, value)
}

func testHandler(service *serviceFuncs, cache *cacheFuncs) *Handler {
	return New(service, cache)
}

func performRequest(h *Handler, method, target string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, nil)
	rec := httptest.NewRecorder()
	h.Routes().ServeHTTP(rec, req)
	return rec
}

func ptr[T any](value T) *T {
	return &value
}

func TestHTMLPages(t *testing.T) {
	service := &serviceFuncs{search: func(_ context.Context, query string) ([]domain.Movie, error) {
		switch query {
		case "Solaris":
			return []domain.Movie{{
				ID:              1,
				Title:           "Solaris",
				Year:            1972,
				Director:        "Andrei Tarkovsky",
				Genre:           ptr("Sci-Fi"),
				DurationMinutes: ptr(167),
				PosterImageURL:  ptr("https://example.com/solaris.jpg"),
				Ratings:         ptr(8.4),
			}}, nil
		case "error":
			return nil, errors.New("search failed")
		default:
			return []domain.Movie{}, nil
		}
	}}
	h := testHandler(service, &cacheFuncs{})

	form := performRequest(h, http.MethodGet, "/")
	if form.Code != http.StatusOK || !strings.Contains(form.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("form response: code=%d content-type=%q", form.Code, form.Header().Get("Content-Type"))
	}
	body := form.Body.String()
	if !strings.Contains(body, `name="q"`) || !strings.Contains(body, `action="/results"`) || !strings.Contains(body, `method="get"`) {
		t.Fatalf("form is missing required attributes: %s", body)
	}

	results := performRequest(h, http.MethodGet, "/results?q=Solaris")
	if results.Code != http.StatusOK || !strings.Contains(results.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("results response: code=%d content-type=%q", results.Code, results.Header().Get("Content-Type"))
	}
	body = results.Body.String()
	for _, want := range []string{"Solaris", "1972", "Andrei Tarkovsky", "Sci-Fi", "167", "8.4", "https://example.com/solaris.jpg"} {
		if !strings.Contains(body, want) {
			t.Fatalf("results page does not contain %q: %s", want, body)
		}
	}

	empty := performRequest(h, http.MethodGet, "/results?q=unknown")
	if empty.Code != http.StatusOK || !strings.Contains(empty.Body.String(), "Ничего не найдено") {
		t.Fatalf("empty results response: code=%d body=%s", empty.Code, empty.Body.String())
	}

	failed := performRequest(h, http.MethodGet, "/results?q=error")
	if failed.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d: %s", failed.Code, failed.Body.String())
	}
}

func TestRenderHTMLUnknownTemplate(t *testing.T) {
	h := testHandler(&serviceFuncs{}, &cacheFuncs{})
	rec := httptest.NewRecorder()
	h.renderHTML(rec, "missing.html", nil)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
}

func TestLoadMoviesHandler(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		h := testHandler(&serviceFuncs{loadMovies: func(_ context.Context, from, to int) (domain.LoadResult, error) {
			if from != 1 || to != 2 {
				t.Fatalf("unexpected range %d..%d", from, to)
			}
			return domain.LoadResult{Movies: []domain.Movie{{
				ID:      1,
				Title:   "Solaris",
				Year:    1972,
				Genre:   ptr("Sci-Fi"),
				Ratings: ptr(8.4),
			}}}, nil
		}}, &cacheFuncs{})
		rec := performRequest(h, http.MethodGet, "/load-movies?from=1&to=2")
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var movies []MovieResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &movies); err != nil {
			t.Fatal(err)
		}
		if len(movies) != 1 || movies[0].Title != "Solaris" || movies[0].Genre == nil || *movies[0].Genre != "Sci-Fi" ||
			movies[0].Ratings == nil || *movies[0].Ratings != 8.4 {
			t.Fatalf("unexpected response: %+v", movies)
		}
	})

	t.Run("partial success", func(t *testing.T) {
		h := testHandler(&serviceFuncs{loadMovies: func(context.Context, int, int) (domain.LoadResult, error) {
			return domain.LoadResult{
				Movies: []domain.Movie{{ID: 1, Title: "Solaris"}},
				Failed: []domain.FailedMovie{{ID: 2, Err: domain.ErrNotFound}, {ID: 3, Err: domain.ErrNotFound}},
			}, nil
		}}, &cacheFuncs{})
		rec := performRequest(h, http.MethodGet, "/load-movies?from=1&to=3")
		if rec.Code != http.StatusMultiStatus || rec.Header().Get("X-Failed-Ids") != "2,3" {
			t.Fatalf("expected 207 with failed ids, got %d %q", rec.Code, rec.Header().Get("X-Failed-Ids"))
		}
	})

	t.Run("all not found", func(t *testing.T) {
		h := testHandler(&serviceFuncs{loadMovies: func(context.Context, int, int) (domain.LoadResult, error) {
			return domain.LoadResult{Failed: []domain.FailedMovie{{ID: 1, Err: domain.ErrNotFound}}}, nil
		}}, &cacheFuncs{})
		rec := performRequest(h, http.MethodGet, "/load-movies?from=1&to=1")
		if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "no movies found") {
			t.Fatalf("unexpected response: %d %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("all failed with upstream error", func(t *testing.T) {
		h := testHandler(&serviceFuncs{loadMovies: func(context.Context, int, int) (domain.LoadResult, error) {
			return domain.LoadResult{Failed: []domain.FailedMovie{{ID: 1, Err: domain.ErrUpstream}}}, nil
		}}, &cacheFuncs{})
		rec := performRequest(h, http.MethodGet, "/load-movies?from=1&to=1")
		if rec.Code != http.StatusBadGateway {
			t.Fatalf("expected 502, got %d", rec.Code)
		}
	})

	for _, query := range []string{"", "?from=&to=1", "?from=x&to=1", "?from=1&to=x", "?from=1"} {
		t.Run("bad query "+query, func(t *testing.T) {
			h := testHandler(&serviceFuncs{}, &cacheFuncs{})
			rec := performRequest(h, http.MethodGet, "/load-movies"+query)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
			}
		})
	}

	errorCases := []struct {
		err  error
		code int
	}{
		{domain.ErrInvalidRange, http.StatusBadRequest},
		{context.Canceled, http.StatusRequestTimeout},
		{context.DeadlineExceeded, http.StatusGatewayTimeout},
		{domain.ErrNotFound, http.StatusNotFound},
		{domain.ErrUpstream, http.StatusBadGateway},
		{errors.New("other"), http.StatusInternalServerError},
	}
	for _, tt := range errorCases {
		t.Run("service error "+tt.err.Error(), func(t *testing.T) {
			h := testHandler(&serviceFuncs{loadMovies: func(context.Context, int, int) (domain.LoadResult, error) {
				return domain.LoadResult{}, tt.err
			}}, &cacheFuncs{})
			rec := performRequest(h, http.MethodGet, "/load-movies?from=1&to=1")
			if rec.Code != tt.code {
				t.Fatalf("expected %d, got %d", tt.code, rec.Code)
			}
		})
	}
}

func TestLastMovieHandler(t *testing.T) {
	h := testHandler(&serviceFuncs{getLast: func(context.Context) (domain.Movie, error) {
		return domain.Movie{ID: 3, Title: "Last", Year: 2014, Director: "Wes Anderson"}, nil
	}}, &cacheFuncs{})
	rec := performRequest(h, http.MethodGet, "/last-movie")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Last") {
		t.Fatalf("unexpected response: %d %s", rec.Code, rec.Body.String())
	}

	h = testHandler(&serviceFuncs{getLast: func(context.Context) (domain.Movie, error) {
		return domain.Movie{}, domain.ErrNotFound
	}}, &cacheFuncs{})
	rec = performRequest(h, http.MethodGet, "/last-movie")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
}

func TestSearchHandler(t *testing.T) {
	for _, target := range []string{"/search", "/search?q=", "/search?q=%20%20"} {
		t.Run("blank query "+target, func(t *testing.T) {
			h := testHandler(&serviceFuncs{}, &cacheFuncs{})
			rec := performRequest(h, http.MethodGet, target)
			if rec.Code != http.StatusBadRequest || strings.TrimSpace(rec.Body.String()) == "" {
				t.Fatalf("expected 400 with error, got %d %q", rec.Code, rec.Body.String())
			}
		})
	}

	t.Run("cache hit", func(t *testing.T) {
		service := &serviceFuncs{search: func(context.Context, string) ([]domain.Movie, error) {
			t.Fatal("service must not be called on cache hit")
			return nil, nil
		}}
		cache := &cacheFuncs{get: func(_ context.Context, query string) (string, bool, error) {
			if query != "Solaris" {
				t.Fatalf("unexpected query: %q", query)
			}
			return `[{"id":1,"title":"Solaris"}]`, true, nil
		}}
		rec := performRequest(testHandler(service, cache), http.MethodGet, "/search?q=%20Solaris%20")
		if rec.Code != http.StatusOK || rec.Body.String() != `[{"id":1,"title":"Solaris"}]` {
			t.Fatalf("unexpected response: %d %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("cache get error", func(t *testing.T) {
		cache := &cacheFuncs{get: func(context.Context, string) (string, bool, error) {
			return "", false, errors.New("redis error")
		}}
		rec := performRequest(testHandler(&serviceFuncs{}, cache), http.MethodGet, "/search?q=Solaris")
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("expected 500, got %d", rec.Code)
		}
	})

	t.Run("cache miss searches and caches", func(t *testing.T) {
		service := &serviceFuncs{search: func(_ context.Context, query string) ([]domain.Movie, error) {
			if query != "Solaris" {
				t.Fatalf("unexpected query: %q", query)
			}
			return []domain.Movie{{ID: 1, Title: "Solaris"}}, nil
		}}
		var cachedQuery, cachedValue string
		cache := &cacheFuncs{set: func(_ context.Context, query, value string) error {
			cachedQuery, cachedValue = query, value
			return nil
		}}
		rec := performRequest(testHandler(service, cache), http.MethodGet, "/search?q=Solaris")
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
		if cachedQuery != "Solaris" || cachedValue != rec.Body.String() {
			t.Fatalf("unexpected cache write: query=%q value=%q body=%q", cachedQuery, cachedValue, rec.Body.String())
		}
		var movies []MovieResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &movies); err != nil {
			t.Fatal(err)
		}
		if len(movies) != 1 || movies[0].Title != "Solaris" {
			t.Fatalf("unexpected movies: %+v", movies)
		}
	})

	t.Run("empty result is empty array", func(t *testing.T) {
		service := &serviceFuncs{search: func(context.Context, string) ([]domain.Movie, error) {
			return []domain.Movie{}, nil
		}}
		rec := performRequest(testHandler(service, &cacheFuncs{}), http.MethodGet, "/search?q=unknown")
		if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
			t.Fatalf("expected [], got %d %q", rec.Code, rec.Body.String())
		}
	})

	t.Run("service error", func(t *testing.T) {
		service := &serviceFuncs{search: func(context.Context, string) ([]domain.Movie, error) {
			return nil, domain.ErrUpstream
		}}
		rec := performRequest(testHandler(service, &cacheFuncs{}), http.MethodGet, "/search?q=Solaris")
		if rec.Code != http.StatusBadGateway {
			t.Fatalf("expected 502, got %d", rec.Code)
		}
	})
}

func TestToResponsesEmpty(t *testing.T) {
	if got := toResponses(nil); got == nil || len(got) != 0 {
		t.Fatalf("expected non-nil empty slice, got %#v", got)
	}
}
