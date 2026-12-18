package inventory

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func newInventory(t *testing.T) *Inventory {
	t.Helper()
	inv, err := New([]Item{
		{SKU: "W-400", Name: "Washer M8", Quantity: 50},
		{SKU: "N-100", Name: "Nut M8", Quantity: 0},
		{SKU: "B-200", Name: "Bolt M8", Quantity: 3},
	})
	if err != nil {
		t.Fatal(err)
	}
	return inv
}

func TestNewRejectsDuplicateSKU(t *testing.T) {
	if _, err := New([]Item{{SKU: "A"}, {SKU: "A"}}); err == nil {
		t.Error("New() accepted a duplicate SKU")
	}
}

func TestRemove(t *testing.T) {
	inv := newInventory(t)
	if err := inv.Remove("B-200", 2); err != nil {
		t.Fatal(err)
	}
	if got := inv.Quantity("B-200"); got != 1 {
		t.Errorf("quantity = %d, want 1", got)
	}
}

func TestRemoveMoreThanInStock(t *testing.T) {
	inv := newInventory(t)
	if err := inv.Remove("B-200", 4); !errors.Is(err, ErrInsufficientStock) {
		t.Errorf("Remove() = %v, want %v", err, ErrInsufficientStock)
	}
	if got := inv.Quantity("B-200"); got != 3 {
		t.Errorf("quantity = %d, want 3", got)
	}
}

func TestLowIsOrderedBySKU(t *testing.T) {
	var got []string
	for _, item := range newInventory(t).Low(10) {
		got = append(got, item.SKU)
	}
	if want := []string{"B-200", "N-100"}; !slices.Equal(got, want) {
		t.Errorf("Low(10) = %v, want %v", got, want)
	}
}

func TestReadCSV(t *testing.T) {
	inv, err := ReadCSV(strings.NewReader("sku,name,quantity\nB-200,Bolt M8,3\n"))
	if err != nil {
		t.Fatal(err)
	}
	if got := inv.Quantity("B-200"); got != 3 {
		t.Errorf("quantity = %d, want 3", got)
	}
}

func TestReadCSVRejectsWrongHeader(t *testing.T) {
	if _, err := ReadCSV(strings.NewReader("name,sku,quantity\n")); err == nil {
		t.Error("ReadCSV() accepted a wrong header")
	}
}
