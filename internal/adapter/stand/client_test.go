package stand

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/khusainovilas/go-spbu-practice/internal/domain"
)

func TestGetMovieSuccessWithDetails(t *testing.T) {
	var gotPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"id": 1,
			"title": "Solaris",
			"year": 1972,
			"director": "Andrei Tarkovsky",
			"genre": "Sci-Fi",
			"duration_minutes": 167,
			"wikidata_id": "Q29658",
			"poster_image_url": "https://example.com/poster.jpg",
			"ratings": 8.4
		}`))
	}))
	defer server.Close()

	client := NewClient(server.URL+"/", time.Second)
	movie, err := client.GetMovie(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != "/1/info.0.json" {
		t.Fatalf("unexpected path: %s", gotPath)
	}
	if movie.ID != 1 || movie.Title != "Solaris" || movie.Year != 1972 || movie.Director != "Andrei Tarkovsky" {
		t.Fatalf("unexpected movie: %+v", movie)
	}
	if movie.Genre == nil || *movie.Genre != "Sci-Fi" {
		t.Fatalf("unexpected genre: %v", movie.Genre)
	}
	if movie.DurationMinutes == nil || *movie.DurationMinutes != 167 {
		t.Fatalf("unexpected duration: %v", movie.DurationMinutes)
	}
	if movie.WikidataID == nil || *movie.WikidataID != "Q29658" {
		t.Fatalf("unexpected wikidata id: %v", movie.WikidataID)
	}
	if movie.PosterImageURL == nil || *movie.PosterImageURL != "https://example.com/poster.jpg" {
		t.Fatalf("unexpected poster: %v", movie.PosterImageURL)
	}
	if movie.Ratings == nil || *movie.Ratings != 8.4 {
		t.Fatalf("unexpected ratings: %v", movie.Ratings)
	}
}

func TestGetMovieWithoutDetails(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"title":"No Details","year":2000,"director":"Director"}`))
	}))
	defer server.Close()

	movie, err := NewClient(server.URL, time.Second).GetMovie(context.Background(), 7)
	if err != nil {
		t.Fatal(err)
	}
	if movie.ID != 7 {
		t.Fatalf("expected fallback id 7, got %d", movie.ID)
	}
	if movie.Genre != nil || movie.DurationMinutes != nil || movie.WikidataID != nil || movie.PosterImageURL != nil || movie.Ratings != nil {
		t.Fatalf("expected nil details, got %+v", movie)
	}
}

func TestGetMovieNullDetails(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"id":2,"title":"Nulls","year":2001,"director":"D","genre":null,"duration_minutes":null,"wikidata_id":null,"poster_image_url":null,"ratings":null}`))
	}))
	defer server.Close()

	movie, err := NewClient(server.URL, time.Second).GetMovie(context.Background(), 2)
	if err != nil {
		t.Fatal(err)
	}
	if movie.ID != 2 || movie.Genre != nil || movie.DurationMinutes != nil || movie.WikidataID != nil || movie.PosterImageURL != nil || movie.Ratings != nil {
		t.Fatalf("unexpected movie: %+v", movie)
	}
}

func TestGetMovieErrors(t *testing.T) {
	tests := []struct {
		name       string
		status     int
		body       string
		wantErr    error
		closeFirst bool
	}{
		{name: "not found", status: http.StatusNotFound, wantErr: domain.ErrNotFound},
		{name: "server error", status: http.StatusInternalServerError, wantErr: domain.ErrUpstream},
		{name: "bad json", status: http.StatusOK, body: "{", wantErr: domain.ErrUpstream},
		{name: "connection error", closeFirst: true, wantErr: domain.ErrUpstream},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			}))
			url := server.URL
			if tt.closeFirst {
				server.Close()
			} else {
				defer server.Close()
			}

			_, err := NewClient(url, 100*time.Millisecond).GetMovie(context.Background(), 1)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("expected %v, got %v", tt.wantErr, err)
			}
		})
	}
}

func TestGetMovieRequestError(t *testing.T) {
	_, err := NewClient("http://[::1", time.Second).GetMovie(context.Background(), 1)
	if !errors.Is(err, domain.ErrUpstream) {
		t.Fatalf("expected upstream error, got %v", err)
	}
}
