package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	market "sea_battle/market/internal"
	"sea_battle/market/internal/auth"
)

type Handler struct {
	repo   market.Repo
	logger *slog.Logger
}

type updatePriceRequest struct {
	Price int64 `json:"price"`
}

type updateAvailabilityRequest struct {
	IsAvailable *bool `json:"is_available"`
}

// NewHandler registers public, authenticated-user, and administrator endpoints.
func NewHandler(
	repo market.Repo,
	userAuth *auth.UserMiddleware,
	adminAuth *auth.AdminMiddleware,
	logger *slog.Logger,
) http.Handler {
	h := &Handler{repo: repo, logger: logger}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", h.health)
	mux.HandleFunc("GET /skins", h.listAvailableSkins)
	mux.Handle("POST /me/skins/{id}/purchase", userAuth.Wrap(http.HandlerFunc(h.purchaseSkin)))
	mux.Handle("GET /me/balance", userAuth.Wrap(http.HandlerFunc(h.getUserBalance)))
	mux.Handle("GET /me/inventory", userAuth.Wrap(http.HandlerFunc(h.getUserInventory)))
	mux.Handle("GET /me/purchases", userAuth.Wrap(http.HandlerFunc(h.getUserTransactionHistory)))
	mux.Handle("GET /admin/skins", adminAuth.Wrap(http.HandlerFunc(h.listAdminSkins)))
	mux.Handle("POST /admin/skins", adminAuth.Wrap(http.HandlerFunc(h.createSkin)))
	mux.Handle("PATCH /admin/skins/{id}/price", adminAuth.Wrap(http.HandlerFunc(h.updateSkinPrice)))
	mux.Handle("PATCH /admin/skins/{id}/availability", adminAuth.Wrap(http.HandlerFunc(h.updateSkinAvailability)))
	mux.Handle("DELETE /admin/skins/{id}", adminAuth.Wrap(http.HandlerFunc(h.removeSkin)))

	return mux
}

func (h *Handler) health(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) listAvailableSkins(w http.ResponseWriter, r *http.Request) {
	skins, err := h.repo.ListAvailableSkins(r.Context())
	if err != nil {
		h.writeRepositoryError(w, err)
		return
	}
	h.writeJSON(w, http.StatusOK, skins)
}

func (h *Handler) listAdminSkins(w http.ResponseWriter, r *http.Request) {
	skins, err := h.repo.ListAdminSkins(r.Context())
	if err != nil {
		h.writeRepositoryError(w, err)
		return
	}
	h.writeJSON(w, http.StatusOK, skins)
}

func (h *Handler) createSkin(w http.ResponseWriter, r *http.Request) {
	var input market.NewSkin
	if err := decodeJSON(w, r, &input); err != nil {
		h.writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	input.Code = strings.TrimSpace(input.Code)
	input.Name = strings.TrimSpace(input.Name)
	input.BackgroundImage = strings.TrimSpace(input.BackgroundImage)
	if input.Code == "" || input.Name == "" || input.BackgroundImage == "" {
		h.writeError(w, http.StatusBadRequest, "code, name, and background_image are required")
		return
	}
	if input.Price < 0 {
		h.writeError(w, http.StatusBadRequest, market.ErrInvalidPrice.Error())
		return
	}

	skin, err := h.repo.CreateSkin(r.Context(), input)
	if err != nil {
		h.writeRepositoryError(w, err)
		return
	}
	h.writeJSON(w, http.StatusCreated, skin)
}

func (h *Handler) updateSkinPrice(w http.ResponseWriter, r *http.Request) {
	id, ok := h.skinID(w, r)
	if !ok {
		return
	}

	var input updatePriceRequest
	if err := decodeJSON(w, r, &input); err != nil {
		h.writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if input.Price < 0 {
		h.writeError(w, http.StatusBadRequest, market.ErrInvalidPrice.Error())
		return
	}

	skin, err := h.repo.UpdateSkinPrice(r.Context(), id, input.Price)
	if err != nil {
		h.writeRepositoryError(w, err)
		return
	}
	h.writeJSON(w, http.StatusOK, skin)
}

func (h *Handler) updateSkinAvailability(w http.ResponseWriter, r *http.Request) {
	id, ok := h.skinID(w, r)
	if !ok {
		return
	}

	var input updateAvailabilityRequest
	if err := decodeJSON(w, r, &input); err != nil {
		h.writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	if input.IsAvailable == nil {
		h.writeError(w, http.StatusBadRequest, "is_available is required")
		return
	}
	if err := h.repo.SetSkinAvailable(r.Context(), id, *input.IsAvailable); err != nil {
		h.writeRepositoryError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) removeSkin(w http.ResponseWriter, r *http.Request) {
	id, ok := h.skinID(w, r)
	if !ok {
		return
	}
	if err := h.repo.SetSkinAvailable(r.Context(), id, false); err != nil {
		h.writeRepositoryError(w, err)
		return
	}
	// Keep the row for catalog history; removal only disables sales.
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) purchaseSkin(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.currentUserID(w, r)
	if !ok {
		return
	}
	skinID, ok := h.skinID(w, r)
	if !ok {
		return
	}

	if err := h.repo.PurchaseSkin(r.Context(), userID, skinID); err != nil {
		switch {
		case errors.Is(err, market.ErrSkinNotFound):
			h.writeError(w, http.StatusNotFound, "skin not found")
		case errors.Is(err, market.ErrUserNotFound):
			h.writeError(w, http.StatusNotFound, "user not found")
		case errors.Is(err, market.ErrSkinUnavailable):
			h.writeError(w, http.StatusConflict, "skin is not available for purchase")
		case errors.Is(err, market.ErrSkinAlreadyOwned):
			h.writeError(w, http.StatusConflict, "skin is already owned")
		case errors.Is(err, market.ErrInsufficientFunds):
			h.writeError(w, http.StatusConflict, "insufficient funds")
		default:
			h.logger.Error("failed to purchase skin", "error", err)
			h.writeError(w, http.StatusInternalServerError, "internal server error")
		}
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) getUserBalance(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.currentUserID(w, r)
	if !ok {
		return
	}

	balance, err := h.repo.GetUserBalance(r.Context(), userID)
	if err != nil {
		h.writeUserRepositoryError(w, err)
		return
	}
	h.writeJSON(w, http.StatusOK, map[string]int64{"balance": balance})
}

func (h *Handler) getUserInventory(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.currentUserID(w, r)
	if !ok {
		return
	}

	skins, err := h.repo.GetUserInventory(r.Context(), userID)
	if err != nil {
		h.writeUserRepositoryError(w, err)
		return
	}
	h.writeJSON(w, http.StatusOK, skins)
}

func (h *Handler) getUserTransactionHistory(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.currentUserID(w, r)
	if !ok {
		return
	}

	purchases, err := h.repo.GetUserTransactionHistory(r.Context(), userID)
	if err != nil {
		h.writeUserRepositoryError(w, err)
		return
	}
	h.writeJSON(w, http.StatusOK, purchases)
}

func (h *Handler) currentUserID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	username, ok := auth.UsernameFromContext(r.Context())
	if !ok {
		h.writeError(w, http.StatusUnauthorized, "authentication required")
		return 0, false
	}

	userID, err := h.repo.GetUserIDByName(r.Context(), username)
	if err != nil {
		h.writeUserRepositoryError(w, err)
		return 0, false
	}
	return userID, true
}

func (h *Handler) writeUserRepositoryError(w http.ResponseWriter, err error) {
	if errors.Is(err, market.ErrUserNotFound) {
		h.writeError(w, http.StatusNotFound, "user not found")
		return
	}
	h.logger.Error("market user repository request failed", "error", err)
	h.writeError(w, http.StatusInternalServerError, "internal server error")
}

func (h *Handler) skinID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		h.writeError(w, http.StatusBadRequest, "invalid skin id")
		return 0, false
	}
	return id, true
}

func (h *Handler) writeRepositoryError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, market.ErrSkinNotFound):
		h.writeError(w, http.StatusNotFound, "skin not found")
	case errors.Is(err, market.ErrSkinCodeTaken):
		h.writeError(w, http.StatusConflict, "skin code already exists")
	case errors.Is(err, market.ErrInvalidPrice):
		h.writeError(w, http.StatusBadRequest, market.ErrInvalidPrice.Error())
	default:
		h.logger.Error("market repository request failed", "error", err)
		h.writeError(w, http.StatusInternalServerError, "internal server error")
	}
}

func (h *Handler) writeError(w http.ResponseWriter, status int, message string) {
	h.writeJSON(w, status, map[string]string{"error": message})
}

func (h *Handler) writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		h.logger.Error("failed to write market response", "error", err)
	}
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) error {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}

	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		if err == nil {
			return fmt.Errorf("request body contains multiple JSON values")
		}
		return err
	}
	return nil
}
