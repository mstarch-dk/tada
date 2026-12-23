package backlogimport

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
)

// Save writes the files of an export below a directory, which must be new or
// empty. A path that leads out of it is refused, also through a link. Only the
// person can read the files, because a backlog can be private.
func Save(dir string, files []File) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	here, err := root.Open(".")
	if err != nil {
		return err
	}
	_, err = here.ReadDir(1)
	_ = here.Close()
	if err == nil {
		return fmt.Errorf("%s is not empty. An export needs a new directory, so that it changes nothing that is there", dir)
	}
	if !errors.Is(err, io.EOF) {
		return err
	}
	for _, f := range files {
		name := filepath.FromSlash(f.Path)
		if !filepath.IsLocal(name) || path.Clean(f.Path) != f.Path || f.Path == "." {
			return fmt.Errorf("the server sent the path %q, which is not one of an export", f.Path)
		}
		if err := root.MkdirAll(filepath.Dir(name), 0o700); err != nil {
			return err
		}
		to, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return err
		}
		_, err = to.WriteString(f.Content)
		if err := errors.Join(err, to.Close()); err != nil {
			return err
		}
	}
	return nil
}
