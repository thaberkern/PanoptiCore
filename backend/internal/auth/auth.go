package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"

	"github.com/panopticore/panopticore/backend/internal/domain"
)

type ctxKey struct{}

// Principal is the normalized authenticated identity independent of auth provider.
type Principal struct {
	UserID      domain.UserID `json:"user_id"`
	Email       string        `json:"email"`
	DisplayName string        `json:"display_name"`
	Roles       []domain.Role `json:"roles"`
	// MustChangePassword limits the session to changing the one-time password.
	MustChangePassword bool `json:"must_change_password,omitempty"`
}

// HasAnyRole returns true if the principal holds at least one of the required roles (Admin always passes).
func (p Principal) HasAnyRole(allowed ...domain.Role) bool {
	if slices.Contains(p.Roles, domain.RoleAdmin) {
		return true
	}
	for _, role := range allowed {
		if slices.Contains(p.Roles, role) {
			return true
		}
	}
	return false
}

// ContextWithPrincipal stores Principal metadata in the request context.
func ContextWithPrincipal(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, ctxKey{}, p)
}

// PrincipalFromContext retrieves the authenticated Principal if present.
func PrincipalFromContext(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(ctxKey{}).(Principal)
	return p, ok
}

// TokenPair holds access and refresh JWTs issued on login/refresh.
type TokenPair struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token"`
	ExpiresIn    int64     `json:"expires_in"`
	Principal    Principal `json:"principal"`
}

// Authenticator abstracts Phase 1 local JWT auth and Phase 2 Company IdP OIDC auth.
type Authenticator interface {
	ProviderName() string
	AuthenticateToken(ctx context.Context, rawToken string) (Principal, error)
	Login(ctx context.Context, email, password string) (TokenPair, error)
	Refresh(ctx context.Context, refreshToken string) (TokenPair, error)
}

// UserLookup fetches users by email or ID for local authentication.
type UserLookup interface {
	GetUserByEmail(ctx context.Context, email string) (domain.User, error)
	GetUserByID(ctx context.Context, id domain.UserID) (domain.User, error)
}

// TokenLookup validates Personal Access Tokens (PATs) by SHA-256 hash.
type TokenLookup interface {
	GetAPITokenByHash(ctx context.Context, tokenHash string) (domain.APIToken, error)
	TouchAPITokenLastUsed(ctx context.Context, id string) error
}

const PATPrefix = "pc_pat_"

// GeneratePAT creates a new Personal Access Token, returning (plaintext, prefix, sha256Hex).
func GeneratePAT() (plaintext, prefix, hash string, err error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", "", "", fmt.Errorf("generating random token: %w", err)
	}
	plaintext = PATPrefix + hex.EncodeToString(raw[:])
	prefix = plaintext[:15] + "..."
	hash = HashPAT(plaintext)
	return plaintext, prefix, hash, nil
}

// HashPAT computes the hex-encoded SHA-256 hash of a plaintext PAT.
func HashPAT(plaintext string) string {
	sum := sha256.Sum256([]byte(plaintext))
	return hex.EncodeToString(sum[:])
}

type jwtClaims struct {
	jwt.RegisteredClaims
	Email       string        `json:"email"`
	DisplayName string        `json:"display_name"`
	Roles       []domain.Role `json:"roles"`
	TokenType   string        `json:"token_type"`
	// SessionVersion must match the user, tokens issued before the claim existed count as 0.
	SessionVersion int `json:"session_version,omitempty"`
}

// LocalAuthenticator implements lean local user + JWT authentication.
type LocalAuthenticator struct {
	users      UserLookup
	secret     []byte
	accessTTL  time.Duration
	refreshTTL time.Duration
}

const DefaultDevSecret = "panopticore-dev-secret-change-in-production"

// ValidateProductionConfig enforces strong secrets when APP_ENV=production.
func ValidateProductionConfig(appEnv, jwtSecret, adminPassword string) error {
	if !strings.EqualFold(strings.TrimSpace(appEnv), "production") {
		return nil
	}
	if len(strings.TrimSpace(jwtSecret)) < 32 || jwtSecret == DefaultDevSecret {
		return fmt.Errorf("%w: JWT_SECRET must be at least 32 characters and non-default in production", domain.ErrValidation)
	}
	if strings.TrimSpace(adminPassword) == "" || adminPassword == "admin123" {
		return fmt.Errorf("%w: ADMIN_PASSWORD must be explicitly set and non-default in production", domain.ErrValidation)
	}
	return nil
}

// NewLocalAuthenticator creates a LocalAuthenticator with safe default TTLs.
func NewLocalAuthenticator(users UserLookup, secret string) *LocalAuthenticator {
	if secret == "" {
		secret = DefaultDevSecret
	}
	return &LocalAuthenticator{
		users:      users,
		secret:     []byte(secret),
		accessTTL:  1 * time.Hour,
		refreshTTL: 24 * time.Hour,
	}
}

func (a *LocalAuthenticator) ProviderName() string {
	return "local"
}

func (a *LocalAuthenticator) Login(ctx context.Context, email, password string) (TokenPair, error) {
	user, err := a.users.GetUserByEmail(ctx, strings.TrimSpace(strings.ToLower(email)))
	if errors.Is(err, domain.ErrNotFound) {
		_ = bcrypt.CompareHashAndPassword(dummyHash(), []byte(password))
		return TokenPair{}, domain.ErrUnauthorized
	}
	if err != nil {
		return TokenPair{}, fmt.Errorf("loading user: %w", err)
	}

	now := time.Now().UTC()
	expired := user.TempPasswordExpiresAt != nil && !user.TempPasswordExpiresAt.After(now)
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)) != nil || !user.IsActive || expired {
		return TokenPair{}, domain.ErrUnauthorized
	}
	if ps, ok := a.users.(passwordStore); ok {
		_ = ps.RecordUserLogin(ctx, user.ID, now)
	}
	return a.issueTokens(user)
}

func (a *LocalAuthenticator) Refresh(ctx context.Context, refreshToken string) (TokenPair, error) {
	claims, err := a.parseToken(refreshToken)
	if err != nil || claims.TokenType != "refresh" {
		return TokenPair{}, domain.ErrUnauthorized
	}

	user, err := a.sessionUser(ctx, claims)
	if err != nil {
		return TokenPair{}, err
	}
	return a.issueTokens(user)
}

// activeUser loads an active user. Failures of the store are not reported as ErrUnauthorized,
// so an outage does not sign users out.
func (a *LocalAuthenticator) activeUser(ctx context.Context, id domain.UserID) (domain.User, error) {
	user, err := a.users.GetUserByID(ctx, id)
	if errors.Is(err, domain.ErrNotFound) || (err == nil && !user.IsActive) {
		return domain.User{}, domain.ErrUnauthorized
	}
	if err != nil {
		return domain.User{}, fmt.Errorf("loading user: %w", err)
	}
	return user, nil
}

// sessionUser loads the user of a JWT and rejects sessions that were ended.
func (a *LocalAuthenticator) sessionUser(ctx context.Context, claims *jwtClaims) (domain.User, error) {
	user, err := a.activeUser(ctx, domain.UserID(claims.Subject))
	if err != nil {
		return domain.User{}, err
	}
	if user.SessionVersion != claims.SessionVersion {
		return domain.User{}, domain.ErrUnauthorized
	}
	return user, nil
}

func principalOf(user domain.User) Principal {
	return Principal{
		UserID:             user.ID,
		Email:              user.Email,
		DisplayName:        user.DisplayName,
		Roles:              user.Roles,
		MustChangePassword: user.MustChangePassword,
	}
}

// effectiveTokenRole limits a token to the current role of its owner.
func effectiveTokenRole(token, owner []domain.Role) []domain.Role {
	t, o := domain.HighestRole(token), domain.HighestRole(owner)
	if o.Rank() < t.Rank() {
		t = o
	}
	return []domain.Role{t}
}

func (a *LocalAuthenticator) AuthenticateToken(ctx context.Context, rawToken string) (Principal, error) {
	if strings.HasPrefix(rawToken, PATPrefix) {
		tl, ok := a.users.(TokenLookup)
		if !ok {
			return Principal{}, domain.ErrUnauthorized
		}
		tok, err := tl.GetAPITokenByHash(ctx, HashPAT(rawToken))
		if errors.Is(err, domain.ErrNotFound) {
			return Principal{}, domain.ErrUnauthorized
		}
		if err != nil {
			return Principal{}, err
		}
		if tok.RevokedAt != nil {
			return Principal{}, domain.ErrUnauthorized
		}
		if tok.ExpiresAt != nil && !tok.ExpiresAt.After(time.Now().UTC()) {
			return Principal{}, domain.ErrUnauthorized
		}
		user, err := a.activeUser(ctx, tok.OwnerUserID)
		if err != nil {
			return Principal{}, err
		}
		_ = tl.TouchAPITokenLastUsed(ctx, tok.ID)
		return Principal{
			UserID:      user.ID,
			Email:       user.Email,
			DisplayName: user.DisplayName,
			Roles:       effectiveTokenRole(tok.Roles, user.Roles),
		}, nil
	}

	claims, err := a.parseToken(rawToken)
	if err != nil || claims.TokenType != "access" {
		return Principal{}, domain.ErrUnauthorized
	}

	user, err := a.sessionUser(ctx, claims)
	if err != nil {
		return Principal{}, err
	}
	return principalOf(user), nil
}

func (a *LocalAuthenticator) issueTokens(user domain.User) (TokenPair, error) {
	p := principalOf(user)
	now := time.Now().UTC()

	accessClaims := jwtClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   string(p.UserID),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(a.accessTTL)),
			Issuer:    "panopticore-local",
		},
		Email:       p.Email,
		DisplayName: p.DisplayName,
		Roles:       p.Roles,
		TokenType:   "access",

		SessionVersion: user.SessionVersion,
	}
	accessStr, err := jwt.NewWithClaims(jwt.SigningMethodHS256, accessClaims).SignedString(a.secret)
	if err != nil {
		return TokenPair{}, fmt.Errorf("signing access token: %w", err)
	}

	refreshClaims := jwtClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   string(p.UserID),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(a.refreshTTL)),
			Issuer:    "panopticore-local",
		},
		TokenType:      "refresh",
		SessionVersion: user.SessionVersion,
	}
	refreshStr, err := jwt.NewWithClaims(jwt.SigningMethodHS256, refreshClaims).SignedString(a.secret)
	if err != nil {
		return TokenPair{}, fmt.Errorf("signing refresh token: %w", err)
	}

	return TokenPair{
		AccessToken:  accessStr,
		RefreshToken: refreshStr,
		ExpiresIn:    int64(a.accessTTL.Seconds()),
		Principal:    p,
	}, nil
}

func (a *LocalAuthenticator) parseToken(rawToken string) (*jwtClaims, error) {
	var claims jwtClaims
	parsed, err := jwt.ParseWithClaims(rawToken, &claims, func(token *jwt.Token) (any, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("unexpected signing method")
		}
		return a.secret, nil
	})
	if err != nil || !parsed.Valid {
		return nil, domain.ErrUnauthorized
	}
	return &claims, nil
}

// HashPassword hashes a plaintext password with bcrypt.
func HashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", fmt.Errorf("hashing password: %w", err)
	}
	return string(hash), nil
}

func writeAuthProblem(w http.ResponseWriter, status int, code, title, detail string) {
	reqID := w.Header().Get("X-Request-Id")
	w.Header().Set("Content-Type", "application/problem+json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"type":       "https://panopticore.io/problems/" + strings.ToLower(strings.ReplaceAll(code, "_", "-")),
		"title":      title,
		"status":     status,
		"detail":     detail,
		"code":       code,
		"request_id": reqID,
	})
}

// RequireAuth validates Bearer JWTs / PATs and injects Principal into request context.
// Users with a one-time password are rejected until they have set their own.
func RequireAuth(authenticator Authenticator, next http.Handler) http.Handler {
	return RequireAuthAllowPending(authenticator, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if p, ok := PrincipalFromContext(r.Context()); ok && p.MustChangePassword {
			writeAuthProblem(w, http.StatusForbidden, "PASSWORD_CHANGE_REQUIRED", "Password Change Required", "set your own password first")
			return
		}
		next.ServeHTTP(w, r)
	}))
}

// RequireAuthAllowPending is RequireAuth for the endpoints needed to replace a one-time password.
func RequireAuthAllowPending(authenticator Authenticator, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := r.Header.Get("Authorization")
		if !strings.HasPrefix(header, "Bearer ") {
			writeAuthProblem(w, http.StatusUnauthorized, "UNAUTHORIZED", "Unauthorized", "missing bearer token")
			return
		}
		token := strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
		principal, err := authenticator.AuthenticateToken(r.Context(), token)
		if err != nil && !errors.Is(err, domain.ErrUnauthorized) {
			writeAuthProblem(w, http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "Service Unavailable", "authentication is temporarily unavailable")
			return
		}
		if err != nil {
			writeAuthProblem(w, http.StatusUnauthorized, "UNAUTHORIZED", "Unauthorized", "invalid or expired token")
			return
		}
		next.ServeHTTP(w, r.WithContext(ContextWithPrincipal(r.Context(), principal)))
	})
}

// RequireRole enforces RBAC roles on an already-authenticated request.
func RequireRole(allowed []domain.Role, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		principal, ok := PrincipalFromContext(r.Context())
		if !ok {
			writeAuthProblem(w, http.StatusUnauthorized, "UNAUTHORIZED", "Unauthorized", "unauthorized")
			return
		}
		if !principal.HasAnyRole(allowed...) {
			writeAuthProblem(w, http.StatusForbidden, "FORBIDDEN", "Forbidden", "insufficient permissions")
			return
		}
		next.ServeHTTP(w, r)
	})
}
