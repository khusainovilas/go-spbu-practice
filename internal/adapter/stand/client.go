package stand

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/khusainovilas/go-spbu-practice/internal/domain"
)

type Observer interface {
	ObserveStandRequest(ctx context.Context, id int, duration time.Duration, err error)
}

type Client struct {
	baseURL  string
	timeout  time.Duration
	http     *http.Client
	observer Observer
}

func NewClient(baseURL string, timeout time.Duration, observers ...Observer) *Client {
	var observer Observer
	if len(observers) > 0 {
		observer = observers[0]
	}
	return &Client{
		baseURL:  strings.TrimRight(baseURL, "/"),
		timeout:  timeout,
		http:     &http.Client{},
		observer: observer,
	}
}

func (c *Client) GetMovie(ctx context.Context, id int) (domain.Movie, error) {
	start := time.Now()
	movie, err := c.getMovie(ctx, id)
	if c.observer != nil {
		c.observer.ObserveStandRequest(ctx, id, time.Since(start), err)
	}
	return movie, err
}

func (c *Client) getMovie(ctx context.Context, id int) (domain.Movie, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	url := fmt.Sprintf("%s/%d/info.0.json", c.baseURL, id)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return domain.Movie{}, fmt.Errorf("%w: build request for movie %d: %v", domain.ErrUpstream, id, err)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return domain.Movie{}, fmt.Errorf("%w: get movie %d: %w", domain.ErrUpstream, id, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return domain.Movie{}, fmt.Errorf("movie %d: %w", id, domain.ErrNotFound)
	}
	if resp.StatusCode != http.StatusOK {
		return domain.Movie{}, fmt.Errorf("%w: movie %d: HTTP %d", domain.ErrUpstream, id, resp.StatusCode)
	}

	var response movieResponse
	if err := json.NewDecoder(resp.Body).Decode(&response); err != nil {
		return domain.Movie{}, fmt.Errorf("%w: decode movie %d: %v", domain.ErrUpstream, id, err)
	}
	item := domain.Movie{
		ID:              response.ID,
		Title:           response.Title,
		Year:            response.Year,
		Director:        response.Director,
		Genre:           response.Genre,
		DurationMinutes: response.DurationMinutes,
		WikidataID:      response.WikidataID,
		PosterImageURL:  response.PosterImageURL,
		Ratings:         response.Ratings,
	}
	if item.ID == 0 {
		item.ID = id
	}
	return item, nil
}

type movieResponse struct {
	ID              int      `json:"id"`
	Title           string   `json:"title"`
	Year            int      `json:"year"`
	Director        string   `json:"director"`
	Genre           *string  `json:"genre"`
	DurationMinutes *int     `json:"duration_minutes"`
	WikidataID      *string  `json:"wikidata_id"`
	PosterImageURL  *string  `json:"poster_image_url"`
	Ratings         *float64 `json:"ratings"`
}
