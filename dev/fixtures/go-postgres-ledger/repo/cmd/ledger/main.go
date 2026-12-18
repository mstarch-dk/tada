// Command ledger manages account balances.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"

	"github.com/jackc/pgx/v5"

	"example.com/ledger/internal/ledger"
)

var errUsage = errors.New("usage: ledger open <name> <cents> | transfer <from> <to> <cents> | find <prefix>")

func main() {
	if err := run(context.Background(), os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errUsage
	}
	conn, err := pgx.Connect(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close(ctx) }()
	l, err := ledger.New(ctx, conn)
	if err != nil {
		return err
	}

	switch command, args := args[0], args[1:]; {
	case command == "open" && len(args) == 2:
		cents, err := strconv.ParseInt(args[1], 10, 64)
		if err != nil {
			return err
		}
		return l.Open(ctx, args[0], cents)
	case command == "transfer" && len(args) == 3:
		cents, err := strconv.ParseInt(args[2], 10, 64)
		if err != nil {
			return err
		}
		return l.Transfer(ctx, args[0], args[1], cents)
	case command == "find" && len(args) == 1:
		accounts, err := l.Find(ctx, args[0])
		if err != nil {
			return err
		}
		for _, a := range accounts {
			fmt.Printf("%-20s %d\n", a.Name, a.Balance)
		}
		return nil
	default:
		return errUsage
	}
}
