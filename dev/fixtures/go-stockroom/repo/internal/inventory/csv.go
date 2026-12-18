package inventory

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
)

var header = []string{"sku", "name", "quantity"}

// ReadCSV reads a stock list with the columns sku, name and quantity.
func ReadCSV(r io.Reader) (*Inventory, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = len(header)

	first, err := cr.Read()
	if err != nil {
		return nil, fmt.Errorf("read header: %w", err)
	}
	if !slices.Equal(first, header) {
		return nil, fmt.Errorf("header is %q, want %q", first, header)
	}

	var items []Item
	for {
		record, err := cr.Read()
		if errors.Is(err, io.EOF) {
			return New(items)
		}
		if err != nil {
			return nil, fmt.Errorf("read item: %w", err)
		}
		quantity, err := strconv.Atoi(record[2])
		if err != nil {
			return nil, fmt.Errorf("item %q: quantity: %w", record[0], err)
		}
		items = append(items, Item{SKU: record[0], Name: record[1], Quantity: quantity})
	}
}
