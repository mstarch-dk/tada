// Command stockroom prints which items in a stock list need to be reordered.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"example.com/stockroom/internal/inventory"
	"example.com/stockroom/internal/page"
)

func main() {
	threshold := flag.Int("threshold", 5, "report items with at most this many in stock")
	pageSize := flag.Int("page-size", 20, "items per page")
	flag.Parse()

	if flag.NArg() != 1 || *pageSize < 1 {
		fmt.Fprintln(os.Stderr, "usage: stockroom [-threshold n] [-page-size n] stock.csv")
		os.Exit(2)
	}
	if err := run(os.Stdout, flag.Arg(0), *threshold, *pageSize); err != nil {
		fmt.Fprintln(os.Stderr, "stockroom:", err)
		os.Exit(1)
	}
}

func run(w io.Writer, path string, threshold, pageSize int) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()

	inv, err := inventory.ReadCSV(f)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return report(w, inv.Low(threshold), pageSize)
}

func report(w io.Writer, items []inventory.Item, pageSize int) error {
	pages := page.Count(len(items), pageSize)
	for n := 1; n <= pages; n++ {
		if _, err := fmt.Fprintf(w, "Page %d of %d\n", n, pages); err != nil {
			return err
		}
		for _, item := range page.Slice(items, n, pageSize) {
			if _, err := fmt.Fprintf(w, "%-8s %-20s %d\n", item.SKU, item.Name, item.Quantity); err != nil {
				return err
			}
		}
	}
	return nil
}
