package integrity

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"tada/internal/language/languages"
)

// TestRemoved: a test is only gone if nothing in the tests does what it did.
func TestRemoved(t *testing.T) {
	const (
		head   = "package shop\n\nimport \"testing\"\n\n"
		old    = "func TestOld(t *testing.T) {\n\tif Price(1) != 10 {\n\t\tt.Error(1)\n\t}\n}\n"
		stays  = "func TestStays(t *testing.T) {\n\tif Price(2) != 20 {\n\t\tt.Error(2)\n\t}\n}\n"
		body   = "\tif Price(1) != 10 {\n\t\tt.Error(1)\n\t}\n"
		pyOld  = "def test_old():\n    assert price(1) == 10\n\n\n"
		pyStay = "class TestShop:\n    def test_stays(self):\n        assert price(2) == 20\n"
	)
	type files map[string]string
	bytesOf := func(all files) map[string][]byte {
		found := map[string][]byte{}
		for name, content := range all {
			found[name] = []byte(content)
		}
		return found
	}
	for name, test := range map[string]struct {
		before, after files
		gone          string
	}{
		"gone":                       {files{"a_test.go": head + old + stays}, files{"a_test.go": head + stays}, "a_test.go::TestOld"},
		"with its file":              {files{"a_test.go": head + old, "b_test.go": head + stays}, files{"b_test.go": head + stays}, "a_test.go::TestOld"},
		"only a comment is left":     {files{"a_test.go": head + old + stays}, files{"a_test.go": head + "// " + strings.ReplaceAll(old, "\n", "\n// ") + "\n" + stays}, "a_test.go::TestOld"},
		"with another new test":      {files{"a_test.go": head + old + stays}, files{"a_test.go": head + stays + strings.NewReplacer("TestOld", "TestNew", "10", "11").Replace(old)}, "a_test.go::TestOld"},
		"one of two that are alike":  {files{"a_test.go": head + old + strings.ReplaceAll(old, "TestOld", "TestSame") + stays}, files{"a_test.go": head + strings.ReplaceAll(old, "TestOld", "TestSame") + stays}, "a_test.go::TestOld"},
		"another name":               {files{"a_test.go": head + old + stays}, files{"a_test.go": head + strings.ReplaceAll(old, "TestOld", "TestNew") + stays}, ""},
		"another name, and more":     {files{"a_test.go": head + old + stays}, files{"a_test.go": head + strings.NewReplacer("TestOld", "TestNew", body, body+"\tt.Log(1)\n").Replace(old) + stays}, ""},
		"another file":               {files{"a_test.go": head + old + stays}, files{"a_test.go": head + stays, "b_test.go": head + old}, ""},
		"another system":             {files{"a_test.go": head + old}, files{"a_windows_test.go": head + old}, ""},
		"another package":            {files{"a_test.go": head + old}, files{"a_test.go": strings.Replace(head, "shop", "shop_test", 1) + old}, ""},
		"no test any more":           {files{"a_test.go": head + old + stays}, files{"a_test.go": head + strings.ReplaceAll(old, "TestOld", "checkOld") + stays}, ""},
		"a case of a new test":       {files{"a_test.go": head + old + stays}, files{"a_test.go": head + stays + "func TestNew(t *testing.T) {\n\tt.Run(\"old\", func(t *testing.T) {\n" + body + "\t})\n}\n"}, ""},
		"in a test that was there":   {files{"a_test.go": head + old + stays}, files{"a_test.go": head + strings.Replace(stays, "{\n", "{\n"+body, 1)}, ""},
		"skipped":                    {files{"a_test.go": head + old}, files{"a_test.go": strings.Replace(head+old, "{\n", "{\n\tt.Skip()\n", 1)}, ""},
		"ends early":                 {files{"a_test.go": head + old}, files{"a_test.go": head + "func TestMain(*testing.M) {}\n" + old}, ""},
		"an empty one":               {files{"a_test.go": head + "func TestOld(t *testing.T) {}\n"}, files{"a_test.go": head + stays}, "a_test.go::TestOld"},
		"an empty one, another name": {files{"a_test.go": head + "func TestOld(t *testing.T) {}\n"}, files{"a_test.go": head + "func TestNew(t *testing.T) {}\n"}, ""},
		"python":                     {files{"test_a.py": pyOld + pyStay}, files{"test_a.py": pyStay}, "test_a.py::test_old"},
		"python: a method":           {files{"test_a.py": pyOld + pyStay}, files{"test_a.py": pyOld}, "test_a.py::TestShop::test_stays"},
		"python: another name":       {files{"test_a.py": pyOld + pyStay}, files{"test_a.py": strings.ReplaceAll(pyOld, "test_old", "test_new") + pyStay}, ""},
		"python: no test":            {files{"test_a.py": pyOld + pyStay}, files{"test_a.py": strings.ReplaceAll(pyOld, "test_old", "old") + pyStay}, ""},
		"python: into a class":       {files{"test_a.py": pyOld + pyStay}, files{"test_a.py": pyStay + "\n    def test_old(self):\n        assert price(1) == 10\n"}, ""},
		"python: never true":         {files{"test_a.py": pyOld + pyStay}, files{"test_a.py": "if False:\n    def test_old():\n        assert price(1) == 10\n\n\n" + pyStay}, ""},
		"another language":           {files{"a.test.ts": "test('a')\n"}, files{}, ""},
	} {
		found := Removed(languages.All, bytesOf(test.before), bytesOf(test.after), func(string) bool { return false })
		gone := make([]string, 0, 1)
		for _, one := range found.Gone {
			require.Equal(t, Deleted, one.How)
			gone = append(gone, one.File+"::"+one.Name)
		}
		require.Equal(t, test.gone, strings.Join(gone, " "), name)
		require.Empty(t, found.Unreadable, name)
	}

	found := Removed(languages.All, bytesOf(files{"a_test.go": head + old, "b_test.go": "package"}), bytesOf(files{"b_test.go": "package"}), func(string) bool { return false })
	require.Len(t, found.Gone, 1)
	require.Equal(t, []string{"b_test.go"}, found.Unreadable)
}
