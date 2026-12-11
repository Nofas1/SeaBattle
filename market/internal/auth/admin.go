package auth

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/golang-jwt/jwt/v5"
)

const proxyIssuer = "sea_battle-proxy"

// AdminMiddleware authorizes requests from users listed in MARKET_ADMIN_USERS.
type AdminMiddleware struct {
	secret []byte
	users  map[string]struct{}
}

// UserMiddleware authenticates any valid JWT issued by the proxy.
type UserMiddleware struct {
	secret []byte
}

type usernameContextKey struct{}

// NewAdminMiddleware validates the JWT secret and parses the administrator allowlist.
func NewAdminMiddleware(secret, adminUsers string) (*AdminMiddleware, error) {
	if err := validateSecret(secret); err != nil {
		return nil, err
	}

	users := make(map[string]struct{})
	for _, name := range strings.Split(adminUsers, ",") {
		if name = strings.TrimSpace(name); name != "" {
			users[name] = struct{}{}
		}
	}
	if len(users) == 0 {
		return nil, errors.New("MARKET_ADMIN_USERS must contain at least one username")
	}

	return &AdminMiddleware{secret: []byte(secret), users: users}, nil
}

// NewUserMiddleware creates middleware for authenticated user routes.
func NewUserMiddleware(secret string) (*UserMiddleware, error) {
	if err := validateSecret(secret); err != nil {
		return nil, err
	}
	return &UserMiddleware{secret: []byte(secret)}, nil
}

func validateSecret(secret string) error {
	if len(secret) < 32 {
		return errors.New("JWT_SECRET must be at least 32 bytes long")
	}
	return nil
}

// Wrap requires a valid proxy JWT whose subject is in the administrator allowlist.
func (m *AdminMiddleware) Wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tokenString, ok := bearerToken(r.Header.Get("Authorization"))
		if !ok {
			http.Error(w, "valid bearer token required", http.StatusUnauthorized)
			return
		}

		username, err := verifyToken(m.secret, tokenString)
		if err != nil {
			http.Error(w, "invalid or expired token", http.StatusUnauthorized)
			return
		}
		if _, ok := m.users[username]; !ok {
			http.Error(w, "administrator access required", http.StatusForbidden)
			return
		}

		next.ServeHTTP(w, withUsername(r, username))
	})
}

// Wrap requires a valid proxy JWT and makes its subject available to the handler.
func (m *UserMiddleware) Wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tokenString, ok := bearerToken(r.Header.Get("Authorization"))
		if !ok {
			http.Error(w, "valid bearer token required", http.StatusUnauthorized)
			return
		}

		username, err := verifyToken(m.secret, tokenString)
		if err != nil {
			http.Error(w, "invalid or expired token", http.StatusUnauthorized)
			return
		}

		next.ServeHTTP(w, withUsername(r, username))
	})
}

// UsernameFromContext returns the authenticated JWT subject.
func UsernameFromContext(ctx context.Context) (string, bool) {
	username, ok := ctx.Value(usernameContextKey{}).(string)
	return username, ok
}

func withUsername(r *http.Request, username string) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), usernameContextKey{}, username))
}

func verifyToken(secret []byte, tokenString string) (string, error) {
	claims := jwt.RegisteredClaims{}
	token, err := jwt.ParseWithClaims(tokenString, &claims, func(token *jwt.Token) (any, error) {
		if token.Method != jwt.SigningMethodHS256 {
			return nil, errors.New("unexpected signing method")
		}
		return secret, nil
	},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(proxyIssuer),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		return "", err
	}
	if !token.Valid || claims.Subject == "" {
		return "", errors.New("invalid token claims")
	}
	return claims.Subject, nil
}

func bearerToken(header string) (string, bool) {
	parts := strings.Fields(header)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return "", false
	}
	return parts[1], true
}
