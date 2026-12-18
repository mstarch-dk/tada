// Package ledger keeps account balances in Postgres.
package ledger

import (
	"context"
	_ "embed"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

//go:embed schema.sql
var schema string

// ErrInsufficientFunds is returned when a transfer exceeds the balance.
var ErrInsufficientFunds = errors.New("insufficient funds")

// Account is a named balance in cents.
type Account struct {
	Name    string
	Balance int64
}

// Ledger gives access to the accounts in one database.
type Ledger struct {
	conn *pgx.Conn
}

// New creates the schema if it does not exist and returns a ledger on conn.
func New(ctx context.Context, conn *pgx.Conn) (*Ledger, error) {
	if _, err := conn.Exec(ctx, schema); err != nil {
		return nil, fmt.Errorf("create schema: %w", err)
	}
	return &Ledger{conn: conn}, nil
}

// Open creates an account.
func (l *Ledger) Open(ctx context.Context, name string, balance int64) error {
	_, err := l.conn.Exec(ctx, `INSERT INTO accounts (name, balance) VALUES ($1, $2)`, name, balance)
	if err != nil {
		return fmt.Errorf("open account %q: %w", name, err)
	}
	return nil
}

// Find returns the accounts whose name starts with prefix, ordered by name.
func (l *Ledger) Find(ctx context.Context, prefix string) ([]Account, error) {
	rows, err := l.conn.Query(ctx,
		`SELECT name, balance FROM accounts WHERE starts_with(name, $1) ORDER BY name`, prefix)
	if err != nil {
		return nil, fmt.Errorf("find accounts: %w", err)
	}
	accounts, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Account])
	if err != nil {
		return nil, fmt.Errorf("find accounts: %w", err)
	}
	return accounts, nil
}

// Transfer moves amount cents between two accounts. Either both balances change
// or neither does.
func (l *Ledger) Transfer(ctx context.Context, from, to string, amount int64) error {
	if amount <= 0 {
		return fmt.Errorf("cannot transfer %d cents", amount)
	}
	return pgx.BeginFunc(ctx, l.conn, func(tx pgx.Tx) error {
		if err := change(ctx, tx, from, -amount); err != nil {
			return err
		}
		return change(ctx, tx, to, amount)
	})
}

func change(ctx context.Context, tx pgx.Tx, name string, amount int64) error {
	tag, err := tx.Exec(ctx, `UPDATE accounts SET balance = balance + $2 WHERE name = $1`, name, amount)
	if pgErr := (*pgconn.PgError)(nil); errors.As(err, &pgErr) && pgErr.Code == "23514" { // check_violation
		return fmt.Errorf("account %q: %w", name, ErrInsufficientFunds)
	}
	if err != nil {
		return fmt.Errorf("change account %q: %w", name, err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("no account %q", name)
	}
	return nil
}
