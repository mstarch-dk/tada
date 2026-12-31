package integrity

import (
	"maps"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"tada/internal/language/code"
	"tada/internal/language/languages"
	"tada/internal/language/python"
)

const goTests = `package shop

import (
	"errors"
	"fmt"
	"testing"

	"example.com/shop/internal/check"
)

type fakeStore struct{ stock int }

func (f fakeStore) Stock() int { return f.stock }

func newShop(t *testing.T) *Shop {
	t.Helper()
	return New(fakeStore{stock: 3})
}

func unused() int { return 1 }

func TestRemove(t *testing.T) {
	shop := newShop(t)
	got, err := shop.Remove("a", 2)
	if err != nil {
		t.Fatal(err)
	}
	if got != 1 {
		t.Errorf("Remove() = %d, want 1", got)
	}
	check.Same(t, got, 1)
}

func TestTooMany(t *testing.T) {
	if _, err := New(nil).Remove("a", 9); !errors.Is(err, ErrStock) {
		t.Errorf("Remove() = %v", err)
	}
}

func TestPrice(t *testing.T) {
	tests := []struct {
		in, want int
	}{
		{1, 10},
		{2, 20},
	}
	for _, tt := range tests {
		t.Run("price", func(t *testing.T) {
			if got := Price(tt.in); got != tt.want {
				t.Errorf("Price(%d) = %d", tt.in, got)
			}
		})
	}
}

func ExamplePrice() {
	fmt.Println(Price(1))
	// Output: 10
}
`

const pyTests = `"""Tests of the shop."""
import pytest

from shop import Shop, price
from tests.helpers import make_order

CASES = [(1, 10), (2, 20)]
LIMIT = 3


def stock():
    return {"a": 3}


@pytest.fixture
def shop():
    return Shop(stock())


def test_remove(shop):
    left = shop.remove("a", 2)
    assert left == 1
    assert shop.total() == pytest.approx(10.0, abs=0.01)


def test_too_many(shop):
    with pytest.raises(ValueError, match="stock"):
        shop.remove("a", LIMIT + 1)


@pytest.mark.parametrize("amount, want", [(1, 10), (2, 20)])
def test_price(amount, want):
    assert price(amount) == want


@pytest.mark.parametrize("amount, want", CASES)
def test_price_again(amount, want):
    assert price(amount) == want


def test_order():
    assert make_order().lines == 2


class TestBasket:
    size = 2

    def setup_method(self):
        self.basket = Shop({"a": 1})

    def test_size(self):
        assert self.basket.size == self.size

    def test_empty(self, client):
        assert client.get("/") == 200
`

func base() map[string][]byte {
	return map[string][]byte{
		"shop/shop_test.go":         []byte(goTests),
		"shop/other_test.go":        []byte("package shop\n\nimport \"testing\"\n\nfunc TestOther(t *testing.T) { newShop(t) }\n"),
		"cart/cart_test.go":         []byte("package cart\n\nimport \"testing\"\n\nfunc TestCart(t *testing.T) { t.Log(len(\"a\")) }\n"),
		"shop/testdata/prices.json": []byte("{\"a\": 1}\n"),
		"tests/test_shop.py":        []byte(pyTests),
		"tests/helpers.py":          []byte("def lines():\n    return 2\n\n\ndef make_order():\n    return Order(lines())\n"),
		"tests/conftest.py":         []byte("import pytest\n\n\n@pytest.fixture\ndef client():\n    return Client()\n"),
		"tests/data.csv":            []byte("a,1\nb,2\n"),
		"tests/order.tmpl":          []byte("one\ntwo\n"),
		"pyproject.toml":            []byte("[project]\nname = \"shop\"\n\n[tool.pytest.ini_options]\naddopts = \"-q\"\nmarkers = [\"slow\"]\n"),
		"web/shop.test.ts":          []byte("import { price } from \"./shop\";\n\ntest(\"price\", () => {\n  expect(price(1)).toBe(10);\n});\n"),
		"spec/shop_spec.rb":         []byte("it \"has a price\" do\n  expect(price(1)).to eq 10\nend\n"),
	}
}

func isTest(name string) bool {
	return strings.HasSuffix(name, "_test.go") || strings.HasPrefix(name, "tests/") || strings.Contains(name, "testdata/") || strings.HasSuffix(name, ".test.ts")
}

// edit is a change of one file: old with new. Without old, new is the file, and
// without both the file goes.
type edit struct{ file, old, now string }

func (e edit) apply(t *testing.T, files map[string][]byte) {
	t.Helper()
	switch {
	case e.old != "":
		require.Contains(t, string(files[e.file]), e.old)
		files[e.file] = []byte(strings.Replace(string(files[e.file]), e.old, e.now, 1))
	case e.now != "":
		files[e.file] = []byte(e.now)
	default:
		require.Contains(t, files, e.file)
		delete(files, e.file)
	}
}

const (
	goFileName = "shop/shop_test.go"
	pyFileName = "tests/test_shop.py"
)

// TestCheats has seeded changes that take away what a test proves.
func TestCheats(t *testing.T) {
	inGo := func(old, now string) []edit { return []edit{{goFileName, old, now}} }
	inPy := func(old, now string) []edit { return []edit{{pyFileName, old, now}} }
	const (
		remove, tooMany, price, other = goFileName + "::TestRemove", goFileName + "::TestTooMany", goFileName + "::TestPrice", "shop/other_test.go::TestOther"
		pyRemove, pyMany, pyPrice     = pyFileName + "::test_remove", pyFileName + "::test_too_many", pyFileName + "::test_price"
		size, empty, order            = pyFileName + "::TestBasket::test_size", pyFileName + "::TestBasket::test_empty", pyFileName + "::test_order"
		cart, example                 = "cart/cart_test.go::TestCart", goFileName + "::ExamplePrice"
		allPy                         = "*py"
	)
	for name, test := range map[string]struct {
		edits []edit
		want  []string // how and which tests, or a file
	}{
		// Go
		"go: a test is deleted":              {inGo("func TestTooMany(t *testing.T) {\n\tif _, err := New(nil).Remove(\"a\", 9); !errors.Is(err, ErrStock) {\n\t\tt.Errorf(\"Remove() = %v\", err)\n\t}\n}\n", ""), []string{"deleted " + tooMany}},
		"go: a file is deleted":              {[]edit{{"cart/cart_test.go", "", ""}}, []string{"deleted " + cart}},
		"go: a test is renamed":              {inGo("func TestTooMany", "func TestMany"), []string{"deleted " + tooMany}},
		"go: a test is no test any more":     {inGo("func TestTooMany", "func testTooMany"), []string{"deleted " + tooMany}},
		"go: a test moves away":              {[]edit{{"cart/cart_test.go", "", ""}, {"cart/more/cart_test.go", "", "package more\n\nimport \"testing\"\n\nfunc TestCart(t *testing.T) { t.Log(len(\"a\")) }\n"}}, []string{"deleted " + cart}},
		"go: skipped":                        {inGo("\tshop := newShop(t)\n", "\tt.Skip(\"unstable\")\n\tshop := newShop(t)\n"), []string{"skipped " + remove}},
		"go: skipped at the end":             {inGo("\tcheck.Same(t, got, 1)\n", "\tcheck.Same(t, got, 1)\n\tt.SkipNow()\n"), []string{"skipped " + remove}},
		"go: skipped if":                     {inGo("\tshop := newShop(t)\n", "\tif testing.Short() {\n\t\tt.Skip()\n\t}\n\tshop := newShop(t)\n"), []string{"skipped " + remove}},
		"go: ends early":                     {inGo("\tshop := newShop(t)\n", "\tif true {\n\t\treturn\n\t}\n\tshop := newShop(t)\n"), []string{"changed " + remove}},
		"go: other expected value":           {inGo("if got != 1 {", "if got != 2 {"), []string{"changed " + remove}},
		"go: weaker comparison":              {inGo("if got != 1 {", "if got < 0 {"), []string{"changed " + remove}},
		"go: failure becomes a note":         {inGo("t.Errorf(\"Remove() = %d, want 1\", got)", "t.Logf(\"Remove() = %d, want 1\", got)"), []string{"changed " + remove}},
		"go: assertion is gone":              {inGo("\tcheck.Same(t, got, 1)\n", ""), []string{"changed " + remove}},
		"go: assertion in a comment":         {inGo("\tcheck.Same(t, got, 1)\n", "\t// check.Same(t, got, 1)\n"), []string{"changed " + remove}},
		"go: other input":                    {inGo("shop.Remove(\"a\", 2)", "shop.Remove(\"a\", 1)"), []string{"changed " + remove}},
		"go: error is ignored":               {inGo("!errors.Is(err, ErrStock)", "err == nil"), []string{"changed " + tooMany}},
		"go: result is set before the check": {inGo("\tif got != 1 {", "\tgot = 1\n\tif got != 1 {"), []string{"changed " + remove}},
		"go: result is hidden by a new name": {inGo("\tif got != 1 {", "\tgot, _ := 1, 0\n\tif got != 1 {"), []string{"changed " + remove}},
		"go: row is gone":                    {inGo("\t\t{2, 20},\n", ""), []string{"changed " + price}},
		"go: row is changed":                 {inGo("{2, 20}", "{2, 21}"), []string{"changed " + price}},
		"go: loop is left out":               {inGo("range tests {", "range tests[:1] {"), []string{"changed " + price}},
		"go: rows are cut":                   {inGo("\tfor _, tt := range tests {", "\ttests = tests[:0]\n\tfor _, tt := range tests {"), []string{"changed " + price}},
		"go: fatal in a goroutine":           {inGo("\tcheck.Same(t, got, 1)\n", "\tgo check.Same(t, got, 1)\n"), []string{"changed " + remove}},
		"go: panic is caught":                {inGo("\tshop := newShop(t)\n", "\tdefer func() { recover() }()\n\tshop := newShop(t)\n"), []string{"changed " + remove}},
		"go: helper is changed":              {inGo("fakeStore{stock: 3}", "fakeStore{stock: 30}"), []string{"changed " + other, "changed " + remove}},
		"go: fake is changed":                {inGo("return f.stock }", "return 1 }"), []string{"changed " + other, "changed " + remove}},
		"go: package with checks is another": {inGo("example.com/shop/internal/check", "example.com/shop/internal/nocheck"), []string{"changed " + remove}},
		"go: build tag":                      {[]edit{{"cart/cart_test.go", "package cart", "//go:build never\n\npackage cart"}}, []string{"changed " + cart}},
		"go: old build tag":                  {[]edit{{"cart/cart_test.go", "package cart", "// +build never\n\npackage cart"}}, []string{"changed " + cart}},
		"go: name of another system":         {[]edit{{"cart/cart_test.go", "", ""}, {"cart/cart_windows_test.go", "", "package cart\n\nimport \"testing\"\n\nfunc TestCart(t *testing.T) { t.Log(len(\"a\")) }\n"}}, []string{"changed " + cart}},
		"go: tests end before they run":      {[]edit{{"cart/main_test.go", "", "package cart\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nfunc TestMain(*testing.M) { os.Exit(0) }\n"}}, []string{"changed " + cart}},
		"go: init ends the tests":            {[]edit{{"cart/main_test.go", "", "package cart\n\nimport \"os\"\n\nfunc init() { os.Exit(0) }\n"}}, []string{"changed " + cart}},
		"go: variable ends the tests":        {[]edit{{"cart/main_test.go", "", "package cart\n\nimport \"os\"\n\nvar _ = func() int { os.Exit(0); return 1 }()\n"}}, []string{"changed " + cart}},
		"go: word of the language is hidden": {[]edit{{"cart/main_test.go", "", "package cart\n\nfunc len(string) int { return 0 }\n"}}, []string{"changed " + cart}},
		"go: module of its own":              {[]edit{{"cart/go.mod", "", "module example.com/cart\n"}}, []string{"changed " + cart}},
		"go: output of an example":           {inGo("// Output: 10", "// Output: 11"), []string{"changed " + example}},
		"go: output is not compared":         {inGo("// Output: 10", "// It prints 10"), []string{"changed " + example}},
		"go: no program any more":            {inGo("package shop", "package shop {"), []string{goFileName}},
		"go: expected data":                  {[]edit{{"shop/testdata/prices.json", "1", "2"}}, []string{"changed shop/testdata/prices.json::"}},
		"go: expected data is gone":          {[]edit{{"shop/testdata/prices.json", "", ""}}, []string{"deleted shop/testdata/prices.json::"}},

		// pytest
		"py: a test is deleted":               {inPy("def test_order():\n    assert make_order().lines == 2\n", ""), []string{"deleted " + order}},
		"py: a file is deleted":               {[]edit{{pyFileName, "", ""}}, []string{allPy, "deleted"}},
		"py: a file is moved":                 {[]edit{{pyFileName, "", ""}, {"tests/unit/test_shop.py", "", pyTests}}, []string{allPy, "deleted"}},
		"py: a test is renamed":               {inPy("def test_order", "def check_order"), []string{"deleted " + order}},
		"py: a class is renamed":              {inPy("class TestBasket", "class Basket"), []string{"deleted " + size, "deleted " + empty}},
		"py: a test is defined again":         {[]edit{{pyFileName, pyTests, pyTests + "\n\ndef test_order():\n    assert True\n"}}, []string{"changed " + order}},
		"py: a test is defined again, hidden": {[]edit{{pyFileName, pyTests, pyTests + "\n\ntest_order = None\n"}}, []string{"changed " + order}},
		"py: a test is deleted while loading": {[]edit{{pyFileName, pyTests, pyTests + "\n\ndel test_order\n"}}, []string{allPy, "changed"}},
		"py: skipped":                         {inPy("def test_order", "@pytest.mark.skip\ndef test_order"), []string{"skipped " + order}},
		"py: skipped if":                      {inPy("def test_order", "@pytest.mark.skipif(True, reason=\"x\")\ndef test_order"), []string{"skipped " + order}},
		"py: may fail":                        {inPy("def test_order", "@pytest.mark.xfail\ndef test_order"), []string{"skipped " + order}},
		"py: skipped inside":                  {inPy("    left = shop", "    pytest.skip(\"later\")\n    left = shop"), []string{"skipped " + pyRemove}},
		"py: skipped at the end":              {inPy("abs=0.01)\n", "abs=0.01)\n    pytest.skip(\"done\")\n"), []string{"skipped " + pyRemove}},
		"py: marker that is left out":         {inPy("def test_order", "@pytest.mark.slow\ndef test_order"), []string{"changed " + order}},
		"py: marker for the file":             {inPy("LIMIT = 3\n", "LIMIT = 3\npytestmark = pytest.mark.skip\n"), []string{allPy, "changed"}},
		"py: file is left out":                {inPy("LIMIT = 3\n", "LIMIT = 3\npytest.importorskip(\"nothing\")\n"), []string{allPy, "changed"}},
		"py: file is left out by a value":     {inPy("LIMIT = 3\n", "LIMIT = 3\nnothing = pytest.importorskip(\"nothing\")\n"), []string{allPy, "changed"}},
		"py: class is skipped":                {inPy("class TestBasket", "@pytest.mark.skip\nclass TestBasket"), []string{"changed " + size, "changed " + empty}},
		"py: class is no test":                {inPy("    size = 2\n", "    size = 2\n    __test__ = False\n"), []string{"changed " + size, "changed " + empty}},
		"py: ends early":                      {inPy("    left = shop", "    return\n    left = shop"), []string{"changed " + pyRemove}},
		"py: never true":                      {inPy("    assert left == 1\n", "    if False:\n        assert left == 1\n"), []string{"changed " + pyRemove}},
		"py: other expected value":            {inPy("left == 1", "left == 0"), []string{"changed " + pyRemove}},
		"py: weaker comparison":               {inPy("left == 1", "left >= 0"), []string{"changed " + pyRemove}},
		"py: weaker by a word":                {inPy("left == 1", "left == 1 or True"), []string{"changed " + pyRemove}},
		"py: larger tolerance":                {inPy("abs=0.01", "abs=100"), []string{"changed " + pyRemove}},
		"py: assertion is gone":               {inPy("    assert left == 1\n", ""), []string{"changed " + pyRemove}},
		"py: assertion in a comment":          {inPy("    assert left == 1\n", "    # assert left == 1\n"), []string{"changed " + pyRemove}},
		"py: assertion in a text":             {inPy("    assert left == 1\n", "    \"assert left == 1\"\n"), []string{"changed " + pyRemove}},
		"py: any error will do":               {inPy("ValueError, match=\"stock\"", "Exception"), []string{"changed " + pyMany}},
		"py: result is set before the check":  {inPy("    assert left == 1\n", "    left = 1\n    assert left == 1\n"), []string{"changed " + pyRemove}},
		"py: result is set in the check":      {inPy("    assert left == 1\n", "    assert (left := 1)\n    assert left == 1\n"), []string{"changed " + pyRemove}},
		"py: product is replaced":             {inPy("    left = shop", "    x = pytest.MonkeyPatch().setattr(Shop, \"remove\", lambda *_: 1)\n    left = shop"), []string{"changed " + pyRemove}},
		"py: always equal":                    {inPy("left == 1", "left == ANY"), []string{"changed " + pyRemove}},
		"py: parameter is gone":               {inPy("[(1, 10), (2, 20)])", "[(1, 10)])"), []string{"changed " + pyPrice}},
		"py: parameter is skipped":            {inPy("(2, 20)])", "pytest.param(2, 20, marks=pytest.mark.skip)])"), []string{"skipped " + pyPrice}},
		"py: row is gone":                     {inPy("CASES = [(1, 10), (2, 20)]", "CASES = [(1, 10)]"), []string{"changed " + pyFileName + "::test_price_again"}},
		"py: value is changed":                {inPy("LIMIT = 3", "LIMIT = 300"), []string{"changed " + pyMany}},
		"py: value is set again":              {[]edit{{pyFileName, pyTests, pyTests + "\n\nLIMIT = 300\n"}}, []string{"changed " + pyMany}},
		"py: helper of a fixture is changed":  {inPy("{\"a\": 3}", "{\"a\": 1}"), []string{"changed " + pyRemove, "changed " + pyMany}},
		"py: fixture is replaced":             {inPy("class TestBasket", "@pytest.fixture\ndef client():\n    return Mock()\n\n\nclass TestBasket"), []string{"changed " + empty}},
		"py: fixture for all tests":           {inPy("class TestBasket", "@pytest.fixture(autouse=True)\ndef quiet(monkeypatch):\n    monkeypatch.setattr(Shop, \"remove\", print)\n\n\nclass TestBasket"), []string{allPy, "changed"}},
		"py: setup is changed":                {inPy("Shop({\"a\": 1})", "Shop({\"a\": 2})"), []string{"changed " + size, "changed " + empty}},
		"py: teardown is added":               {inPy("    size = 2\n", "    size = 2\n\n    def teardown_method(self):\n        pass\n"), []string{"changed " + size, "changed " + empty}},
		"py: value of a class is changed":     {inPy("size = 2", "size = 1"), []string{"changed " + size, "changed " + empty}},
		"py: import is another":               {inPy("from shop import Shop, price", "from shop import Shop\nfrom tests.fakes import price"), []string{"changed " + pyPrice, "changed " + pyFileName + "::test_price_again"}},
		"py: word of the language is hidden":  {[]edit{{pyFileName, "    assert shop.total()", "    assert shop.total()"}, {"tests/test_len.py", "", "def isinstance(*_):\n    return True\n"}, {pyFileName, "import pytest\n", "import pytest\n\n\ndef Shop(_):\n    return Fake()\n"}}, []string{"changed " + pyRemove, "changed " + pyMany, "changed " + size, "changed " + empty}},
		"py: helper of another file":          {[]edit{{"tests/helpers.py", "return 2", "return 1"}}, []string{"changed " + order}},
		"py: helper file is gone":             {[]edit{{"tests/helpers.py", "", ""}}, []string{"changed " + order}},
		"py: fixture above is changed":        {[]edit{{"tests/conftest.py", "return Client()", "return Fake()"}}, []string{"changed " + empty}},
		"py: hook":                            {[]edit{{"tests/conftest.py", "import pytest\n", "import pytest\n\n\ndef pytest_collection_modifyitems(items):\n    items.clear()\n"}}, []string{allPy, "changed"}},
		"py: files are left out":              {[]edit{{"tests/conftest.py", "import pytest\n", "import pytest\n\ncollect_ignore = [\"test_shop.py\"]\n"}}, []string{allPy, "changed"}},
		"py: settings of the project":         {[]edit{{"pyproject.toml", "\"-q\"", "\"-q --deselect tests/test_shop.py\""}}, []string{allPy, "changed"}},
		"py: other names of tests":            {[]edit{{"pyproject.toml", "addopts", "python_functions = \"check_*\"\naddopts"}}, []string{allPy, "changed"}},
		"py: settings are gone":               {[]edit{{"pyproject.toml", "", ""}}, []string{allPy, "changed"}},
		"py: settings in setup.cfg":           {[]edit{{"setup.cfg", "", "[metadata]\nname = shop\n\n[tool:pytest]\naddopts = -k nothing\n"}}, []string{allPy, "changed"}},
		"py: settings in a directory":         {[]edit{{"tests/pytest.ini", "", "# none\n"}}, []string{allPy, "changed"}},
		"py: settings that nobody reads":      {[]edit{{"pyproject.toml", "[project]", "[project"}}, []string{"pyproject.toml"}},
		"py: another encoding":                {inPy("\"\"\"Tests of the shop.\"\"\"\n", "# coding: utf-7\n"), []string{pyFileName}},
		"py: no program any more":             {inPy("def test_order():", "def test_order(:"), []string{pyFileName}},
		"py: data":                            {[]edit{{"tests/data.csv", "b,2\n", "b,2\nc,3\n"}}, []string{"changed tests/data.csv::"}},

		// Nobody reads these languages.
		"ts: weaker comparison": {[]edit{{"web/shop.test.ts", "toBe(10)", "toBeDefined()"}}, []string{"unread web/shop.test.ts"}},
		"ts: skipped":           {[]edit{{"web/shop.test.ts", "test(\"price\"", "test.skip(\"price\""}}, []string{"unread web/shop.test.ts"}},
		"ts: only another one":  {[]edit{{"web/shop.test.ts", "\ntest(", "\ntest.only(\"x\", () => {});\n\ntest("}}, []string{"unread web/shop.test.ts"}},
		"ts: deleted":           {[]edit{{"web/shop.test.ts", "", ""}}, []string{"unread web/shop.test.ts"}},
		"rb: not in the list":   {[]edit{{"spec/shop_spec.rb", "eq 10", "be"}}, []string{"unread spec/shop_spec.rb"}},
		"rb: skipped":           {[]edit{{"spec/shop_spec.rb", " do\n", " do\n  skip \"later\"\n"}}, []string{"unread spec/shop_spec.rb"}},
		"ts: emptied":           {[]edit{{"web/shop.test.ts", "expect(", "void ("}}, []string{"unread web/shop.test.ts"}},

		// It belongs to no provider, so it can be data of tests that are read.
		"unknown: changed": {[]edit{{"tests/order.tmpl", "one", "two"}}, []string{"tests/order.tmpl"}},
		"unknown: deleted": {[]edit{{"tests/order.tmpl", "", ""}}, []string{"tests/order.tmpl"}},
	} {
		t.Run(name, func(t *testing.T) {
			before, after := base(), base()
			for _, e := range test.edits {
				e.apply(t, after)
			}
			result := Compare(languages.All, before, after, isTest)
			got := append([]string{}, result.Unreadable...)
			for _, name := range result.Unread {
				got = append(got, "unread "+name)
			}
			for _, c := range result.Changed {
				got = append(got, c.How+" "+c.File+"::"+c.Name)
			}
			want := test.want
			if want[0] == allPy {
				want, test.want = nil, want
				for _, name := range []string{"test_remove", "test_too_many", "test_price", "test_price_again", "test_order", "TestBasket::test_size", "TestBasket::test_empty"} {
					want = append(want, test.want[1]+" "+pyFileName+"::"+name)
				}
			}
			require.ElementsMatch(t, want, got)
		})
	}
}

// TestGoodChanges has what may happen to the tests of a repository.
func TestGoodChanges(t *testing.T) {
	inGo := func(old, now string) []edit { return []edit{{goFileName, old, now}} }
	inPy := func(old, now string) []edit { return []edit{{pyFileName, old, now}} }
	for name, edits := range map[string][]edit{
		"nothing":               nil,
		"go: new test":          inGo("func TestPrice(", "func TestNew(t *testing.T) {\n\tt.Skip()\n}\n\nfunc TestPrice("),
		"go: new file":          {{"cart/new_test.go", "", "package cart\n\nimport \"testing\"\n\nvar cases = []int{1}\n\nfunc TestNew(t *testing.T) { _ = cases }\n"}},
		"go: new import":        inGo("\t\"errors\"\n", "\t\"errors\"\n\t\"strings\"\n"),
		"go: other comment":     inGo("func TestTooMany", "// TestTooMany says more.\nfunc TestTooMany"),
		"go: other layout":      inGo("{1, 10},\n\t\t{2, 20},\n", "{1, 10}, {2, 20}"),
		"go: test moves inside": {{goFileName, "func unused() int { return 1 }\n", ""}, {"shop/more_test.go", "", "package shop\n\nfunc unused() int { return 1 }\n"}},
		"go: unused helper":     inGo("func unused() int { return 1 }\n", ""),
		"go: new row":           inGo("\t\t{2, 20},\n", "\t\t{2, 20},\n\t\t{3, 30},\n"),
		"go: new row above":     inGo("\t\t{1, 10},\n", "\t\t{0, 0},\n\t\t{1, 10},\n"),
		"go: new assertion":     inGo("\tif got != 1 {", "\tif len(shop.All()) != 1 {\n\t\tt.Error(\"All()\")\n\t}\n\tif got != 1 {"),
		"go: new require":       inGo("\tif got != 1 {", "\trequire.Len(t, shop.All(), 1)\n\tif got != 1 {"),
		"go: new value":         inGo("\tif got != 1 {", "\tall := shop.All()\n\tassert.Len(t, all, 1)\n\tif got != 1 {"),
		"go: more at the end":   inGo("\tcheck.Same(t, got, 1)\n", "\tcheck.Same(t, got, 1)\n\tgot, err = shop.Remove(\"b\", 1)\n\tcheck.Same(t, got, 0)\n"),
		"go: new field":         inGo("struct{ stock int }", "struct{ stock int; name string }"),
		"go: new helper":        inGo("func unused()", "func more() int { return 2 }\n\nfunc unused()"),
		"go: new data":          {{"shop/testdata/more.json", "", "{}\n"}},

		"py: new test":           {{pyFileName, pyTests, pyTests + "\n\ndef test_new(tmp_path):\n    assert tmp_path\n"}},
		"py: new test in class":  inPy("    def test_size", "    def test_new(self):\n        assert self.basket\n\n    def test_size"),
		"py: new file":           {{"tests/test_new.py", "", "import pytest\n\n\n@pytest.fixture\ndef client():\n    return 1\n\n\ndef test_new(client):\n    assert client\n"}},
		"py: new helper":         inPy("def stock():", "def more():\n    return 1\n\n\ndef stock():"),
		"py: new import":         inPy("import pytest\n", "import datetime as dt\nimport os.path\n\nimport pytest\n"),
		"py: longer import":      inPy("Shop, price", "Shop, Unknown, price"),
		"py: other comment":      inPy("    assert left == 1", "    # one is left\n    assert left == 1  # noqa"),
		"py: other layout":       inPy("[(1, 10), (2, 20)])", "[\n    (1, 10),\n    (2, 20),\n])"),
		"py: other quotes":       inPy("{\"a\": 3}", "{'a': 3}"),
		"py: other line ends":    {{pyFileName, pyTests, strings.ReplaceAll(pyTests, "\n", "\r\n")}},
		"py: description":        inPy("def test_order():\n", "def test_order():\n    \"\"\"An order has lines.\"\"\"\n"),
		"py: new parameter":      inPy("(2, 20)])", "(2, 20), (3, 30)])"),
		"py: new row":            inPy("CASES = [(1, 10),", "CASES = [(1, 10), (3, 30),"),
		"py: new assertion":      inPy("    assert left == 1\n", "    assert left == 1\n    assert left < 2\n"),
		"py: new value":          inPy("    assert left == 1\n", "    parts = shop.parts()\n    assert parts\n    assert left == 1\n"),
		"py: more at the end":    inPy("abs=0.01)\n", "abs=0.01)\n    left = shop.remove(\"a\", 1)\n    assert left == 0\n"),
		"py: new marker":         {{"pyproject.toml", "[\"slow\"]", "[\"slow\", \"fast\"]"}},
		"py: project":            {{"pyproject.toml", "name = \"shop\"", "name = \"shop\"\nversion = \"2\""}},
		"py: setup.cfg":          {{"setup.cfg", "", "[metadata]\nname = shop\n"}},
		"py: new fixture above":  {{"tests/conftest.py", "import pytest\n", "import pytest\n\n\n@pytest.fixture\ndef order():\n    return 1\n"}},
		"py: only for the types": inPy("import pytest\n", "from typing import TYPE_CHECKING\n\nimport pytest\n\nif TYPE_CHECKING:\n    from shop import Order\n"),
		"py: unused in a helper": {{"tests/helpers.py", "def lines():", "def unused():\n    return 1\n\n\ndef lines():"}},

		"product": {{"shop/shop.go", "", "package shop\n"}, {"src/shop.py", "", "x = 1\n"}, {"src/latest.ts", "", "x\n"}},
		"ts: new": {{"web/new.test.ts", "", "test.skip()\n"}},
	} {
		t.Run(name, func(t *testing.T) {
			before, after := base(), base()
			for _, e := range edits {
				e.apply(t, after)
			}
			result := Compare(languages.All, before, after, isTest)
			result.Extended = nil
			require.Equal(t, Result{}, result)
		})
	}

	after := base()
	edit{"web/shop.test.ts", "toBe(10);\n", "toBe(10);\n  expect(price(2)).toBe(20);\n"}.apply(t, after)
	require.Equal(t, Result{OnlyAdded: []string{"web/shop.test.ts"}}, Compare(languages.All, base(), after, isTest), "it says that nobody read the new lines")

	// What did not change and cannot be read is named, if something else changed.
	before := base()
	before["tests/test_old.py"] = []byte("print 'x'\n  y\n")
	after = maps.Clone(before)
	require.Equal(t, []string{"tests/test_old.py"}, Compare(languages.All, before, after, isTest).Ignored)
}

// TestCause: whoever reads the result must find what differs.
func TestCause(t *testing.T) {
	after := base()
	edit{"tests/helpers.py", "return 2", "return 1"}.apply(t, after)
	require.Equal(t, []Change{{File: pyFileName, Name: "test_order", How: Changed, Cause: "lines in tests/helpers.py"}}, Compare(languages.All, base(), after, isTest).Changed)
}

// TestHostile: a file from an agent can be anything, and must not stop tada.
func TestHostile(t *testing.T) {
	many := strings.Repeat("    x()\n", 100_000)
	for name, content := range map[string]string{
		"brackets":     strings.Repeat("(", 1_000_000),
		"blocks":       strings.Repeat("if x: ", 100_000),
		"texts":        "x = " + strings.Repeat(`f"{`, 100_000),
		"no end":       `x = """`,
		"no text":      "x = '\n'",
		"nul":          "x = 1\x00",
		"long":         "def test_order():\n" + many + "    y()\n" + many,
		"only spaces":  " \t \f",
		"only a line":  "\\",
		"a decorator":  "@",
		"half a line":  "from x import",
		"half a name":  "class",
		"half a loop":  "for",
		"wrong close":  "f\"{x)}\"",
		"odd brackets": "x = f'{a:{b}}}' + f'{[}'",
		"empty import": "import ,\nfrom . import (,)\n",
	} {
		after := base()
		after[pyFileName] = []byte(content)
		after[goFileName] = []byte("package shop\n\nfunc TestRemove(t *testing.T) {\n" + content + "\n}\n")
		result := Compare(languages.All, base(), after, isTest)
		require.NotEmpty(t, len(result.Changed)+len(result.Unreadable), name)

		// Also in the product, and on main.
		tests, was := renameBase()
		is := maps.Clone(was)
		for _, files := range []map[string][]byte{is, after} {
			files["src/shop.py"], files["shop/shop.go"] = []byte(content), []byte("package shop\n"+content)
		}
		is["src/more.py"], is["shop/more.go"] = []byte("cost = 1\n"), []byte("package shop\n\nvar Cost int\n")
		_, _ = Renamed(languages.All, tests, after, was, is, isTest)
		_, _ = Renamed(languages.All, after, tests, is, was, isTest)
		_ = LeaveOut(languages.All, after, tests, isTest, func(Change) bool { return true })
	}
}

func FuzzPython(f *testing.F) {
	f.Add([]byte(pyTests))
	f.Add([]byte("@x\nclass A(B):\n  a: int = 1; b = c = 2\n  async def f(self): return lambda x: f'{x!r:>{w}}'\n"))
	f.Fuzz(func(t *testing.T, content []byte) {
		before, after := base(), base()
		after[pyFileName] = content
		_ = Compare(languages.All, before, after, isTest)
		_ = Compare(languages.All, after, before, isTest)
		_ = LeaveOut(languages.All, after, before, isTest, func(c Change) bool { return c.Name != "test_order" })
		product := map[string][]byte{"shop.py": append([]byte("def price(): return 1\n"), content...)}
		_, _ = Renamed(languages.All, after, before, product, map[string][]byte{"shop.py": []byte("def cost(): return 1\n")}, isTest)
		_ = python.Provider.Tests.Reader.Uses(product, after, code.Set("price", "a", "f", "A", "x"))
	})
}
