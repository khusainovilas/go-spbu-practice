package contract

import (
	"fmt"

	"github.com/khusainovilas/go-spbu-practice/internal/domain"
)

const (
	TopicDownloadTasks    = "movie_download_tasks"
	TopicDownloaded       = "movie_downloaded"
	TopicDownloadTasksDLQ = "movie_download_tasks_dlq"
	TopicDownloadedDLQ    = "movie_downloaded_dlq"
)

var AllTopics = []string{
	TopicDownloadTasks,
	TopicDownloaded,
	TopicDownloadTasksDLQ,
	TopicDownloadedDLQ,
}

type DownloadTask struct {
	LastID int `json:"last_id"`
}

type DownloadedMovie struct {
	ID              int      `json:"id"`
	Title           string   `json:"title"`
	Year            int      `json:"year"`
	Director        string   `json:"director"`
	Genre           *string  `json:"genre,omitempty"`
	DurationMinutes *int     `json:"duration_minutes,omitempty"`
	WikidataID      *string  `json:"wikidata_id,omitempty"`
	PosterImageURL  *string  `json:"poster_image_url,omitempty"`
	Ratings         *float64 `json:"ratings,omitempty"`
}

func FromDomain(movie domain.Movie) DownloadedMovie {
	return DownloadedMovie{
		ID:              movie.ID,
		Title:           movie.Title,
		Year:            movie.Year,
		Director:        movie.Director,
		Genre:           movie.Genre,
		DurationMinutes: movie.DurationMinutes,
		WikidataID:      movie.WikidataID,
		PosterImageURL:  movie.PosterImageURL,
		Ratings:         movie.Ratings,
	}
}

func (m DownloadedMovie) ToDomain() (domain.Movie, error) {
	if m.ID <= 0 {
		return domain.Movie{}, fmt.Errorf("invalid movie id %d", m.ID)
	}
	return domain.Movie{
		ID:              m.ID,
		Title:           m.Title,
		Year:            m.Year,
		Director:        m.Director,
		Genre:           m.Genre,
		DurationMinutes: m.DurationMinutes,
		WikidataID:      m.WikidataID,
		PosterImageURL:  m.PosterImageURL,
		Ratings:         m.Ratings,
	}, nil
}
