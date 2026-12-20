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
		INSERT INTO skins (code, name, background_image, price)
		VALUES ($1, $2, $3, $4)
		RETURNING id, code, name, background_image, price, is_available, created_at, updated_at`

	skin, err := scanSkin(rep.pool.QueryRow(ctx, query,
		input.Code, input.Name, input.BackgroundImage, input.Price,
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
		SELECT id, code, name, background_image, price, is_available, created_at, updated_at
		FROM skins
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
		SELECT id, code, name, background_image, price, is_available, created_at, updated_at
		FROM skins`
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
		UPDATE skins
		SET price = $2, updated_at = now()
		WHERE id = $1
		RETURNING id, code, name, background_image, price, is_available, created_at, updated_at`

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
		UPDATE skins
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
		&skin.BackgroundImage,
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

func (rep *Repo) PurchaseSkin(ctx context.Context, userID, skinID int64) (err error) {
	tx, err := rep.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin skin purchase transaction: %w", err)
	}
	defer func() {
		if rollbackErr := tx.Rollback(ctx); rollbackErr != nil && !errors.Is(rollbackErr, pgx.ErrTxClosed) {
			err = errors.Join(err, fmt.Errorf("rollback skin purchase transaction: %w", rollbackErr))
		}
	}()

	if err := ensureWallet(ctx, tx, userID); err != nil {
		return err
	}

	var balance int64
	if err := tx.QueryRow(ctx,
		`SELECT balance FROM users_wallet WHERE user_id = $1 FOR UPDATE`,
		userID,
	).Scan(&balance); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return market.ErrUserNotFound
		}
		return fmt.Errorf("lock user wallet: %w", err)
	}

	var price int64
	var available bool
	if err := tx.QueryRow(ctx,
		`SELECT price, is_available FROM skins WHERE id = $1 FOR SHARE`,
		skinID,
	).Scan(&price, &available); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return market.ErrSkinNotFound
		}
		return fmt.Errorf("load skin for purchase: %w", err)
	}
	if !available {
		return market.ErrSkinUnavailable
	}
	if balance < price {
		return market.ErrInsufficientFunds
	}

	if _, err := tx.Exec(ctx,
		`INSERT INTO user_inventory (user_id, skin_id) VALUES ($1, $2)`,
		userID, skinID,
	); err != nil {
		if isUniqueViolation(err) {
			return market.ErrSkinAlreadyOwned
		}
		return fmt.Errorf("add skin to user inventory: %w", err)
	}

	if _, err := tx.Exec(ctx,
		`UPDATE users_wallet SET balance = balance - $2, updated_at = now() WHERE user_id = $1`,
		userID, price,
	); err != nil {
		return fmt.Errorf("charge user wallet: %w", err)
	}

	if _, err := tx.Exec(ctx,
		`INSERT INTO user_purchase_history (user_id, skin_id, price_paid) VALUES ($1, $2, $3)`,
		userID, skinID, price,
	); err != nil {
		return fmt.Errorf("record skin purchase: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit skin purchase: %w", err)
	}

	return nil
}

func ensureWallet(ctx context.Context, tx pgx.Tx, userID int64) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO users_wallet (user_id)
		SELECT user_id FROM users WHERE user_id = $1
		ON CONFLICT (user_id) DO NOTHING`,
		userID,
	)
	if err != nil {
		return fmt.Errorf("initialize user wallet: %w", err)
	}
	return nil
}

func (rep *Repo) GetUserInventory(ctx context.Context, userID int64) ([]market.Skin, error) {
	const query = `
		SELECT s.id, s.code, s.name, s.background_image, s.price, s.is_available, s.created_at, s.updated_at
		FROM user_inventory AS i
		JOIN skins AS s ON s.id = i.skin_id
		WHERE i.user_id = $1
		ORDER BY s.id`

	return rep.querySkins(ctx, query, userID, "get user inventory")
}

func (rep *Repo) GetUserIDByName(ctx context.Context, username string) (int64, error) {
	var userID int64
	err := rep.pool.QueryRow(ctx,
		`SELECT user_id FROM users WHERE name = $1`,
		username,
	).Scan(&userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, market.ErrUserNotFound
		}
		return 0, fmt.Errorf("get user ID by name: %w", err)
	}
	return userID, nil
}

func (rep *Repo) GetUserBalance(ctx context.Context, userID int64) (int64, error) {
	_, err := rep.pool.Exec(ctx, `
		INSERT INTO users_wallet (user_id)
		SELECT user_id FROM users WHERE user_id = $1
		ON CONFLICT (user_id) DO NOTHING`,
		userID,
	)
	if err != nil {
		return 0, fmt.Errorf("initialize user wallet: %w", err)
	}

	var balance int64
	err = rep.pool.QueryRow(ctx,
		`SELECT balance FROM users_wallet WHERE user_id = $1`,
		userID,
	).Scan(&balance)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, market.ErrUserNotFound
		}
		return 0, fmt.Errorf("get user balance: %w", err)
	}
	return balance, nil
}

func (rep *Repo) GetUserTransactionHistory(ctx context.Context, userID int64) ([]market.Purchase, error) {
	const query = `
		SELECT s.id, s.code, s.name, s.background_image, s.price, s.is_available, s.created_at, s.updated_at,
		       h.price_paid, h.purchase_date
		FROM user_purchase_history AS h
		JOIN skins AS s ON s.id = h.skin_id
		WHERE h.user_id = $1
		ORDER BY h.purchase_date DESC, h.id DESC`

	rows, err := rep.pool.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("get user purchase history: %w", err)
	}
	defer rows.Close()

	purchases := make([]market.Purchase, 0)
	for rows.Next() {
		var purchase market.Purchase
		err := rows.Scan(
			&purchase.Skin.ID,
			&purchase.Skin.Code,
			&purchase.Skin.Name,
			&purchase.Skin.BackgroundImage,
			&purchase.Skin.Price,
			&purchase.Skin.IsAvailable,
			&purchase.Skin.CreatedAt,
			&purchase.Skin.UpdatedAt,
			&purchase.PricePaid,
			&purchase.PurchasedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("get user purchase history: scan purchase: %w", err)
		}
		purchases = append(purchases, purchase)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("get user purchase history: iterate purchases: %w", err)
	}
	return purchases, nil
}

func (rep *Repo) querySkins(ctx context.Context, query string, userID int64, operation string) ([]market.Skin, error) {
	rows, err := rep.pool.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", operation, err)
	}
	defer rows.Close()

	skins := make([]market.Skin, 0)
	for rows.Next() {
		skin, err := scanSkin(rows)
		if err != nil {
			return nil, fmt.Errorf("%s: scan skin: %w", operation, err)
		}
		skins = append(skins, skin)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%s: iterate skins: %w", operation, err)
	}
	return skins, nil
}
