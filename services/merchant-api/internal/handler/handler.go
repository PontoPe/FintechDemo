package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/pedro/fintech/services/merchant-api/internal/model"
	"github.com/pedro/fintech/services/merchant-api/internal/service"
)

// contextKey is a private type for context keys.
// Using a named type (not a raw string) prevents key collisions: another package
// could also store a "merchant_id" string in context, and they'd be different keys.
type contextKey string

const merchantIDKey contextKey = "merchant_id"

// authSvc is the interface the handler needs from the auth service.
// Narrow interfaces keep dependencies explicit and make testing trivial —
// a test can implement just these two methods instead of wiring a real service.
type authSvc interface {
	Login(ctx context.Context, req model.LoginRequest) (model.LoginResponse, error)
	ValidateToken(token string) (*service.MerchantClaims, error)
}

// dashboardRepo is the interface the handler needs from the repository.
type dashboardRepo interface {
	GetDashboardStats(ctx context.Context, merchantID uuid.UUID) (model.DashboardStats, error)
	GetTransactions(ctx context.Context, merchantID uuid.UUID, limit, offset int) ([]model.Transaction, error)
	GetTransactionDetail(ctx context.Context, orderID, merchantID uuid.UUID) (model.TransactionDetail, error)
}

// searchSvc is the interface the handler needs from the search service.
type searchSvc interface {
	Search(ctx context.Context, merchantID uuid.UUID, query string, limit, offset int) ([]model.Transaction, error)
}

type Handler struct {
	auth   authSvc
	repo   dashboardRepo
	search searchSvc
}

func New(auth authSvc, repo dashboardRepo, search searchSvc) *Handler {
	return &Handler{auth: auth, repo: repo, search: search}
}

func (h *Handler) RegisterRoutes(r chi.Router) {
	// Public — no JWT needed
	r.Post("/api/v1/auth/login", h.login)

	// Protected — JWT required. r.Group creates a sub-router where the middleware
	// only applies to routes defined inside it, not the entire router.
	r.Group(func(r chi.Router) {
		r.Use(h.requireAuth)
		r.Get("/api/v1/dashboard/stats", h.getStats)
		r.Get("/api/v1/dashboard/transactions", h.getTransactions)
		r.Get("/api/v1/dashboard/transactions/{id}", h.getTransactionDetail)
	})
}

// requireAuth is JWT middleware. It:
//  1. Reads the Authorization header ("Bearer <token>")
//  2. Validates the JWT signature and expiry
//  3. Injects the merchant ID into the request context
//  4. Calls the next handler — or returns 401 and stops
//
// Protected handlers never touch JWT directly — they call merchantIDFromCtx(ctx).
// This is a clean separation: auth concern lives here, business concern lives there.
func (h *Handler) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeader := r.Header.Get("Authorization")
		if authHeader == "" {
			writeError(w, http.StatusUnauthorized, "authorization header required")
			return
		}

		// Standard format: "Bearer eyJhbG..."
		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "bearer") {
			writeError(w, http.StatusUnauthorized, "authorization header must be: Bearer <token>")
			return
		}

		claims, err := h.auth.ValidateToken(parts[1])
		if err != nil {
			writeError(w, http.StatusUnauthorized, "invalid or expired token")
			return
		}

		ctx := context.WithValue(r.Context(), merchantIDKey, claims.MerchantID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func merchantIDFromCtx(ctx context.Context) uuid.UUID {
	id, _ := ctx.Value(merchantIDKey).(uuid.UUID)
	return id
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var req model.LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Email == "" || req.Password == "" {
		writeError(w, http.StatusBadRequest, "email and password are required")
		return
	}

	resp, err := h.auth.Login(r.Context(), req)
	if err != nil {
		// Always return 401 for failed logins, never 404 ("user not found").
		// Returning different errors for "email doesn't exist" vs "wrong password"
		// lets an attacker enumerate which emails are registered.
		writeError(w, http.StatusUnauthorized, "invalid email or password")
		return
	}

	writeJSON(w, http.StatusOK, resp)
}

func (h *Handler) getStats(w http.ResponseWriter, r *http.Request) {
	merchantID := merchantIDFromCtx(r.Context())

	stats, err := h.repo.GetDashboardStats(r.Context(), merchantID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to fetch stats")
		return
	}

	writeJSON(w, http.StatusOK, stats)
}

func (h *Handler) getTransactions(w http.ResponseWriter, r *http.Request) {
	merchantID := merchantIDFromCtx(r.Context())

	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}

	query := strings.TrimSpace(r.URL.Query().Get("q"))

	var (
		txs []model.Transaction
		err error
	)

	if query != "" {
		// Search path: delegate to Elasticsearch.
		// ES handles tokenization, fuzzy matching, and relevance scoring.
		txs, err = h.search.Search(r.Context(), merchantID, query, limit, offset)
	} else {
		// Default path: direct Postgres query.
		// Faster and simpler when we're just listing all transactions.
		txs, err = h.repo.GetTransactions(r.Context(), merchantID, limit, offset)
	}

	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to fetch transactions")
		return
	}

	// Return [] instead of null when there are no results.
	// null is valid JSON but surprising for clients that expect an array.
	if txs == nil {
		txs = []model.Transaction{}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"transactions": txs,
		"limit":        limit,
		"offset":       offset,
	})
}

func (h *Handler) getTransactionDetail(w http.ResponseWriter, r *http.Request) {
	merchantID := merchantIDFromCtx(r.Context())

	orderID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid order ID")
		return
	}

	detail, err := h.repo.GetTransactionDetail(r.Context(), orderID, merchantID)
	if err != nil {
		// 404 instead of 500 — the order might exist but belong to a different merchant.
		// Both "not found" and "not yours" return 404. Never say "that order exists
		// but isn't yours" — that leaks information.
		writeError(w, http.StatusNotFound, "transaction not found")
		return
	}

	writeJSON(w, http.StatusOK, detail)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
