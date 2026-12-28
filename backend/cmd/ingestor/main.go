package main

import (
	"context"
	"errors"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"time"

	api "github.com/Git-paradox/LapseSense/backend/internal/api"
	"github.com/Git-paradox/LapseSense/backend/internal/tracing"
	mqttconsumer "github.com/Git-paradox/LapseSense/backend/internal/mqtt"
	"github.com/Git-paradox/LapseSense/backend/internal/storage"
)

func envOrDefault(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})))
	traceShutdown, err := tracing.Init(context.Background(), envOrDefault("OTEL_SERVICE_NAME", "lapsesense-backend"), os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT"))
	if err != nil {
		log.Fatalf("configure distributed tracing: %v", err)
	}
	defer func() {
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer shutdownCancel()
		if err := traceShutdown(shutdownCtx); err != nil {
			slog.Error("trace_provider_shutdown_failed", "error", err)
		}
	}()
	authMiddleware, err := api.NewAuthMiddleware(os.Getenv("OPERATOR_API_KEY"), os.Getenv("ANALYTICS_API_KEY"))
	if err != nil {
		log.Fatalf("configure API authentication: %v", err)
	}
	requestsPerMinute, err := strconv.Atoi(envOrDefault("API_RATE_LIMIT_PER_MINUTE", "120"))
	if err != nil {
		log.Fatalf("configure API rate limit: %v", err)
	}
	requestBurst, err := strconv.Atoi(envOrDefault("API_RATE_LIMIT_BURST", "30"))
	if err != nil {
		log.Fatalf("configure API rate limit burst: %v", err)
	}
	rateLimitMiddleware, err := api.NewRateLimitMiddleware(requestsPerMinute, requestBurst)
	if err != nil {
		log.Fatalf("configure API rate limiting: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	databaseURL := envOrDefault(
		"DATABASE_URL",
		"postgres://lapsesense:lapsesense_dev_only@127.0.0.1:5432/lapsesense?sslmode=disable",
	)
	store, err := storage.New(ctx, databaseURL)
	if err != nil {
		log.Fatalf("connect to PostgreSQL: %v", err)
	}
	defer store.Close()

	brokerURL := envOrDefault("MQTT_BROKER_URL", "tcp://127.0.0.1:1883")
	topic := envOrDefault("MQTT_TOPIC", mqttconsumer.DefaultTopic)
	clientID := envOrDefault("MQTT_CLIENT_ID", "lapsesense-go-ingestor")

	stream := api.NewStreamHub()
	consumer, err := mqttconsumer.NewConsumer(brokerURL, clientID, topic, store, stream.Publish)
	if err != nil {
		log.Fatalf("configure MQTT consumer: %v", err)
	}
	if err := consumer.Connect(); err != nil {
		log.Fatalf("connect to MQTT broker: %v", err)
	}
	defer consumer.Close()

	httpAddress := envOrDefault("HTTP_ADDR", "127.0.0.1:8080")
	server := &http.Server{
		Addr:              httpAddress,
		Handler: otelhttp.NewHandler(
			api.WithRequestID(api.WithRequestLogging(slog.Default(), api.WithRequestMetrics(api.WithDashboardCORS(rateLimitMiddleware(authMiddleware(api.NewHandler(store, stream))))))),
			"lapsesense.http",
			otelhttp.WithSpanNameFormatter(func(_ string, r *http.Request) string { return r.Method }),
			otelhttp.WithFilter(func(r *http.Request) bool { return r.URL.Path != "/metrics" && r.URL.Path != "/healthz" && r.URL.Path != "/readyz" }),
		),
		ReadHeaderTimeout: 5 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
	serverErrors := make(chan error, 1)
	go func() {
		slog.Info("http_server_listening", "address", httpAddress)
		serverErrors <- server.ListenAndServe()
	}()

	slog.Info("ingestion_service_started", "broker", brokerURL, "topic", topic)
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	select {
	case <-stop:
		slog.Info("shutdown_signal_received")
	case err := <-serverErrors:
		if !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("HTTP server failed: %v", err)
		}
	}

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		slog.Error("http_server_shutdown_failed", "error", err)
	}
}
