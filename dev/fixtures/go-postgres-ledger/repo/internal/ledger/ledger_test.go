package ledger

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"
)

// newLedger returns a ledger in a new schema that is dropped after the test.
func newLedger(t *testing.T, accounts ...Account) *Ledger {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Fatal("DATABASE_URL is not set; the tests need Postgres, see AGENTS.md")
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close(ctx) })

	name := pgx.Identifier{"test_" + rand.Text()}.Sanitize()
	if _, err := conn.Exec(ctx, "CREATE SCHEMA "+name+"; SET search_path = "+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := conn.Exec(ctx, "DROP SCHEMA "+name+" CASCADE"); err != nil {
			t.Error(err)
		}
	})

	l, err := New(ctx, conn)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range accounts {
		if err := l.Open(ctx, a.Name, a.Balance); err != nil {
			t.Fatal(err)
		}
	}
	return l
}

func checkAccounts(t *testing.T, l *Ledger, prefix string, want ...Account) {
	t.Helper()
	got, err := l.Find(context.Background(), prefix)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, want) {
		t.Errorf("accounts = %v, want %v", got, want)
	}
}

func TestFindMatchesPrefix(t *testing.T) {
	l := newLedger(t, Account{"bob", 0}, Account{"alina", 5}, Account{"alice", 7})
	checkAccounts(t, l, "ali", Account{"alice", 7}, Account{"alina", 5})
}

func TestTransfer(t *testing.T) {
	l := newLedger(t, Account{"alice", 1000}, Account{"bob", 0})
	if err := l.Transfer(context.Background(), "alice", "bob", 250); err != nil {
		t.Fatal(err)
	}
	checkAccounts(t, l, "", Account{"alice", 750}, Account{"bob", 250})
}

func TestTransferMoreThanBalance(t *testing.T) {
	l := newLedger(t, Account{"alice", 100}, Account{"bob", 0})
	err := l.Transfer(context.Background(), "alice", "bob", 101)
	if !errors.Is(err, ErrInsufficientFunds) {
		t.Errorf("Transfer() = %v, want %v", err, ErrInsufficientFunds)
	}
	checkAccounts(t, l, "", Account{"alice", 100}, Account{"bob", 0})
}
