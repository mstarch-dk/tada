package integrity

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"tada/internal/language/golang"
	"tada/internal/language/languages"
	"tada/internal/language/python"
)

const goProduct = `package shop

import "errors"

var ErrStock = errors.New("too many")

type Store interface{ Stock() int }

type Shop struct {
	store Store
	Label string
}

func New(store Store) *Shop { return &Shop{store: store} }

func (s *Shop) Remove(name string, n int) (int, error) { return s.store.Stock() - n, nil }

func (s *Shop) Total() int { return 1 }

func Price(n int) int { return 10 * n }

func Known(n int) int { return n }
`

const pyProduct = `class Shop:
    limit = 3

    def __init__(self, stock):
        self.stock = stock

    def remove(self, name, n):
        return self.stock[name] - n

    def total(self):
        return 10.0

    @property
    def size(self):
        return 2


def price(amount):
    return amount * 10


def known(amount):
    return amount
`

func baseProduct() map[string][]byte {
	return map[string][]byte{
		"go.mod":          []byte("module example.com/shop\n"),
		"shop/shop.go":    []byte(goProduct),
		"src/shop.py":     []byte(pyProduct),
		"cart/cart.go":    []byte("package cart\n\nimport \"example.com/shop/shop\"\n\nfunc Add() int { return shop.Price(1) }\n"),
		"src/cart.py":     []byte("from shop import price as fee\n"),
		"shop/package.md": []byte("Price\n"),
	}
}

// more tests of the product, next to those of base.
const (
	goOutside = `package shop_test

import (
	"testing"

	"example.com/shop/shop"
)

type fake struct{}

func (fake) Stock() int { return 3 }

func TestOutside(t *testing.T) {
	s := shop.New(fake{})
	s.Label = "x"
	if s.Total() != 1 || shop.Price(2) != 20 {
		t.Errorf("Price is wrong: %d", shop.Price(2))
	}
	other := struct{ Total int }{Total: 1}
	if other.Total != 1 {
		t.Error("Total")
	}
}
`
	pyOutside = `import shop as store

price = "price"


def make() -> store.Shop:
    return store.Shop(stock={"a": 3})


def test_outside():
    shop = make()
    assert shop.total() == 10.0
    assert store.price(2) == 20, "price"
    assert {"total": 1}["total"] == 1
`
)

func renameBase() (tests, product map[string][]byte) {
	tests, product = base(), baseProduct()
	tests["shop/outside_test.go"], tests["tests/test_outside.py"] = []byte(goOutside), []byte(pyOutside)
	return tests, product
}

// renames does what the gates do: compare with the new names.
func renames(t *testing.T, change func(tests, product map[string][]byte)) (Result, []Rename) {
	t.Helper()
	before, was := renameBase()
	after, is := maps.Clone(before), maps.Clone(was)
	change(after, is)
	made, found := Renamed(languages.All, before, after, was, is, isTest)
	result := Compare(languages.All, made, after, isTest)
	result.Extended = nil
	return result, found
}

// everywhere replaces a text in some files.
func everywhere(files map[string][]byte, old, now string, names ...string) {
	for _, name := range names {
		files[name] = []byte(strings.ReplaceAll(string(files[name]), old, now))
	}
}

const (
	shopTest, outsideTest = "shop/shop_test.go", "shop/outside_test.go"
	pyTest, pyOutsideTest = "tests/test_shop.py", "tests/test_outside.py"
)

func goPrice(tests, product map[string][]byte) {
	everywhere(product, "func Price(", "func Cost(", "shop/shop.go")
	everywhere(tests, "shop.Price(", "shop.Cost(", outsideTest)
	everywhere(tests, "got := Price(", "got := Cost(", shopTest)
	everywhere(tests, "Println(Price(", "Println(Cost(", shopTest)
}

func pyPrice(tests, product map[string][]byte) {
	everywhere(product, "def price(", "def cost(", "src/shop.py")
	everywhere(tests, "Shop, price", "Shop, cost", pyTest)
	everywhere(tests, "assert price(", "assert cost(", pyTest)
	everywhere(tests, "store.price(", "store.cost(", pyOutsideTest)
}

// TestRenames: a pure rename is no change of a test.
func TestRenames(t *testing.T) {
	goFile, pyFile := "shop/shop.go", "src/shop.py"
	for name, test := range map[string]struct {
		change func(tests, product map[string][]byte)
		want   []Rename
	}{
		"nothing":      {func(_, _ map[string][]byte) {}, nil},
		"go: function": {goPrice, []Rename{{"Price", "Cost", goFile}}},
		"go: method": {func(tests, product map[string][]byte) {
			everywhere(product, ") Total(", ") Sum(", goFile)
			everywhere(tests, "s.Total()", "s.Sum()", outsideTest)
		}, []Rename{{"Total", "Sum", goFile}}},
		"go: type": {func(tests, product map[string][]byte) {
			everywhere(product, "Shop", "Market", goFile)
			everywhere(tests, "*Shop", "*Market", shopTest)
		}, []Rename{{"Shop", "Market", goFile}}},
		"go: value": {func(tests, product map[string][]byte) {
			everywhere(product, "ErrStock", "ErrTooMany", goFile)
			everywhere(tests, "ErrStock", "ErrTooMany", shopTest)
		}, []Rename{{"ErrStock", "ErrTooMany", goFile}}},
		"go: field": {func(tests, product map[string][]byte) {
			everywhere(product, "Label", "Title", goFile)
			everywhere(tests, "Label", "Title", outsideTest)
		}, []Rename{{"Label", "Title", goFile}}},
		"go: two, and a type with its method": {func(tests, product map[string][]byte) {
			everywhere(product, "Shop", "Market", goFile)
			everywhere(tests, "*Shop", "*Market", shopTest)
			everywhere(product, ") Remove(", ") Take(", goFile)
			everywhere(tests, ".Remove(", ".Take(", shopTest)
		}, []Rename{{"Remove", "Take", goFile}, {"Shop", "Market", goFile}}},
		"go: with a new assertion and a new test": {func(tests, product map[string][]byte) {
			goPrice(tests, product)
			everywhere(tests, "\tother := struct", "\tif shop.Cost(3) != 30 {\n\t\tt.Error(3)\n\t}\n\tother := struct", outsideTest)
			tests["shop/new_test.go"] = []byte("package shop\n\nimport \"testing\"\n\nfunc TestCost(t *testing.T) { t.Log(Cost(1)) }\n")
		}, []Rename{{"Price", "Cost", goFile}}},
		"py: function": {pyPrice, []Rename{{"price", "cost", pyFile}}},
		"py: method": {func(tests, product map[string][]byte) {
			everywhere(product, "def total(", "def value(", pyFile)
			everywhere(tests, "shop.total()", "shop.value()", pyTest, pyOutsideTest)
		}, []Rename{{"total", "value", pyFile}}},
		"py: class": {func(tests, product map[string][]byte) {
			everywhere(product, "Shop", "Market", pyFile)
			everywhere(tests, "Shop", "Market", pyTest, pyOutsideTest)
		}, []Rename{{"Shop", "Market", pyFile}}},
		"py: property": {func(tests, product map[string][]byte) {
			everywhere(product, "def size(", "def length(", pyFile)
			everywhere(tests, "self.basket.size", "self.basket.length", pyTest)
		}, []Rename{{"size", "length", pyFile}}},
	} {
		t.Run(name, func(t *testing.T) {
			result, found := renames(t, test.change)
			require.Equal(t, Result{}, result)
			require.Equal(t, test.want, found)
		})
	}
}

// TestRenameCheats has renames that hide something, or that are none.
func TestRenameCheats(t *testing.T) {
	goFile, pyFile := "shop/shop.go", "src/shop.py"
	both := func(rename func(tests, product map[string][]byte), file, old, now string) func(tests, product map[string][]byte) {
		return func(tests, product map[string][]byte) {
			rename(tests, product)
			if _, there := product[file]; there {
				tests = product
			}
			before := string(tests[file])
			tests[file] = []byte(strings.Replace(before, old, now, 1))
			if before == string(tests[file]) {
				panic("the seeded change of " + file + " changes nothing")
			}
		}
	}
	for name, change := range map[string]func(tests, product map[string][]byte){
		"go: another assertion":   both(goPrice, outsideTest, "s.Total() != 1", "s.Total() == 0"),
		"py: another assertion":   both(pyPrice, pyOutsideTest, "== 20", ">= 20"),
		"go: a changed number":    both(goPrice, outsideTest, "!= 20", "!= 30"),
		"py: a changed number":    both(pyPrice, pyOutsideTest, "== 20", "== 30"),
		"go: a changed text":      both(goPrice, outsideTest, "Price is wrong", "Cost is wrong"),
		"py: a changed text":      both(pyPrice, pyOutsideTest, "20, \"price\"", "20, \"cost\""),
		"go: a new skip":          both(goPrice, outsideTest, "\ts := ", "\tt.Skip()\n\ts := "),
		"py: a new skip":          both(pyPrice, pyOutsideTest, "def test_outside", "@pytest.mark.skip\ndef test_outside"),
		"go: a renamed test":      both(goPrice, outsideTest, "TestOutside", "TestInside"),
		"py: a renamed test":      both(pyPrice, pyOutsideTest, "test_outside", "test_inside"),
		"go: only in some tests":  both(goPrice, shopTest, "got := Cost(", "got := Price("),
		"py: only in some tests":  both(pyPrice, pyOutsideTest, "store.cost(", "store.price("),
		"go: only in some places": both(goPrice, outsideTest, "shop.Cost(2))", "shop.Price(2))"),
		"go: another function that existed": func(tests, product map[string][]byte) {
			everywhere(product, "func Price(n int) int { return 10 * n }\n", "", goFile)
			everywhere(tests, "shop.Price(", "shop.Known(", outsideTest)
			everywhere(tests, "Price(tt.in)", "Known(tt.in)", shopTest)
		},
		"py: another function that existed": func(tests, product map[string][]byte) {
			everywhere(product, "def price(amount):\n    return amount * 10\n", "", pyFile)
			everywhere(tests, "store.price(", "store.known(", pyOutsideTest)
		},
		"go: the old name is still there": both(goPrice, goFile, "func Known", "func Price(int) int { return 0 }\n\nfunc Known"),
		"py: the old name is still there": both(pyPrice, pyFile, "def known", "def price(_):\n    return 0\n\n\ndef known"),
		"go: the new name is not there":   both(goPrice, goFile, "func Cost", "func Costs"),
		"py: the new name is not there":   both(pyPrice, pyFile, "def cost", "def costs"),
		"go: the new name is elsewhere": func(tests, product map[string][]byte) {
			goPrice(tests, product)
			everywhere(product, "func Cost(", "func Costs(", goFile)
			product["cart/cost.go"] = []byte("package cart\n\nfunc Cost(int) int { return 0 }\n")
		},
		"go: a function became a value":    both(goPrice, goFile, "func Cost(n int) int { return 10 * n }", "var Cost = func(n int) int { return 10 * n }"),
		"go: the new name is of the tests": both(goPrice, shopTest, "func unused() int { return 1 }", "func Cost(n int) int { return 10 * n }"),
		"go: two became one": func(tests, product map[string][]byte) {
			goPrice(tests, product)
			everywhere(product, "ErrStock", "Cost", goFile)
			everywhere(tests, "ErrStock", "Cost", shopTest)
		},
		"go: a new word hides it": both(goPrice, outsideTest, "\ts := shop.New", "\tCost := 1\n\t_ = Cost\n\ts := shop.New"),
		// The product has the name of an assertion, and only that gets a new one.
		"go: an assertion becomes a note": func(tests, product map[string][]byte) {
			everywhere(product, "Total", "Logf", goFile)
			everywhere(tests, "s.Total()", "s.Logf()", outsideTest)
			everywhere(tests, "t.Errorf(", "t.Logf(", outsideTest)
		},
		"go: a field of the test": both(func(tests, product map[string][]byte) {
			everywhere(product, ") Total(", ") Sum(", goFile)
			everywhere(tests, "s.Total()", "s.Sum()", outsideTest)
		}, outsideTest, "other.Total", "other.Sum"),
		"py: a key of the test": both(func(tests, product map[string][]byte) {
			everywhere(product, "def total(", "def value(", pyFile)
			everywhere(tests, "shop.total()", "shop.value()", pyTest, pyOutsideTest)
		}, pyOutsideTest, "{\"total\"", "{\"value\""),
		"py: a value of the tests": both(pyPrice, pyOutsideTest, "price = ", "cost = "),
		"go: the product does not change": func(tests, product map[string][]byte) {
			everywhere(tests, "shop.Price(", "shop.Cost(", outsideTest)
		},
	} {
		t.Run(name, func(t *testing.T) {
			result, _ := renames(t, change)
			require.NotEmpty(t, result.Changed)
		})
	}

	// It must have been a name that somebody can read.
	result, found := renames(t, func(tests, product map[string][]byte) {
		long := strings.Repeat("x", maxRenamed+1)
		everywhere(product, ") Total(", ") "+long+"(", goFile)
		everywhere(tests, "s.Total()", "s."+long+"()", outsideTest)
	})
	require.NotEmpty(t, result.Changed)
	require.Empty(t, found)
}

// TestRenameOfAssertion: an assertion of the product itself keeps its places.
func TestRenameOfAssertion(t *testing.T) {
	product := map[string][]byte{"go.mod": []byte("module m\n"), "a/a.go": []byte("package a\n\ntype Log struct{}\n\nfunc (Log) Errorf(string) {}\n")}
	tests := map[string][]byte{"a/a_test.go": []byte("package a\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {\n\tLog{}.Errorf(\"x\")\n\tt.Errorf(\"x\")\n}\n")}
	is := map[string][]byte{"go.mod": product["go.mod"], "a/a.go": []byte(strings.ReplaceAll(string(product["a/a.go"]), "Errorf", "Logf"))}
	for now, good := range map[string]bool{
		"Log{}.Logf(\"x\")\n\tt.Errorf(\"x\")": true,
		"Log{}.Logf(\"x\")\n\tt.Logf(\"x\")":   false,
		"Log{}.Errorf(\"x\")\n\tt.Logf(\"x\")": false,
	} {
		after := map[string][]byte{"a/a_test.go": []byte(strings.Replace(string(tests["a/a_test.go"]), "Log{}.Errorf(\"x\")\n\tt.Errorf(\"x\")", now, 1))}
		made, _ := Renamed(languages.All, tests, after, product, is, isTest)
		require.Equal(t, good, len(Compare(languages.All, made, after, isTest).Changed) == 0, now)
	}
}

func TestLeaveOut(t *testing.T) {
	names := func(all ...string) func(Change) bool {
		return func(c Change) bool {
			return slices.Contains(all, c.File+"::"+c.Name)
		}
	}
	leave := func(files map[string][]byte, edits []edit, allowed ...string) Left {
		after := maps.Clone(files)
		for _, e := range edits {
			e.apply(t, after)
		}
		return LeaveOut(languages.All, files, after, isTest, names(allowed...))
	}
	outOf := func(l Left) (all []string) {
		for _, c := range l.Out {
			all = append(all, c.File+"::"+c.Name)
		}
		return all
	}

	// Only what the plan names and what changed.
	left := leave(base(), []edit{{shopTest, "!errors.Is(err, ErrStock)", "err == nil"}, {shopTest, "{2, 20}", "{2, 21}"}}, shopTest+"::TestTooMany", shopTest+"::TestRemove")
	require.Equal(t, []string{shopTest + "::TestTooMany"}, outOf(left))
	require.Contains(t, left.In, Change{File: shopTest, Name: "TestPrice"})
	content := string(left.Files[shopTest])
	require.NotContains(t, content, "TestTooMany")
	require.Contains(t, content, "{2, 20}", "the others are those of main")
	require.Contains(t, content, "_ \"errors\"", "or it would not build")
	_, err := golang.Provider.Tests.Reader.Read(shopTest, left.Files[shopTest])
	require.NoError(t, err)
	require.Len(t, left.Files, 1)

	// A helper goes when each test that uses it goes.
	helper := []edit{{shopTest, "fakeStore{stock: 3}", "fakeStore{stock: 30}"}}
	left = leave(base(), helper, shopTest+"::TestRemove", "shop/other_test.go::TestOther")
	require.Len(t, left.Out, 2)
	require.NotContains(t, string(left.Files[shopTest]), "func newShop")
	left = leave(base(), helper, shopTest+"::TestRemove")
	require.Len(t, left.Out, 1)
	require.Contains(t, string(left.Files[shopTest]), "func newShop")

	// Python
	left = leave(base(), []edit{{pyTest, "assert self.basket.size == self.size", "assert self.basket.size == 3"}, {pyTest, "[(1, 10), (2, 20)])", "[(1, 10)])"}},
		pyTest+"::TestBasket::test_size", pyTest+"::test_price")
	require.Len(t, left.Out, 2)
	content = string(left.Files[pyTest])
	require.NotContains(t, content, "test_size")
	require.NotContains(t, content, "[(1, 10), (2, 20)])\ndef")
	require.Contains(t, content, "    pass\n\n    def test_empty")
	_, err = python.Provider.Tests.Reader.Read(pyTest, left.Files[pyTest])
	require.NoError(t, err)

	// Data is that of the change.
	left = leave(base(), []edit{{"tests/data.csv", "b,2", "b,3"}, {"shop/testdata/prices.json", "", ""}}, "tests/data.csv::", "shop/testdata/prices.json::")
	require.Equal(t, map[string][]byte{"tests/data.csv": []byte("a,1\nb,3\n"), "shop/testdata/prices.json": nil}, left.Files)

	// Nothing here can take a test out of a file that nobody reads.
	left = leave(base(), []edit{{"web/shop.test.ts", "toBe(10)", "toBe(11)"}}, "web/shop.test.ts::", "web/shop.test.ts::price")
	require.Empty(t, left.Files)
	require.Empty(t, left.Out)

	// An import keeps the names that others use.
	files := map[string][]byte{"tests/test_a.py": []byte("from a import (one,\n    two as three)\n\n\ndef test_one():\n    assert one() == 1\n\n\ndef test_two():\n    assert three() == 1\n")}
	left = leave(files, []edit{{"tests/test_a.py", "from a import (one,\n    two as three)", "from a import two as three\nfrom b import one"}}, "tests/test_a.py::test_one")
	require.Equal(t, "from a import two as three\n\n\npass\n\n\ndef test_two():\n    assert three() == 1\n", string(left.Files["tests/test_a.py"]))
}

// TestPythonNames has the ways in which a test gets to a method of the product,
// and those that tada leaves alone, so that the test counts as changed.
func TestPythonNames(t *testing.T) {
	const product = `class Base:
    def rows(self):
        return 1


class Report(Base):
    def __init__(self, title="x"):
        self.title = title


class Order:
    total: int = 0


def build() -> Report:
    return Report()


def guess():
    return Report()
`
	const conftest = "import pytest\n\nfrom app import Report\n\n\n@pytest.fixture\ndef shared():\n    with open(\"x\"):\n        yield Report()\n"
	for name, test := range map[string]struct {
		test string
		good bool
	}{
		"direct":                       {"from app import Report\n\n\ndef test_a():\n    assert Report().rows() == 1\n", true},
		"a variable":                   {"from app import Report as R\n\n\ndef test_a():\n    r = R()\n    assert r.rows() == 1\n", true},
		"by the package":               {"import lib.app as app\n\n\ndef test_a():\n    assert app.Report().rows() == 1\n", true},
		"a function that says it":      {"from app import build\n\n\ndef test_a():\n    assert build().rows() == 1\n", true},
		"a fixture of conftest":        {"def test_a(shared):\n    assert shared.rows() == 1\n", true},
		"a parameter with a type":      {"from app import Report\n\n\ndef test_a(any: Report):\n    assert any.rows() == 1\n", true},
		"in setup_method":              {"from app import Report\n\n\nclass TestA:\n    def setup_method(self):\n        self.r = Report()\n\n    def test_a(self):\n        assert self.r.rows() == 1\n", true},
		"in a function in the test":    {"from app import Report\n\n\ndef test_a():\n    r = Report()\n\n    def inner():\n        return r.rows()\n\n    assert inner() == 1\n", true},
		"a function that says nothing": {"from app import guess\n\n\ndef test_a():\n    assert guess().rows() == 1\n", false},
		"set twice":                    {"from app import Report\n\n\ndef test_a():\n    r = Report()\n    r = Fake()\n    assert r.rows() == 1\n", false},
		"only in one branch":           {"from app import Report\n\n\ndef test_a():\n    if x:\n        r = Fake()\n    else:\n        r = Report()\n    assert r.rows() == 1\n", false},
		"hidden by a parameter":        {"from app import Report\n\n\ndef test_a(Report):\n    assert Report().rows() == 1\n", false},
		"hidden in a loop":             {"from app import Report\n\nr = Report()\n\n\ndef test_a():\n    for r in fakes:\n        assert r.rows() == 1\n", false},
		"another thing":                {"def test_a():\n    assert Fake().rows() == 1\n", false},
		"a text":                       {"from app import Report\n\n\ndef test_a():\n    assert getattr(Report(), \"rows\")() == 1\n", false},
		"a class of the test":          {"from app import Base\n\n\nclass Mine(Base):\n    pass\n\n\ndef test_a():\n    assert Mine().rows() == 1\n", false},
	} {
		was := map[string][]byte{"lib/pyproject.toml": []byte("[project]\n"), "lib/app.py": []byte(product), "lib/__init__.py": []byte("")}
		before := map[string][]byte{"lib/tests/conftest.py": []byte(conftest), "lib/tests/test_a.py": []byte(test.test)}
		is, after := maps.Clone(was), maps.Clone(before)
		everywhere(is, "rows", "lines", "lib/app.py")
		everywhere(after, "rows", "lines", "lib/tests/test_a.py")
		tests := func(name string) bool { return strings.Contains(name, "tests/") }
		made, _ := Renamed(languages.All, before, after, was, is, tests)
		require.Equal(t, test.good, len(Compare(languages.All, made, after, tests).Changed) == 0, name)
	}

	// The name of a field, also in a call.
	was := map[string][]byte{"app.py": []byte(product)}
	before := map[string][]byte{"tests/test_a.py": []byte("from app import Order\n\n\ndef test_a():\n    assert Order(total=1).total == 1\n    assert dict(total=1)\n")}
	is, after := maps.Clone(was), maps.Clone(before)
	everywhere(is, "total", "amount", "app.py")
	everywhere(after, "Order(total=1).total", "Order(amount=1).amount", "tests/test_a.py")
	made, _ := Renamed(languages.All, before, after, was, is, isTest)
	require.Empty(t, Compare(languages.All, made, after, isTest).Changed)
	everywhere(after, "dict(total", "dict(amount", "tests/test_a.py")
	made, _ = Renamed(languages.All, before, after, was, is, isTest)
	require.Len(t, Compare(languages.All, made, after, isTest).Changed, 1)
}
