package observability

import (
	"context"
	"log/slog"
	"time"

	"github.com/khusainovilas/go-spbu-practice/internal/adapter/postgres"
	redisstore "github.com/khusainovilas/go-spbu-practice/internal/adapter/redis"
	"github.com/khusainovilas/go-spbu-practice/internal/domain"
	"github.com/khusainovilas/go-spbu-practice/internal/usecase"
)

type Repository struct {
	inner   *postgres.Repository
	metrics *Metrics
	logger  *slog.Logger
}

func NewRepository(inner *postgres.Repository, metrics *Metrics, logger *slog.Logger) *Repository {
	return &Repository{inner: inner, metrics: metrics, logger: logger}
}

func (r *Repository) observe(ctx context.Context, operation string, start time.Time, err error) {
	duration := time.Since(start)
	r.metrics.ObservePostgres(operation, duration, err)
	logAdapter(ctx, r.logger, "postgres", operation, duration, err)
}

func (r *Repository) GetLast(ctx context.Context) (domain.Movie, error) {
	start := time.Now()
	movie, err := r.inner.GetLast(ctx)
	r.observe(ctx, "get_last", start, err)
	return movie, err
}

func (r *Repository) ListRange(ctx context.Context, from, to int) ([]domain.Movie, error) {
	start := time.Now()
	movies, err := r.inner.ListRange(ctx, from, to)
	r.observe(ctx, "list_range", start, err)
	return movies, err
}

func (r *Repository) ListByIDs(ctx context.Context, ids []int) ([]domain.Movie, error) {
	start := time.Now()
	movies, err := r.inner.ListByIDs(ctx, ids)
	r.observe(ctx, "list_by_ids", start, err)
	return movies, err
}

func (r *Repository) ListIDs(ctx context.Context) ([]int, error) {
	start := time.Now()
	ids, err := r.inner.ListIDs(ctx)
	r.observe(ctx, "list_ids", start, err)
	return ids, err
}

func (r *Repository) ListIDsMissingDetails(ctx context.Context) ([]int, error) {
	start := time.Now()
	ids, err := r.inner.ListIDsMissingDetails(ctx)
	r.observe(ctx, "list_ids_missing_details", start, err)
	return ids, err
}

func (r *Repository) Upsert(ctx context.Context, movie domain.Movie) error {
	start := time.Now()
	err := r.inner.Upsert(ctx, movie)
	r.observe(ctx, "upsert", start, err)
	return err
}

var _ usecase.MovieRepository = (*Repository)(nil)

type RedisStore struct {
	inner   *redisstore.Store
	metrics *Metrics
	logger  *slog.Logger
}

func NewRedisStore(inner *redisstore.Store, metrics *Metrics, logger *slog.Logger) *RedisStore {
	return &RedisStore{inner: inner, metrics: metrics, logger: logger}
}

func (r *RedisStore) observe(ctx context.Context, operation string, start time.Time, err error) {
	duration := time.Since(start)
	r.metrics.ObserveRedis(operation, duration, err)
	logAdapter(ctx, r.logger, "redis", operation, duration, err)
}

func (r *RedisStore) ReplaceIndex(ctx context.Context, index map[string][]int) error {
	start := time.Now()
	err := r.inner.ReplaceIndex(ctx, index)
	r.observe(ctx, "replace_index", start, err)
	return err
}

func (r *RedisStore) FindIDs(ctx context.Context, words []string) ([]int, error) {
	start := time.Now()
	ids, err := r.inner.FindIDs(ctx, words)
	r.observe(ctx, "find_ids", start, err)
	return ids, err
}

func (r *RedisStore) GetCached(ctx context.Context, query string) (string, bool, error) {
	start := time.Now()
	value, ok, err := r.inner.GetCached(ctx, query)
	r.observe(ctx, "get_cached", start, err)
	return value, ok, err
}

func (r *RedisStore) SetCached(ctx context.Context, query, value string) error {
	start := time.Now()
	err := r.inner.SetCached(ctx, query, value)
	r.observe(ctx, "set_cached", start, err)
	return err
}

var _ usecase.SearchStore = (*RedisStore)(nil)

func logAdapter(ctx context.Context, logger *slog.Logger, system, operation string, duration time.Duration, err error) {
	attrs := []any{
		"operation", operation,
		"duration_ms", duration.Seconds() * 1000,
	}
	log := LoggerFor(ctx, logger)
	if err != nil {
		attrs = append(attrs, "error", err.Error())
		log.WarnContext(ctx, system+"_request", attrs...)
		return
	}
	log.InfoContext(ctx, system+"_request", attrs...)
}
