package internal

import (
	"context"
	"errors"
	"time"
)

var (
	ErrSkinNotFound  = errors.New("skin not found")
	ErrSkinCodeTaken = errors.New("skin code already exists")
	ErrInvalidPrice  = errors.New("skin price cannot be negative")
)

// Skin is a catalog entry returned by the repository and HTTP API.
type Skin struct {
	ID          int64     `json:"id"`
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	ShipType    string    `json:"ship_type"`
	ImageURL    string    `json:"image_url"`
	Price       int64     `json:"price"`
	IsAvailable bool      `json:"is_available"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// NewSkin contains the fields required to add an item to the catalog.
type NewSkin struct {
	Code     string `json:"code"`
	Name     string `json:"name"`
	ShipType string `json:"ship_type"`
	ImageURL string `json:"image_url"`
	Price    int64  `json:"price"`
}

// Repo defines persistence operations used by the market API.
type Repo interface {
	CreateSkin(context.Context, NewSkin) (Skin, error)
	GetSkin(context.Context, int64) (Skin, error)
	ListAdminSkins(context.Context) ([]Skin, error)
	ListAvailableSkins(context.Context) ([]Skin, error)
	UpdateSkinPrice(context.Context, int64, int64) (Skin, error)
	SetSkinAvailable(context.Context, int64, bool) error
}
