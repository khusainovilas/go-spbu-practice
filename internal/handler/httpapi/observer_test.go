package httpapi

import (
	"context"
	"testing"

	"github.com/khusainovilas/go-spbu-practice/internal/domain"
)

type recordingSearchObserver struct {
	queries []string
	found   []int
}

func (o *recordingSearchObserver) ObserveSearch(_ context.Context, query string, found int) {
	o.queries = append(o.queries, query)
	o.found = append(o.found, found)
}

func TestSearchObserver(t *testing.T) {
	t.Run("cache miss counts results", func(t *testing.T) {
		observer := &recordingSearchObserver{}
		service := &serviceFuncs{search: func(context.Context, string) ([]domain.Movie, error) {
			return []domain.Movie{{ID: 7, Title: "Apollo 18"}}, nil
		}}
		h := New(service, &cacheFuncs{}, observer)
		rec := performRequest(h, "GET", "/search?q=Apollo")
		if rec.Code != 200 {
			t.Fatalf("unexpected status: %d", rec.Code)
		}
		if len(observer.queries) != 1 || observer.queries[0] != "Apollo" || observer.found[0] != 1 {
			t.Fatalf("unexpected observer calls: %+v", observer)
		}
	})

	t.Run("cache hit counts cached array", func(t *testing.T) {
		observer := &recordingSearchObserver{}
		service := &serviceFuncs{search: func(context.Context, string) ([]domain.Movie, error) {
			t.Fatal("service must not be called on cache hit")
			return nil, nil
		}}
		cache := &cacheFuncs{get: func(context.Context, string) (string, bool, error) {
			return `[{"id":1,"title":"Solaris"},{"id":2,"title":"Second"}]`, true, nil
		}}
		h := New(service, cache, observer)
		rec := performRequest(h, "GET", "/search?q=Solaris")
		if rec.Code != 200 {
			t.Fatalf("unexpected status: %d", rec.Code)
		}
		if len(observer.queries) != 1 || observer.found[0] != 2 {
			t.Fatalf("unexpected observer calls: %+v", observer)
		}
	})

	t.Run("html results count results", func(t *testing.T) {
		observer := &recordingSearchObserver{}
		service := &serviceFuncs{search: func(context.Context, string) ([]domain.Movie, error) {
			return []domain.Movie{{ID: 1, Title: "Solaris"}}, nil
		}}
		h := New(service, &cacheFuncs{}, observer)
		rec := performRequest(h, "GET", "/results?q=Solaris")
		if rec.Code != 200 {
			t.Fatalf("unexpected status: %d", rec.Code)
		}
		if len(observer.queries) != 1 || observer.queries[0] != "Solaris" || observer.found[0] != 1 {
			t.Fatalf("unexpected observer calls: %+v", observer)
		}
	})
}
