package contract

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/khusainovilas/go-spbu-practice/internal/domain"
)

func TestDownloadedMovieJSON(t *testing.T) {
	genre := "Sci-Fi"
	duration := 167
	ratings := 8.4
	movie := domain.Movie{
		ID:              1,
		Title:           "Solaris",
		Year:            1972,
		Director:        "Andrei Tarkovsky",
		Genre:           &genre,
		DurationMinutes: &duration,
		Ratings:         &ratings,
	}
	message := FromDomain(movie)
	value, err := json.Marshal(message)
	if err != nil {
		t.Fatal(err)
	}
	var decoded DownloadedMovie
	if err := json.Unmarshal(value, &decoded); err != nil {
		t.Fatal(err)
	}
	got, err := decoded.ToDomain()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, movie) {
		t.Fatalf("got %+v, want %+v", got, movie)
	}

	plain := domain.Movie{ID: 2, Title: "Spirited Away", Year: 2001, Director: "Hayao Miyazaki"}
	value, err = json.Marshal(FromDomain(plain))
	if err != nil {
		t.Fatal(err)
	}
	if string(value) != `{"id":2,"title":"Spirited Away","year":2001,"director":"Hayao Miyazaki"}` {
		t.Fatalf("unexpected JSON without optional fields: %s", value)
	}
}

func TestDownloadedMovieInvalidID(t *testing.T) {
	if _, err := (DownloadedMovie{}).ToDomain(); err == nil {
		t.Fatal("expected invalid id error")
	}
}

func TestTopics(t *testing.T) {
	want := []string{"movie_download_tasks", "movie_downloaded", "movie_download_tasks_dlq", "movie_downloaded_dlq"}
	if !reflect.DeepEqual(AllTopics, want) {
		t.Fatalf("got topics %v, want %v", AllTopics, want)
	}
}
