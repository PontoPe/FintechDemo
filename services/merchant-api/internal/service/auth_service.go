package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"github.com/pedro/fintech/services/merchant-api/internal/model"
)

var ErrInvalidCredentials = errors.New("invalid email or password")

// MerchantClaims is the payload we embed inside the JWT.
// jwt.RegisteredClaims handles standard fields: ExpiresAt, IssuedAt, Issuer, etc.
// We add MerchantID, Name, and Email so every protected handler knows who is
// making the request without a database lookup.
//
// This is the key tradeoff of JWTs vs sessions:
//   - Sessions: tiny cookie, server does DB lookup on every request to get identity.
//   - JWTs: larger token, server verifies the cryptographic signature and reads
//     identity directly from the token. No DB lookup. Stateless.
//
// Downside: you can't invalidate a JWT before it expires. If a merchant's
// account is compromised, you can't "log them out" — the token is valid until
// ExpiresAt. Solutions (token blocklist, short TTL + refresh tokens) exist but
// add complexity. For this project, 24-hour TTL is an acceptable tradeoff.
type MerchantClaims struct {
	MerchantID uuid.UUID `json:"merchant_id"`
	Name       string    `json:"name"`
	Email      string    `json:"email"`
	jwt.RegisteredClaims
}

// merchantRepo is the subset of the repository the auth service needs.
// Defining a narrow interface (not the full Repository struct) is idiomatic Go:
// accept interfaces, return concrete types. This also makes testing easy —
// you can pass a mock that only implements GetMerchantByEmail.
type merchantRepo interface {
	GetMerchantByEmail(ctx context.Context, email string) (model.Merchant, error)
}

type AuthService struct {
	repo      merchantRepo
	jwtSecret []byte
	tokenTTL  time.Duration
}

func NewAuthService(repo merchantRepo, jwtSecret string) *AuthService {
	return &AuthService{
		repo:      repo,
		jwtSecret: []byte(jwtSecret),
		tokenTTL:  24 * time.Hour,
	}
}

func (s *AuthService) Login(ctx context.Context, req model.LoginRequest) (model.LoginResponse, error) {
	// Step 1: look up the merchant by email.
	merchant, err := s.repo.GetMerchantByEmail(ctx, req.Email)
	if err != nil {
		// Intentionally return the same error whether the email doesn't exist
		// or the password is wrong. Differentiating them ("no such user" vs
		// "wrong password") leaks information — an attacker can enumerate valid
		// email addresses by watching which error they get.
		return model.LoginResponse{}, ErrInvalidCredentials
	}

	// Step 2: verify the submitted password against the stored bcrypt hash.
	//
	// Why bcrypt and not SHA-256 or MD5?
	// MD5/SHA are fast — a GPU can compute billions per second. If your database
	// leaks, an attacker can brute-force every common password in minutes.
	// Bcrypt is intentionally slow (cost factor 10 = ~100ms per hash). That same
	// GPU now takes years to brute-force your password database.
	//
	// bcrypt.CompareHashAndPassword is also constant-time: it always takes the
	// same amount of work regardless of how many characters match. This prevents
	// timing attacks where an attacker measures response time to learn partial info.
	if err := bcrypt.CompareHashAndPassword([]byte(merchant.PasswordHash), []byte(req.Password)); err != nil {
		return model.LoginResponse{}, ErrInvalidCredentials
	}

	// Step 3: build and sign the JWT.
	expiresAt := time.Now().UTC().Add(s.tokenTTL)
	claims := MerchantClaims{
		MerchantID: merchant.ID,
		Name:       merchant.Name,
		Email:      merchant.Email,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(expiresAt),
			IssuedAt:  jwt.NewNumericDate(time.Now().UTC()),
			Issuer:    "merchant-api",
		},
	}

	// HS256 = HMAC-SHA256. We sign with a symmetric secret (both sign and verify
	// use the same key). The alternative is RS256 (asymmetric: sign with private
	// key, verify with public key) — useful when multiple services verify tokens
	// without needing the signing secret. For two services sharing a secret, HS256
	// is simpler and perfectly fine.
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString(s.jwtSecret)
	if err != nil {
		return model.LoginResponse{}, fmt.Errorf("sign token: %w", err)
	}

	return model.LoginResponse{
		Token:      signed,
		MerchantID: merchant.ID,
		Name:       merchant.Name,
		ExpiresAt:  expiresAt,
	}, nil
}

// ValidateToken parses and cryptographically verifies a JWT string.
// Returns the claims if valid, an error if the token is expired, malformed, or tampered.
func (s *AuthService) ValidateToken(tokenString string) (*MerchantClaims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &MerchantClaims{}, func(token *jwt.Token) (interface{}, error) {
		// IMPORTANT: always verify the signing algorithm.
		// The "alg:none" attack (CVE-2015-9235) works like this: an attacker crafts
		// a token with "alg": "none" in the header, which some libraries accept as
		// "no signature required". If we don't check the algorithm, we'd verify
		// nothing. By asserting *jwt.SigningMethodHMAC here, we reject any token
		// that wasn't signed with HS256/HS384/HS512.
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return s.jwtSecret, nil
	})
	if err != nil {
		return nil, ErrInvalidCredentials
	}

	claims, ok := token.Claims.(*MerchantClaims)
	if !ok || !token.Valid {
		return nil, ErrInvalidCredentials
	}

	return claims, nil
}
