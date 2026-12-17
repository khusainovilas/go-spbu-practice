package observability

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/khusainovilas/go-spbu-practice/internal/domain"
)

type Telemetry struct {
	Logger  *slog.Logger
	Metrics *Metrics
}

func NewTelemetry(logger *slog.Logger, metrics *Metrics) *Telemetry {
	if logger == nil {
		logger = slog.Default()
	}
	if metrics == nil {
		metrics = NewMetrics()
	}
	return &Telemetry{Logger: logger, Metrics: metrics}
}

func (t *Telemetry) ObserveSearch(ctx context.Context, query string, found int) {
	t.Metrics.ObserveSearch(found)
	LoggerFor(ctx, t.Logger).InfoContext(ctx, "search",
		"query", query,
		"results", found,
		"empty", found == 0,
	)
}

func (t *Telemetry) ObserveMovieLoaded(ctx context.Context, movie domain.Movie) {
	t.Metrics.ObserveMovieLoaded()
	LoggerFor(ctx, t.Logger).InfoContext(ctx, "movie_loaded",
		"movie_id", movie.ID,
		"title", movie.Title,
		"year", movie.Year,
		"director", movie.Director,
	)
}

func (t *Telemetry) ObserveMovieLoadError(ctx context.Context, id int, err error) {
	t.Metrics.ObserveMovieLoadError()
	LoggerFor(ctx, t.Logger).ErrorContext(ctx, "movie_load_error",
		"movie_id", id,
		"error", errorString(err),
	)
}

func (t *Telemetry) ObserveCatalogSync(ctx context.Context, duration time.Duration, err error) {
	t.Metrics.ObserveCatalogSync(duration, err)
	attrs := []any{"duration_ms", duration.Seconds() * 1000}
	if err != nil {
		attrs = append(attrs, "error", err.Error())
		LoggerFor(ctx, t.Logger).ErrorContext(ctx, "catalog_sync", attrs...)
		return
	}
	LoggerFor(ctx, t.Logger).InfoContext(ctx, "catalog_sync", attrs...)
}

func (t *Telemetry) ObserveCatalog(ctx context.Context, movies []domain.Movie) {
	t.Metrics.ObserveCatalog(movies)
	log := LoggerFor(ctx, t.Logger)
	log.InfoContext(ctx, "catalog_snapshot", "movies", len(movies))
	if len(movies) == 0 {
		return
	}
	last := movies[0]
	for _, movie := range movies[1:] {
		if movie.ID > last.ID {
			last = movie
		}
	}
	log.InfoContext(ctx, "catalog_last_movie",
		"movie_id", last.ID,
		"title", last.Title,
		"year", last.Year,
		"director", last.Director,
	)
}

func (t *Telemetry) ObserveStandRequest(ctx context.Context, id int, duration time.Duration, err error) {
	result := "ok"
	level := slog.LevelInfo
	if errors.Is(err, domain.ErrNotFound) {
		result = "not_found"
		level = slog.LevelWarn
	} else if err != nil {
		result = "error"
		level = slog.LevelError
	}

	t.Metrics.ObserveStand(result, duration)
	attrs := []any{
		"movie_id", id,
		"duration_ms", duration.Seconds() * 1000,
		"result", result,
	}
	if err != nil {
		attrs = append(attrs, "error", err.Error())
	}
	LoggerFor(ctx, t.Logger).Log(ctx, level, "stand_request", attrs...)
}
