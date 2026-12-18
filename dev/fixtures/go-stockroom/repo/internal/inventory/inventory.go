// Package inventory holds a stock list.
package inventory

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// ErrInsufficientStock is returned when more is removed than is in stock.
var ErrInsufficientStock = errors.New("insufficient stock")

// Item is one line of the stock list.
type Item struct {
	SKU      string
	Name     string
	Quantity int
}

// Inventory is a set of items, keyed by SKU.
type Inventory struct {
	items map[string]Item
}

// New returns an inventory with the given items. SKUs must be unique and
// quantities must not be negative.
func New(items []Item) (*Inventory, error) {
	inv := &Inventory{items: make(map[string]Item, len(items))}
	for _, item := range items {
		if _, ok := inv.items[item.SKU]; ok {
			return nil, fmt.Errorf("duplicate SKU %q", item.SKU)
		}
		if item.Quantity < 0 {
			return nil, fmt.Errorf("item %q: negative quantity %d", item.SKU, item.Quantity)
		}
		inv.items[item.SKU] = item
	}
	return inv, nil
}

// Quantity returns how many of sku are in stock; 0 for an unknown SKU.
func (inv *Inventory) Quantity(sku string) int {
	return inv.items[sku].Quantity
}

// Remove takes n of sku out of stock. It changes nothing when it fails.
func (inv *Inventory) Remove(sku string, n int) error {
	item, ok := inv.items[sku]
	if !ok {
		return fmt.Errorf("unknown SKU %q", sku)
	}
	if n <= 0 {
		return fmt.Errorf("cannot remove %d of %q", n, sku)
	}
	if n > item.Quantity {
		return fmt.Errorf("remove %d of %q, have %d: %w", n, sku, item.Quantity, ErrInsufficientStock)
	}
	item.Quantity -= n
	inv.items[sku] = item
	return nil
}

// Low returns the items with a quantity at or below threshold, ordered by SKU.
func (inv *Inventory) Low(threshold int) []Item {
	var low []Item
	for _, item := range inv.items {
		if item.Quantity <= threshold {
			low = append(low, item)
		}
	}
	slices.SortFunc(low, func(a, b Item) int { return strings.Compare(a.SKU, b.SKU) })
	return low
}
