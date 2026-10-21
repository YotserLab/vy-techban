package platform

import (
	"context"
	"log/slog"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
)

// InitTracing configures the global tracer provider with an OTLP gRPC
// exporter pointed at OTEL_EXPORTER_OTLP_ENDPOINT (default: collector on
// localhost:4317). Returns a shutdown func. When OTEL_ENABLED=false the
// global no-op provider stays and this is a cheap no-op.
func InitTracing(ctx context.Context, service, ver string, log *slog.Logger) (func(context.Context) error, error) {
	if Env("OTEL_ENABLED", "true") == "false" {
		return func(context.Context) error { return nil }, nil
	}
	exp, err := otlptracegrpc.New(ctx,
		otlptracegrpc.WithEndpoint(Env("OTEL_EXPORTER_OTLP_ENDPOINT", "localhost:4317")),
		otlptracegrpc.WithInsecure(),
	)
	if err != nil {
		log.Warn("otel exporter unavailable, tracing disabled", "err", err)
		return func(context.Context) error { return nil }, nil
	}
	// NewSchemaless avoids SchemaURL conflicts with resource.Default(),
	// whose semconv version tracks the SDK release.
	res, err := resource.Merge(
		resource.Default(),
		resource.NewSchemaless(
			semconv.ServiceName(service),
			semconv.ServiceVersion(ver),
		),
	)
	if err != nil {
		return nil, err
	}
	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exp),
		sdktrace.WithResource(res),
		sdktrace.WithSampler(sdktrace.ParentBased(sdktrace.TraceIDRatioBased(1.0))),
	)
	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))
	return tp.Shutdown, nil
}
