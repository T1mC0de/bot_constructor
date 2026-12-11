package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"time"

	_ "github.com/lib/pq"
)

func main() {
	dsn := os.Getenv("POSTGRES_SPIKE_DSN")
	if dsn == "" {
		log.Fatal("POSTGRES_SPIKE_DSN must point to a disposable PostgreSQL database")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := verify(ctx, dsn); err != nil {
		log.Fatal(err)
	}
	fmt.Println("PostgreSQL connection, commit and rollback verified")
}

func verify(ctx context.Context, dsn string) error {
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return fmt.Errorf("open PostgreSQL pool: %w", err)
	}
	defer db.Close()
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(2)
	db.SetConnMaxIdleTime(time.Minute)
	if err := db.PingContext(ctx); err != nil {
		return fmt.Errorf("ping PostgreSQL: %w", err)
	}

	for _, commit := range []bool{false, true} {
		id, err := writeOrder(ctx, db, commit)
		if err != nil {
			return err
		}

		var exists bool
		err = db.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM spike_orders WHERE id = $1)", id).Scan(&exists)
		if err != nil {
			return fmt.Errorf("read order %d after transaction: %w", id, err)
		}
		if exists != commit {
			return fmt.Errorf("order %d exists = %t after transaction with commit = %t", id, exists, commit)
		}
	}
	return nil
}

func writeOrder(ctx context.Context, db *sql.DB, commit bool) (int64, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("begin order transaction: %w", err)
	}
	defer tx.Rollback()

	var id int64
	err = tx.QueryRowContext(ctx, "INSERT INTO spike_orders (answer) VALUES ($1) RETURNING id", "sample order").Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("insert order: %w", err)
	}

	if commit {
		if err := tx.Commit(); err != nil {
			return 0, fmt.Errorf("commit order: %w", err)
		}
	} else if err := tx.Rollback(); err != nil {
		return 0, fmt.Errorf("roll back order: %w", err)
	}
	return id, nil
}
