package stand

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/khusainovilas/go-spbu-practice/internal/domain"
)

type recordingStandObserver struct {
	ids       []int
	durations []time.Duration
	errs      []error
}

func (o *recordingStandObserver) ObserveStandRequest(_ context.Context, id int, duration time.Duration, err error) {
	o.ids = append(o.ids, id)
	o.durations = append(o.durations, duration)
	o.errs = append(o.errs, err)
}

func TestStandObserver(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/2/") {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"id":1,"title":"Solaris","year":1972,"director":"Andrei Tarkovsky"}`))
	}))
	defer server.Close()

	observer := &recordingStandObserver{}
	client := NewClient(server.URL, time.Second, observer)
	if _, err := client.GetMovie(context.Background(), 1); err != nil {
		t.Fatal(err)
	}
	if _, err := client.GetMovie(context.Background(), 2); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected not found, got %v", err)
	}

	if len(observer.ids) != 2 || observer.ids[0] != 1 || observer.ids[1] != 2 {
		t.Fatalf("unexpected observed ids: %v", observer.ids)
	}
	if observer.errs[0] != nil || !errors.Is(observer.errs[1], domain.ErrNotFound) {
		t.Fatalf("unexpected observed errors: %v", observer.errs)
	}
	if observer.durations[0] < 0 || observer.durations[1] < 0 {
		t.Fatalf("expected non-negative durations: %v", observer.durations)
	}
}
