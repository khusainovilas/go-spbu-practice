package observability

import (
	"log/slog"
	"net/http"
	"time"
)

type statusRecorder struct {
	http.ResponseWriter
	status int
	wrote  bool
}

func (r *statusRecorder) WriteHeader(status int) {
	if r.wrote {
		return
	}
	r.status = status
	r.wrote = true
	r.ResponseWriter.WriteHeader(status)
}

func (r *statusRecorder) Write(body []byte) (int, error) {
	if !r.wrote {
		r.WriteHeader(http.StatusOK)
	}
	return r.ResponseWriter.Write(body)
}

func (r *statusRecorder) Flush() {
	if flusher, ok := r.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

func (r *statusRecorder) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}

func HTTPMiddleware(logger *slog.Logger, metrics *Metrics) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id := CleanRequestID(r.Header.Get("X-Request-ID"))
			if id == "" {
				id = NewRequestID()
			}
			ctx := WithRequestID(r.Context(), id)
			w.Header().Set("X-Request-ID", id)

			rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
			start := time.Now()
			next.ServeHTTP(rec, r.WithContext(ctx))
			duration := time.Since(start)

			path := r.URL.Path
			metrics.ObserveHTTP(r.Method, path, rec.status, duration)
			log := LoggerFor(ctx, logger)
			attrs := []any{
				"method", r.Method,
				"path", path,
				"status", rec.status,
				"duration_ms", duration.Seconds() * 1000,
			}
			if rec.status >= http.StatusBadRequest {
				log.WarnContext(ctx, "http_request", attrs...)
				return
			}
			log.InfoContext(ctx, "http_request", attrs...)
		})
	}
}
