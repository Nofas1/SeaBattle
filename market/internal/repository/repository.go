package repository

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"

	"sea_battle/market/db"
	market "sea_battle/market/internal"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jmoiron/sqlx"
	"github.com/joho/godotenv"
)

type Repo struct {
	pool *pgxpool.Pool
}

var _ market.Repo = (*Repo)(nil)

// NewRepository connects to PostgreSQL and applies market migrations.
func NewRepository(logger *slog.Logger) (*Repo, error) {
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("load .env: %w", err)
	}

	connString := os.Getenv("DATABASE_URL")
	if connString == "" {
		return nil, errors.New("DATABASE_URL not set")
	}

	conn, err := sqlx.Connect("pgx", connString)
	if err != nil {
		return nil, fmt.Errorf("connect for market migrations: %w", err)
	}
	defer conn.Close()

	if err := db.NewMigrator(logger, conn).Migrate(); err != nil {
		return nil, fmt.Errorf("run market migrations: %w", err)
	}

	pool, err := pgxpool.New(context.Background(), connString)
	if err != nil {
		return nil, fmt.Errorf("create market database pool: %w", err)
	}

	return &Repo{pool: pool}, nil
}

// Close releases the repository's database connection pool.
func (rep *Repo) Close() {
	rep.pool.Close()
}

func (rep *Repo) CreateSkin(ctx context.Context, input market.NewSkin) (market.Skin, error) {
	if input.Price < 0 {
		return market.Skin{}, market.ErrInvalidPrice
	}

	const query = `
		INSERT INTO ship_skins (code, name, ship_type, image_url, price)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, code, name, ship_type, image_url, price, is_available, created_at, updated_at`

	skin, err := scanSkin(rep.pool.QueryRow(ctx, query,
		input.Code, input.Name, input.ShipType, input.ImageURL, input.Price,
	))
	if err != nil {
		if isUniqueViolation(err) {
			return market.Skin{}, market.ErrSkinCodeTaken
		}
		return market.Skin{}, fmt.Errorf("create skin: %w", err)
	}
	return skin, nil
}

func (rep *Repo) GetSkin(ctx context.Context, id int64) (market.Skin, error) {
	const query = `
		SELECT id, code, name, ship_type, image_url, price, is_available, created_at, updated_at
		FROM ship_skins
		WHERE id = $1`

	skin, err := scanSkin(rep.pool.QueryRow(ctx, query, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return market.Skin{}, market.ErrSkinNotFound
		}
		return market.Skin{}, fmt.Errorf("get skin: %w", err)
	}
	return skin, nil
}

func (rep *Repo) ListAdminSkins(ctx context.Context) ([]market.Skin, error) {
	return rep.listSkins(ctx, false)
}

func (rep *Repo) ListAvailableSkins(ctx context.Context) ([]market.Skin, error) {
	return rep.listSkins(ctx, true)
}

func (rep *Repo) listSkins(ctx context.Context, availableOnly bool) ([]market.Skin, error) {
	query := `
		SELECT id, code, name, ship_type, image_url, price, is_available, created_at, updated_at
		FROM ship_skins`
	if availableOnly {
		query += "\nWHERE is_available = TRUE"
	}
	query += "\nORDER BY id"

	rows, err := rep.pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list skins: %w", err)
	}
	defer rows.Close()

	skins := make([]market.Skin, 0)
	for rows.Next() {
		skin, err := scanSkin(rows)
		if err != nil {
			return nil, fmt.Errorf("scan skin: %w", err)
		}
		skins = append(skins, skin)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate skins: %w", err)
	}
	return skins, nil
}

func (rep *Repo) UpdateSkinPrice(ctx context.Context, id, price int64) (market.Skin, error) {
	if price < 0 {
		return market.Skin{}, market.ErrInvalidPrice
	}

	const query = `
		UPDATE ship_skins
		SET price = $2, updated_at = now()
		WHERE id = $1
		RETURNING id, code, name, ship_type, image_url, price, is_available, created_at, updated_at`

	skin, err := scanSkin(rep.pool.QueryRow(ctx, query, id, price))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return market.Skin{}, market.ErrSkinNotFound
		}
		return market.Skin{}, fmt.Errorf("update skin price: %w", err)
	}
	return skin, nil
}

func (rep *Repo) SetSkinAvailable(ctx context.Context, id int64, available bool) error {
	const query = `
		UPDATE ship_skins
		SET is_available = $2, updated_at = now()
		WHERE id = $1`

	result, err := rep.pool.Exec(ctx, query, id, available)
	if err != nil {
		return fmt.Errorf("set skin availability: %w", err)
	}
	if result.RowsAffected() == 0 {
		return market.ErrSkinNotFound
	}
	return nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanSkin(row rowScanner) (market.Skin, error) {
	var skin market.Skin
	err := row.Scan(
		&skin.ID,
		&skin.Code,
		&skin.Name,
		&skin.ShipType,
		&skin.ImageURL,
		&skin.Price,
		&skin.IsAvailable,
		&skin.CreatedAt,
		&skin.UpdatedAt,
	)
	return skin, err
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
