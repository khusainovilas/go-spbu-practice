package kafkacatalog

import (
	"context"
	"errors"
	"testing"

	"github.com/khusainovilas/go-spbu-practice/internal/domain"
)

type fakeService struct {
	save func(context.Context, domain.Movie) error
}

func (f *fakeService) SaveDownloadedMovie(ctx context.Context, movie domain.Movie) error {
	return f.save(ctx, movie)
}

func TestHandle(t *testing.T) {
	var saved domain.Movie
	handler := New(&fakeService{save: func(_ context.Context, movie domain.Movie) error {
		saved = movie
		return nil
	}})

	err := handler.Handle(context.Background(), []byte(`{"id":7,"title":"Apollo 18","year":2011,"director":"Gonzalo Lopez-Gallego","genre":"horror","ratings":7.9}`))
	if err != nil {
		t.Fatal(err)
	}
	if saved.ID != 7 || saved.Title != "Apollo 18" || saved.Genre == nil || *saved.Genre != "horror" ||
		saved.Ratings == nil || *saved.Ratings != 7.9 {
		t.Fatalf("unexpected saved movie: %+v", saved)
	}

	if err := handler.Handle(context.Background(), []byte(`not-json`)); err == nil {
		t.Fatal("expected decode error")
	}
	if err := handler.Handle(context.Background(), []byte(`{"id":0}`)); err == nil {
		t.Fatal("expected invalid id error")
	}

	want := errors.New("save error")
	handler = New(&fakeService{save: func(context.Context, domain.Movie) error { return want }})
	if err := handler.Handle(context.Background(), []byte(`{"id":1}`)); !errors.Is(err, want) {
		t.Fatalf("expected %v, got %v", want, err)
	}
}
