package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pedro/fintech/services/bnpl-engine/internal/handler"
	"github.com/pedro/fintech/services/bnpl-engine/internal/repository"
	"github.com/pedro/fintech/services/bnpl-engine/internal/service"
)

func main() {
	// Read config from environment variables — the 12-factor app way.
	// In production you'd use something like Viper or envconfig,
	// but for learning, env vars keep it simple and explicit.
	dbURL := getEnv("DATABASE_URL", "postgres://fintech:fintech_dev@localhost:5432/bnpl?sslmode=disable")
	port := getEnv("PORT", "8080")

	ctx := context.Background()

	// pgxpool manages a pool of database connections. It handles:
	// - Opening/closing connections as needed
	// - Reusing idle connections
	// - Health checking connections
	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	defer pool.Close()

	// Verify the connection actually works.
	if err := pool.Ping(ctx); err != nil {
		log.Fatalf("Failed to ping database: %v", err)
	}
	log.Println("Connected to database")

	// Wire up the dependency chain: Repository → Service → Handler
	// This is manual dependency injection — simple and explicit.
	repo := repository.New(pool)
	orderSvc := service.NewOrderService(repo)
	h := handler.New(orderSvc)

	// chi router setup
	r := chi.NewRouter()
	r.Use(middleware.Logger)    // Logs every request
	r.Use(middleware.Recoverer) // Catches panics, returns 500 instead of crashing
	r.Use(middleware.RequestID) // Adds X-Request-ID header for tracing

	// Health check endpoint — used by Docker, load balancers, k8s probes
	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"status":"ok"}`))
	})

	h.RegisterRoutes(r)

	// Graceful shutdown: when you hit Ctrl+C, the server finishes in-flight
	// requests before stopping, instead of dropping them mid-response.
	srv := &http.Server{
		Addr:    ":" + port,
		Handler: r,
	}

	go func() {
		log.Printf("BNPL Engine listening on :%s", port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Server error: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down server...")
	shutdownCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Fatalf("Server forced to shutdown: %v", err)
	}
	log.Println("Server stopped")
}

func getEnv(key, fallback string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return fallback
}
