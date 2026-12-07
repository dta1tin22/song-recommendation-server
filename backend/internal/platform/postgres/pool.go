package postgres

import (
	"context"
	"log"
	"time"

	"github.com/dta1tin22/song-recommendation-server/backend/internal/platform/timezone"
	"github.com/jackc/pgx/v5"

	"github.com/jackc/pgx/v5/pgxpool"
	pgxvec "github.com/pgvector/pgvector-go/pgx"
)

// NewPool parses dbUrl, opens a pgx pool with the API's connection limits and
// verifies it with a ping. Any failure is fatal: the process cannot serve
// requests without a database.
func NewPool(ctx context.Context, dbUrl string) *pgxpool.Pool {
	config, err := pgxpool.ParseConfig(dbUrl)
	if err != nil {
		log.Fatalf("Unable to parse DB URL: %v\n", err)
	}

	config.MaxConns = 10
	config.MaxConnLifetime = time.Hour
	config.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		return pgxvec.RegisterTypes(ctx, conn)
	}

	// Make SQL-side rendering (now(), date_trunc, text casts) agree with the
	// Go process. The binary wire format carries no offset, so this alone does
	// not change the JSON output; timezone.Configure handles that.
	if config.ConnConfig.RuntimeParams == nil {
		config.ConnConfig.RuntimeParams = map[string]string{}
	}
	config.ConnConfig.RuntimeParams["timezone"] = timezone.Zone

	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		log.Fatalf("Unable to create connection pool: %v\n", err)
	}

	if err := pool.Ping(ctx); err != nil {
		log.Fatalf("Database ping failed: %v\n", err)
	}

	log.Println("Successfully connected to PostgreSQL")
	return pool
}
