package observability

import (
	"context"
	"log/slog"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func UnaryServerInterceptor(logger *slog.Logger, metrics *Metrics) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp any, err error) {
		id := ""
		if md, ok := metadata.FromIncomingContext(ctx); ok {
			if values := md.Get("x-request-id"); len(values) > 0 {
				id = CleanRequestID(values[0])
			}
		}
		if id == "" {
			id = NewRequestID()
		}
		ctx = WithRequestID(ctx, id)
		_ = grpc.SetHeader(ctx, metadata.Pairs("x-request-id", id))

		start := time.Now()
		defer func() {
			duration := time.Since(start)
			code := status.Code(err).String()
			metrics.ObserveGRPC(info.FullMethod, code, duration)

			log := LoggerFor(ctx, logger)
			attrs := []any{
				"method", info.FullMethod,
				"code", code,
				"duration_ms", duration.Seconds() * 1000,
			}
			if err != nil {
				attrs = append(attrs, "error", err.Error())
				log.WarnContext(ctx, "grpc_request", attrs...)
				return
			}
			log.InfoContext(ctx, "grpc_request", attrs...)
		}()

		return handler(ctx, req)
	}
}
