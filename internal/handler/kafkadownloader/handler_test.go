package kafkadownloader

import (
	"context"
	"errors"
	"testing"
)

type fakeService struct {
	download func(context.Context, int) error
}

func (f *fakeService) DownloadAfter(ctx context.Context, lastID int) error {
	return f.download(ctx, lastID)
}

func TestHandle(t *testing.T) {
	var gotLastID int
	handler := New(&fakeService{download: func(_ context.Context, lastID int) error {
		gotLastID = lastID
		return nil
	}})
	if err := handler.Handle(context.Background(), []byte(`{"last_id":42}`)); err != nil {
		t.Fatal(err)
	}
	if gotLastID != 42 {
		t.Fatalf("unexpected last_id: %d", gotLastID)
	}

	if err := handler.Handle(context.Background(), []byte(`{`)); err == nil {
		t.Fatal("expected decode error")
	}
	if err := handler.Handle(context.Background(), []byte(`{"last_id":-1}`)); err == nil {
		t.Fatal("expected invalid last_id error")
	}

	want := errors.New("download error")
	handler = New(&fakeService{download: func(context.Context, int) error { return want }})
	if err := handler.Handle(context.Background(), []byte(`{"last_id":0}`)); !errors.Is(err, want) {
		t.Fatalf("expected %v, got %v", want, err)
	}
}
