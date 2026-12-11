package api

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	market "sea_battle/market/internal"
	"sea_battle/market/internal/auth"

	"github.com/golang-jwt/jwt/v5"
)

type testRepository struct {
	availableListCalls int
	adminListCalls     int
	resolvedUsername   string
	resolvedUserID     int64
	purchasedUserID    int64
	purchasedSkinID    int64
}

func (r *testRepository) CreateSkin(_ context.Context, _ market.NewSkin) (market.Skin, error) {
	return market.Skin{}, nil
}

func (r *testRepository) GetSkin(_ context.Context, _ int64) (market.Skin, error) {
	return market.Skin{}, nil
}

func (r *testRepository) ListAdminSkins(_ context.Context) ([]market.Skin, error) {
	r.adminListCalls++
	return []market.Skin{}, nil
}

func (r *testRepository) ListAvailableSkins(_ context.Context) ([]market.Skin, error) {
	r.availableListCalls++
	return []market.Skin{}, nil
}

func (r *testRepository) UpdateSkinPrice(_ context.Context, _, _ int64) (market.Skin, error) {
	return market.Skin{}, nil
}

func (r *testRepository) SetSkinAvailable(_ context.Context, _ int64, _ bool) error {
	return nil
}

func (r *testRepository) PurchaseSkin(_ context.Context, userID, skinID int64) error {
	r.purchasedUserID = userID
	r.purchasedSkinID = skinID
	return nil
}

func (r *testRepository) GetUserIDByName(_ context.Context, username string) (int64, error) {
	r.resolvedUsername = username
	r.resolvedUserID = 42
	return r.resolvedUserID, nil
}

func (r *testRepository) GetUserInventory(_ context.Context, _ int64) ([]market.Skin, error) {
	return []market.Skin{}, nil
}

func (r *testRepository) GetUserBalance(_ context.Context, _ int64) (int64, error) {
	return 125, nil
}

func (r *testRepository) GetUserTransactionHistory(_ context.Context, _ int64) ([]market.Purchase, error) {
	return []market.Purchase{}, nil
}

func TestPublicSkinListDoesNotRequireAuthentication(t *testing.T) {
	repo, handler := newTestHandler(t)
	request := httptest.NewRequest(http.MethodGet, "/skins", nil)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
	if repo.availableListCalls != 1 {
		t.Fatalf("available list calls = %d, want 1", repo.availableListCalls)
	}
	if strings.TrimSpace(response.Body.String()) != "[]" {
		t.Fatalf("body = %q, want []", response.Body.String())
	}
}

func TestAdminSkinListRequiresAuthentication(t *testing.T) {
	repo, handler := newTestHandler(t)
	request := httptest.NewRequest(http.MethodGet, "/admin/skins", nil)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusUnauthorized)
	}
	if repo.adminListCalls != 0 {
		t.Fatalf("admin list calls = %d, want 0", repo.adminListCalls)
	}
}

func TestUserBalanceRequiresAuthentication(t *testing.T) {
	_, handler := newTestHandler(t)
	request := httptest.NewRequest(http.MethodGet, "/me/balance", nil)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusUnauthorized)
	}
}

func TestUserBalanceUsesJWTSubjectToResolveUserID(t *testing.T) {
	repo, handler := newTestHandler(t)
	request := httptest.NewRequest(http.MethodGet, "/me/balance", nil)
	request.Header.Set("Authorization", "Bearer "+signedUserToken(t, "player"))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d: %s", response.Code, http.StatusOK, response.Body.String())
	}
	if repo.resolvedUsername != "player" {
		t.Fatalf("resolved username = %q, want player", repo.resolvedUsername)
	}

	var body map[string]int64
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body["balance"] != 125 {
		t.Fatalf("balance = %d, want 125", body["balance"])
	}
}

func TestPurchaseUsesAuthenticatedUserAndPathSkinID(t *testing.T) {
	repo, handler := newTestHandler(t)
	request := httptest.NewRequest(http.MethodPost, "/me/skins/7/purchase", nil)
	request.Header.Set("Authorization", "Bearer "+signedUserToken(t, "player"))
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d: %s", response.Code, http.StatusNoContent, response.Body.String())
	}
	if repo.purchasedUserID != 42 || repo.purchasedSkinID != 7 {
		t.Fatalf("purchase user/skin IDs = %d/%d, want 42/7", repo.purchasedUserID, repo.purchasedSkinID)
	}
}

func newTestHandler(t *testing.T) (*testRepository, http.Handler) {
	t.Helper()
	const secret = "01234567890123456789012345678901"
	adminAuth, err := auth.NewAdminMiddleware(secret, "admin")
	if err != nil {
		t.Fatal(err)
	}
	userAuth, err := auth.NewUserMiddleware(secret)
	if err != nil {
		t.Fatal(err)
	}
	repo := &testRepository{}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return repo, NewHandler(repo, userAuth, adminAuth, logger)
}

func signedUserToken(t *testing.T, username string) string {
	t.Helper()
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Issuer:    "sea_battle-proxy",
		Subject:   username,
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Minute)),
	})
	signed, err := token.SignedString([]byte("01234567890123456789012345678901"))
	if err != nil {
		t.Fatal(err)
	}
	return signed
}
