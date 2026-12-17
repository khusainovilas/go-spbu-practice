package observability

import (
	"net/http"
	"strconv"
	"time"

	"github.com/khusainovilas/go-spbu-practice/internal/domain"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

type Metrics struct {
	registry *prometheus.Registry

	HTTPRequests *prometheus.CounterVec
	HTTPErrors   *prometheus.CounterVec
	HTTPDuration *prometheus.HistogramVec

	GRPCRequests *prometheus.CounterVec
	GRPCErrors   *prometheus.CounterVec
	GRPCDuration *prometheus.HistogramVec

	StandRequests *prometheus.CounterVec
	StandErrors   prometheus.Counter
	StandDuration prometheus.Histogram

	RedisRequests *prometheus.CounterVec
	RedisErrors   *prometheus.CounterVec
	RedisDuration *prometheus.HistogramVec

	PostgresRequests *prometheus.CounterVec
	PostgresErrors   *prometheus.CounterVec
	PostgresDuration *prometheus.HistogramVec

	MovieSearches    *prometheus.CounterVec
	MoviesLoaded     prometheus.Counter
	MovieLoadErrors  prometheus.Counter
	CatalogSyncTime  prometheus.Histogram
	CatalogSyncTotal *prometheus.CounterVec
	CatalogMovies    prometheus.Gauge
	MoviesByYear     *prometheus.GaugeVec
}

func NewMetrics() *Metrics {
	m := &Metrics{
		registry: prometheus.NewRegistry(),

		HTTPRequests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "http_requests_total",
			Help: "Total number of HTTP requests.",
		}, []string{"method", "path", "status"}),
		HTTPErrors: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "http_errors_total",
			Help: "Total number of HTTP error responses.",
		}, []string{"method", "path", "status"}),
		HTTPDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "http_request_duration_seconds",
			Help:    "HTTP request duration in seconds.",
			Buckets: prometheus.DefBuckets,
		}, []string{"method", "path"}),

		GRPCRequests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "grpc_requests_total",
			Help: "Total number of gRPC requests.",
		}, []string{"method", "code"}),
		GRPCErrors: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "grpc_errors_total",
			Help: "Total number of gRPC errors.",
		}, []string{"method", "code"}),
		GRPCDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "grpc_request_duration_seconds",
			Help:    "gRPC request duration in seconds.",
			Buckets: prometheus.DefBuckets,
		}, []string{"method"}),

		StandRequests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "stand_requests_total",
			Help: "Total number of requests to the movie stand.",
		}, []string{"result"}),
		StandErrors: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "stand_errors_total",
			Help: "Total number of failed movie stand requests.",
		}),
		StandDuration: prometheus.NewHistogram(prometheus.HistogramOpts{
			Name:    "stand_request_duration_seconds",
			Help:    "Movie stand request duration in seconds.",
			Buckets: prometheus.DefBuckets,
		}),

		RedisRequests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "redis_requests_total",
			Help: "Total number of Redis operations.",
		}, []string{"operation", "result"}),
		RedisErrors: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "redis_errors_total",
			Help: "Total number of Redis operation errors.",
		}, []string{"operation"}),
		RedisDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "redis_request_duration_seconds",
			Help:    "Redis operation duration in seconds.",
			Buckets: prometheus.DefBuckets,
		}, []string{"operation"}),

		PostgresRequests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "postgres_requests_total",
			Help: "Total number of PostgreSQL operations.",
		}, []string{"operation", "result"}),
		PostgresErrors: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "postgres_errors_total",
			Help: "Total number of PostgreSQL operation errors.",
		}, []string{"operation"}),
		PostgresDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "postgres_request_duration_seconds",
			Help:    "PostgreSQL operation duration in seconds.",
			Buckets: prometheus.DefBuckets,
		}, []string{"operation"}),

		MovieSearches: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "movie_searches_total",
			Help: "Total number of movie search requests.",
		}, []string{"result"}),
		MoviesLoaded: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "movies_loaded_total",
			Help: "Total number of loaded movies.",
		}),
		MovieLoadErrors: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "movie_load_errors_total",
			Help: "Total number of movie loading errors.",
		}),
		CatalogSyncTime: prometheus.NewHistogram(prometheus.HistogramOpts{
			Name:    "catalog_sync_duration_seconds",
			Help:    "Catalog synchronization duration in seconds.",
			Buckets: prometheus.DefBuckets,
		}),
		CatalogSyncTotal: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "catalog_sync_total",
			Help: "Total number of catalog synchronizations.",
		}, []string{"result"}),
		CatalogMovies: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "movies_in_catalog",
			Help: "Number of movies stored in PostgreSQL.",
		}),
		MoviesByYear: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "movies_by_year",
			Help: "Number of movies by release year.",
		}, []string{"year"}),
	}

	m.registry.MustRegister(
		prometheus.NewGoCollector(),
		prometheus.NewProcessCollector(prometheus.ProcessCollectorOpts{}),
		m.HTTPRequests,
		m.HTTPErrors,
		m.HTTPDuration,
		m.GRPCRequests,
		m.GRPCErrors,
		m.GRPCDuration,
		m.StandRequests,
		m.StandErrors,
		m.StandDuration,
		m.RedisRequests,
		m.RedisErrors,
		m.RedisDuration,
		m.PostgresRequests,
		m.PostgresErrors,
		m.PostgresDuration,
		m.MovieSearches,
		m.MoviesLoaded,
		m.MovieLoadErrors,
		m.CatalogSyncTime,
		m.CatalogSyncTotal,
		m.CatalogMovies,
		m.MoviesByYear,
	)
	return m
}

func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.registry, promhttp.HandlerOpts{})
}

func (m *Metrics) ObserveHTTP(method, path string, status int, duration time.Duration) {
	code := strconv.Itoa(status)
	m.HTTPRequests.WithLabelValues(method, path, code).Inc()
	m.HTTPDuration.WithLabelValues(method, path).Observe(duration.Seconds())
	if status >= http.StatusBadRequest {
		m.HTTPErrors.WithLabelValues(method, path, code).Inc()
	}
}

func (m *Metrics) ObserveGRPC(method, code string, duration time.Duration) {
	m.GRPCRequests.WithLabelValues(method, code).Inc()
	m.GRPCDuration.WithLabelValues(method).Observe(duration.Seconds())
	if code != "OK" {
		m.GRPCErrors.WithLabelValues(method, code).Inc()
	}
}

func (m *Metrics) ObserveStand(result string, duration time.Duration) {
	m.StandRequests.WithLabelValues(result).Inc()
	m.StandDuration.Observe(duration.Seconds())
	if result == "error" {
		m.StandErrors.Inc()
	}
}

func (m *Metrics) ObserveRedis(operation string, duration time.Duration, err error) {
	result := "ok"
	if err != nil {
		result = "error"
		m.RedisErrors.WithLabelValues(operation).Inc()
	}
	m.RedisRequests.WithLabelValues(operation, result).Inc()
	m.RedisDuration.WithLabelValues(operation).Observe(duration.Seconds())
}

func (m *Metrics) ObservePostgres(operation string, duration time.Duration, err error) {
	result := "ok"
	if err != nil {
		result = "error"
		m.PostgresErrors.WithLabelValues(operation).Inc()
	}
	m.PostgresRequests.WithLabelValues(operation, result).Inc()
	m.PostgresDuration.WithLabelValues(operation).Observe(duration.Seconds())
}

func (m *Metrics) ObserveSearch(found int) {
	result := "found"
	if found == 0 {
		result = "empty"
	}
	m.MovieSearches.WithLabelValues(result).Inc()
}

func (m *Metrics) ObserveMovieLoaded() {
	m.MoviesLoaded.Inc()
}

func (m *Metrics) ObserveMovieLoadError() {
	m.MovieLoadErrors.Inc()
}

func (m *Metrics) ObserveCatalogSync(duration time.Duration, err error) {
	m.CatalogSyncTime.Observe(duration.Seconds())
	result := "ok"
	if err != nil {
		result = "error"
	}
	m.CatalogSyncTotal.WithLabelValues(result).Inc()
}

func (m *Metrics) ObserveCatalog(movies []domain.Movie) {
	m.CatalogMovies.Set(float64(len(movies)))
	counts := make(map[int]int)
	for _, movie := range movies {
		counts[movie.Year]++
	}
	m.MoviesByYear.Reset()
	for year, count := range counts {
		m.MoviesByYear.WithLabelValues(strconv.Itoa(year)).Set(float64(count))
	}
}
