package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/elastic/go-elasticsearch/v8"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/pedro/fintech/services/merchant-api/internal/handler"
	"github.com/pedro/fintech/services/merchant-api/internal/repository"
	"github.com/pedro/fintech/services/merchant-api/internal/service"
)

func main() {
	dbURL := getEnv("DATABASE_URL", "postgres://fintech:fintech_dev@localhost:5432/bnpl?sslmode=disable")
	esURL := getEnv("ELASTICSEARCH_URL", "http://localhost:9200")
	// JWT_SECRET must be a long random string in production.
	// In dev, a short string is fine — the token is only as secure as its secret.
	jwtSecret := getEnv("JWT_SECRET", "dev-secret-change-in-production-please")
	port := getEnv("PORT", "8081")

	ctx := context.Background()

	// --- Postgres ---
	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		log.Fatalf("Failed to create DB pool: %v", err)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		log.Fatalf("Failed to ping database: %v", err)
	}
	log.Println("Connected to Postgres")

	// --- Elasticsearch ---
	esCfg := elasticsearch.Config{
		Addresses: []string{esURL},
	}
	esClient, err := elasticsearch.NewClient(esCfg)
	if err != nil {
		log.Fatalf("Failed to create Elasticsearch client: %v", err)
	}
	// Verify ES is reachable.
	info, err := esClient.Info()
	if err != nil {
		log.Fatalf("Failed to connect to Elasticsearch: %v", err)
	}
	defer info.Body.Close()
	log.Println("Connected to Elasticsearch")

	// --- Wire up the dependency chain ---
	repo := repository.New(pool)
	authSvc := service.NewAuthService(repo, jwtSecret)
	searchSvc := service.NewSearchService(esClient)

	// Ensure the ES index exists with the correct mapping.
	// If the index already exists, this is a no-op.
	if err := searchSvc.EnsureIndex(ctx); err != nil {
		log.Fatalf("Failed to ensure Elasticsearch index: %v", err)
	}
	log.Println("Elasticsearch index ready")

	// Sync all existing transactions from Postgres into Elasticsearch.
	// This runs in the background so the server starts accepting requests immediately.
	// Why background? ES sync is non-critical for the API to function — if it fails,
	// search returns empty results but the rest of the dashboard still works.
	go func() {
		if err := syncTransactions(ctx, repo, searchSvc); err != nil {
			log.Printf("Warning: initial ES sync failed: %v", err)
		} else {
			log.Println("Elasticsearch sync complete")
		}
	}()

	// --- HTTP server ---
	h := handler.New(authSvc, repo, searchSvc)

	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(middleware.RequestID)

	// CORS middleware for the React frontend (Phase 3).
	// In production, replace "*" with your actual frontend domain.
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Access-Control-Allow-Origin", getEnv("CORS_ORIGIN", "http://localhost:5173"))
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	})

	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"status":"ok","service":"merchant-api"}`))
	})

	h.RegisterRoutes(r)

	srv := &http.Server{
		Addr:    ":" + port,
		Handler: r,
	}

	go func() {
		log.Printf("Merchant API listening on :%s", port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Server error: %v", err)
		}
	}()

	// Graceful shutdown: wait for SIGINT or SIGTERM, then drain in-flight requests.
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

// syncTransactions reads all orders from Postgres and indexes them into Elasticsearch.
// This is idempotent — re-running it updates existing documents (upsert by order ID).
func syncTransactions(ctx context.Context, repo *repository.Repository, searchSvc *service.SearchService) error {
	txs, err := repo.GetAllTransactions(ctx)
	if err != nil {
		return fmt.Errorf("fetch transactions for sync: %w", err)
	}

	for _, tx := range txs {
		if err := searchSvc.IndexTransaction(ctx, tx); err != nil {
			// Log but continue — one failed document shouldn't abort the whole sync.
			log.Printf("Warning: failed to index transaction %s: %v", tx.ID, err)
		}
	}

	log.Printf("Synced %d transactions to Elasticsearch", len(txs))
	return nil
}

func getEnv(key, fallback string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return fallback
}
