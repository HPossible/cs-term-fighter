// This file was intended allow schema initialization by the backend server directly, instead of 
// relying on docker hook to trigger ./backend/db/init:/docker-entrypoint-initdb.d when building
// db image

package db

import (
	"context"
	_ "embed"

	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed init/001_init.sql
var schemaSQL string

func EnsureSchema(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, schemaSQL)
	return err
}
