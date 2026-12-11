package internal

import (
	"context"
	"errors"
	"time"
)

var (
	ErrSkinNotFound      = errors.New("skin not found")
	ErrSkinCodeTaken     = errors.New("skin code already exists")
	ErrInvalidPrice      = errors.New("skin price cannot be negative")
	ErrSkinUnavailable   = errors.New("skin is not available for purchase")
	ErrSkinAlreadyOwned  = errors.New("user already owns this skin")
	ErrInsufficientFunds = errors.New("insufficient funds")
	ErrUserNotFound      = errors.New("user not found")
)

// Skin is a catalog entry returned by the repository and HTTP API.
type Skin struct {
	ID              int64     `json:"id"`
	Code            string    `json:"code"`
	Name            string    `json:"name"`
	BackgroundImage string    `json:"background_image"`
	Price           int64     `json:"price"`
	IsAvailable     bool      `json:"is_available"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// NewSkin contains the fields required to add an item to the catalog.
type NewSkin struct {
	Code            string `json:"code"`
	Name            string `json:"name"`
	BackgroundImage string `json:"background_image"`
	Price           int64  `json:"price"`
}

// Purchase records the skin and the amount paid at the time of purchase.
type Purchase struct {
	Skin        Skin      `json:"skin"`
	PricePaid   int64     `json:"price_paid"`
	PurchasedAt time.Time `json:"purchased_at"`
}

// Repo defines persistence operations used by the market API.
type Repo interface {
	CreateSkin(context.Context, NewSkin) (Skin, error)
	GetSkin(context.Context, int64) (Skin, error)
	ListAdminSkins(context.Context) ([]Skin, error)
	ListAvailableSkins(context.Context) ([]Skin, error)
	UpdateSkinPrice(context.Context, int64, int64) (Skin, error)
	SetSkinAvailable(context.Context, int64, bool) error

	PurchaseSkin(context.Context, int64, int64) error
	GetUserIDByName(context.Context, string) (int64, error)
	GetUserInventory(context.Context, int64) ([]Skin, error)
	GetUserBalance(context.Context, int64) (int64, error)
	GetUserTransactionHistory(context.Context, int64) ([]Purchase, error)
}
