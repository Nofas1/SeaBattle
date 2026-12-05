package auth

import (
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

// NewAdminMiddleware validates the JWT secret and parses the administrator allowlist.
func NewAdminMiddleware(secret, adminUsers string) (*AdminMiddleware, error) {
	if len(secret) < 32 {
		return nil, errors.New("JWT_SECRET must be at least 32 bytes long")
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

// Wrap requires a valid proxy JWT whose subject is in the administrator allowlist.
func (m *AdminMiddleware) Wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tokenString, ok := bearerToken(r.Header.Get("Authorization"))
		if !ok {
			http.Error(w, "valid bearer token required", http.StatusUnauthorized)
			return
		}

		username, err := m.verify(tokenString)
		if err != nil {
			http.Error(w, "invalid or expired token", http.StatusUnauthorized)
			return
		}
		if _, ok := m.users[username]; !ok {
			http.Error(w, "administrator access required", http.StatusForbidden)
			return
		}

		next.ServeHTTP(w, r)
	})
}

func (m *AdminMiddleware) verify(tokenString string) (string, error) {
	claims := jwt.RegisteredClaims{}
	token, err := jwt.ParseWithClaims(tokenString, &claims, func(token *jwt.Token) (any, error) {
		if token.Method != jwt.SigningMethodHS256 {
			return nil, errors.New("unexpected signing method")
		}
		return m.secret, nil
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
