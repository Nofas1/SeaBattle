package db

import (
	"embed"
	"errors"
	"log/slog"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database/pgx"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/jmoiron/sqlx"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

type Migrator struct {
	log  *slog.Logger
	conn *sqlx.DB
}

// NewMigrator creates a migrator for the market database schema.
func NewMigrator(log *slog.Logger, conn *sqlx.DB) *Migrator {
	return &Migrator{log: log, conn: conn}
}

// Migrate applies embedded market migrations to the database.
func (mg *Migrator) Migrate() error {
	mg.log.Debug("running market database migrations")

	files, err := iofs.New(migrationFiles, "migrations")
	if err != nil {
		return err
	}

	// This service shares a database with proxy, so it needs an independent version table.
	driver, err := pgx.WithInstance(mg.conn.DB, &pgx.Config{
		MigrationsTable: "market_schema_migrations",
	})
	if err != nil {
		return err
	}

	m, err := migrate.NewWithInstance("iofs", files, "pgx", driver)
	if err != nil {
		return err
	}

	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		mg.log.Error("market database migration failed", "error", err)
		return err
	}

	mg.log.Debug("market database migrations finished")
	return nil
}
