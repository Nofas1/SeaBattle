package api

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	market "sea_battle/market/internal"
	"sea_battle/market/internal/auth"
)

type testRepository struct {
	availableListCalls int
	adminListCalls     int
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

func newTestHandler(t *testing.T) (*testRepository, http.Handler) {
	t.Helper()
	adminAuth, err := auth.NewAdminMiddleware("01234567890123456789012345678901", "admin")
	if err != nil {
		t.Fatal(err)
	}
	repo := &testRepository{}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return repo, NewHandler(repo, adminAuth, logger)
}
