package observability

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/khusainovilas/go-spbu-practice/internal/domain"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

func decodeLogs(t *testing.T, body string) []map[string]any {
	t.Helper()
	var events []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(body), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var event map[string]any
		if err := json.Unmarshal([]byte(line), &event); err != nil {
			t.Fatalf("log line is not JSON: %q: %v", line, err)
		}
		events = append(events, event)
	}
	return events
}

func metricsText(t *testing.T, metrics *Metrics) string {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	metrics.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("metrics status = %d", rec.Code)
	}
	return rec.Body.String()
}

func TestRequestID(t *testing.T) {
	ctx := WithRequestID(context.Background(), "req-123")
	if got := RequestID(ctx); got != "req-123" {
		t.Fatalf("got %q", got)
	}
	if CleanRequestID("  abc  ") != "abc" {
		t.Fatal("request id was not trimmed")
	}
	if got := NewRequestID(); got == "" {
		t.Fatal("empty generated request id")
	}
}

func TestHTTPMiddleware(t *testing.T) {
	var logs bytes.Buffer
	logger := NewLogger(&logs)
	metrics := NewMetrics()

	handler := HTTPMiddleware(logger, metrics)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if RequestID(r.Context()) == "" {
			t.Fatal("missing request id in handler context")
		}
		if r.URL.Path == "/missing" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte("ok"))
	}))

	req := httptest.NewRequest(http.MethodGet, "/test?secret=query", nil)
	req.Header.Set("X-Request-ID", " req-1 ")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated || rec.Body.String() != "ok" {
		t.Fatalf("unexpected response: %d %q", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("X-Request-ID"); got != "req-1" {
		t.Fatalf("unexpected response request id: %q", got)
	}

	req = httptest.NewRequest(http.MethodGet, "/missing", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
	if rec.Header().Get("X-Request-ID") == "" {
		t.Fatal("generated request id was not returned in header")
	}

	events := decodeLogs(t, logs.String())
	if len(events) != 2 {
		t.Fatalf("expected 2 log events, got %d: %s", len(events), logs.String())
	}
	first := events[0]
	if first["msg"] != "http_request" || first["request_id"] != "req-1" ||
		first["path"] != "/test" || first["status"] != float64(201) {
		t.Fatalf("unexpected first log: %+v", first)
	}
	second := events[1]
	if second["status"] != float64(404) || second["level"] != "WARN" || second["request_id"] == "" {
		t.Fatalf("unexpected error log: %+v", second)
	}

	body := metricsText(t, metrics)
	for _, want := range []string{
		`http_requests_total{method="GET",path="/test",status="201"} 1`,
		`http_requests_total{method="GET",path="/missing",status="404"} 1`,
		`http_errors_total{method="GET",path="/missing",status="404"} 1`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("metrics missing %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "secret") {
		t.Fatalf("query text must not be used as a metric label:\n%s", body)
	}
}

func TestMetricsObservations(t *testing.T) {
	metrics := NewMetrics()
	metrics.ObserveHTTP(http.MethodGet, "/search", http.StatusOK, 10*time.Millisecond)
	metrics.ObserveHTTP(http.MethodGet, "/search", http.StatusInternalServerError, 20*time.Millisecond)
	metrics.ObserveGRPC("/movie.v1.MovieService/GetLastMovie", "OK", time.Millisecond)
	metrics.ObserveGRPC("/movie.v1.MovieService/LoadMovies", "Internal", time.Millisecond)
	metrics.ObserveStand("ok", time.Millisecond)
	metrics.ObserveStand("not_found", time.Millisecond)
	metrics.ObserveStand("error", time.Millisecond)
	if err := errors.New("redis failed"); err != nil {
		metrics.ObserveRedis("find_ids", time.Millisecond, nil)
		metrics.ObserveRedis("find_ids", time.Millisecond, err)
		metrics.ObservePostgres("list_range", time.Millisecond, nil)
		metrics.ObservePostgres("list_range", time.Millisecond, err)
	}
	metrics.ObserveSearch(2)
	metrics.ObserveSearch(0)
	metrics.ObserveMovieLoaded()
	metrics.ObserveMovieLoadError()
	metrics.ObserveCatalogSync(time.Second, nil)
	metrics.ObserveCatalogSync(time.Second, errors.New("sync failed"))
	metrics.ObserveCatalog([]domain.Movie{
		{ID: 1, Year: 1972},
		{ID: 2, Year: 1972},
		{ID: 3, Year: 2001},
	})

	body := metricsText(t, metrics)
	for _, want := range []string{
		`http_requests_total{method="GET",path="/search",status="200"} 1`,
		`http_requests_total{method="GET",path="/search",status="500"} 1`,
		`http_errors_total{method="GET",path="/search",status="500"} 1`,
		`grpc_requests_total{code="OK",method="/movie.v1.MovieService/GetLastMovie"} 1`,
		`grpc_errors_total{code="Internal",method="/movie.v1.MovieService/LoadMovies"} 1`,
		`stand_requests_total{result="ok"} 1`,
		`stand_requests_total{result="not_found"} 1`,
		`stand_requests_total{result="error"} 1`,
		`stand_errors_total 1`,
		`redis_requests_total{operation="find_ids",result="error"} 1`,
		`redis_errors_total{operation="find_ids"} 1`,
		`postgres_requests_total{operation="list_range",result="ok"} 1`,
		`postgres_errors_total{operation="list_range"} 1`,
		`movie_searches_total{result="found"} 1`,
		`movie_searches_total{result="empty"} 1`,
		`movies_loaded_total 1`,
		`movie_load_errors_total 1`,
		`catalog_sync_total{result="ok"} 1`,
		`catalog_sync_total{result="error"} 1`,
		`movies_in_catalog 3`,
		`movies_by_year{year="1972"} 2`,
		`movies_by_year{year="2001"} 1`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("metrics missing %q:\n%s", want, body)
		}
	}
}

func TestTelemetryLogsAndMetrics(t *testing.T) {
	var logs bytes.Buffer
	logger := NewLogger(&logs)
	metrics := NewMetrics()
	telemetry := NewTelemetry(logger, metrics)
	ctx := WithRequestID(context.Background(), "req-telemetry")

	telemetry.ObserveSearch(ctx, "Solaris secret query", 1)
	telemetry.ObserveSearch(ctx, "", 0)
	telemetry.ObserveMovieLoaded(ctx, domain.Movie{ID: 7, Title: "Apollo 18", Year: 2011, Director: "Gonzalo Lopez-Gallego"})
	telemetry.ObserveMovieLoadError(ctx, 8, errors.New("movie failed"))
	telemetry.ObserveCatalogSync(ctx, time.Second, nil)
	telemetry.ObserveCatalogSync(ctx, time.Second, errors.New("sync failed"))
	telemetry.ObserveCatalog(ctx, []domain.Movie{{ID: 1, Year: 1972}, {ID: 2, Year: 2001}})
	telemetry.ObserveStandRequest(ctx, 7, 10*time.Millisecond, nil)
	telemetry.ObserveStandRequest(ctx, 99999, 10*time.Millisecond, domain.ErrNotFound)
	telemetry.ObserveStandRequest(ctx, 7, 10*time.Millisecond, domain.ErrUpstream)

	events := decodeLogs(t, logs.String())
	foundSearch := false
	foundMovie := false
	foundStandError := false
	for _, event := range events {
		if event["request_id"] != "req-telemetry" {
			t.Fatalf("event without request id: %+v", event)
		}
		switch event["msg"] {
		case "search":
			if event["query"] == "Solaris secret query" && event["results"] == float64(1) {
				foundSearch = true
			}
		case "movie_loaded":
			if event["title"] == "Apollo 18" && event["movie_id"] == float64(7) {
				foundMovie = true
			}
		case "stand_request":
			if event["result"] == "error" && event["level"] == "ERROR" {
				foundStandError = true
			}
		}
	}
	if !foundSearch || !foundMovie || !foundStandError {
		t.Fatalf("missing expected events: search=%v movie=%v standError=%v\n%s", foundSearch, foundMovie, foundStandError, logs.String())
	}

	body := metricsText(t, metrics)
	if strings.Contains(body, "Solaris secret query") || strings.Contains(body, "Apollo 18") {
		t.Fatalf("search text and movie data must stay in logs, not metric labels:\n%s", body)
	}
	for _, want := range []string{
		`movie_searches_total{result="empty"} 1`,
		`movie_searches_total{result="found"} 1`,
		`movies_loaded_total 1`,
		`movie_load_errors_total 1`,
		`stand_requests_total{result="not_found"} 1`,
		`stand_errors_total 1`,
		`movies_in_catalog 2`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("metrics missing %q:\n%s", want, body)
		}
	}
}

func TestUnaryServerInterceptor(t *testing.T) {
	var logs bytes.Buffer
	logger := NewLogger(&logs)
	metrics := NewMetrics()
	interceptor := UnaryServerInterceptor(logger, metrics)

	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs("x-request-id", "grpc-req-1"))
	resp, err := interceptor(ctx, "request", &grpc.UnaryServerInfo{FullMethod: "/movie.v1.MovieService/GetLastMovie"},
		func(ctx context.Context, req any) (any, error) {
			if RequestID(ctx) != "grpc-req-1" {
				t.Fatalf("unexpected request id in handler: %q", RequestID(ctx))
			}
			return "response", nil
		})
	if err != nil || resp != "response" {
		t.Fatalf("unexpected result: resp=%v err=%v", resp, err)
	}

	_, err = interceptor(context.Background(), "request", &grpc.UnaryServerInfo{FullMethod: "/movie.v1.MovieService/LoadMovies"},
		func(context.Context, any) (any, error) {
			return nil, errors.New("grpc failed")
		})
	if err == nil {
		t.Fatal("expected handler error")
	}

	events := decodeLogs(t, logs.String())
	if len(events) != 2 {
		t.Fatalf("expected 2 grpc logs, got %d: %s", len(events), logs.String())
	}
	if events[0]["msg"] != "grpc_request" || events[0]["request_id"] != "grpc-req-1" ||
		events[0]["code"] != "OK" || events[0]["method"] != "/movie.v1.MovieService/GetLastMovie" {
		t.Fatalf("unexpected success log: %+v", events[0])
	}
	if events[1]["level"] != "WARN" || events[1]["code"] != "Unknown" || events[1]["request_id"] == "" {
		t.Fatalf("unexpected error log: %+v", events[1])
	}

	body := metricsText(t, metrics)
	for _, want := range []string{
		`grpc_requests_total{code="OK",method="/movie.v1.MovieService/GetLastMovie"} 1`,
		`grpc_requests_total{code="Unknown",method="/movie.v1.MovieService/LoadMovies"} 1`,
		`grpc_errors_total{code="Unknown",method="/movie.v1.MovieService/LoadMovies"} 1`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("metrics missing %q:\n%s", want, body)
		}
	}
}

func TestLoggerForWithoutRequestID(t *testing.T) {
	if LoggerFor(context.Background(), nil) == nil {
		t.Fatal("expected fallback logger")
	}
	var logs bytes.Buffer
	logger := LoggerFor(context.Background(), slog.New(slog.NewJSONHandler(&logs, nil)))
	logger.Info("no request id")
	if strings.Contains(logs.String(), "request_id") {
		t.Fatalf("unexpected request id: %s", logs.String())
	}
}
