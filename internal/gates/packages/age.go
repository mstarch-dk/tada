package packages

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"

	"gopkg.in/yaml.v3"
)

// DaysFor reads how many days old a new version must be, for one repository by
// the name of its environment. 0: it need not wait.
func DaysFor(lists fs.FS, repository string) (int, error) {
	name := repository + ".yaml"
	data, err := fs.ReadFile(lists, name)
	if errors.Is(err, fs.ErrNotExist) {
		name = "common.yaml"
		data, err = fs.ReadFile(lists, name)
	}
	if err != nil {
		return 0, err
	}
	var file struct {
		Days *int `yaml:"days"`
	}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if err := decoder.Decode(&file); err != nil {
		return 0, fmt.Errorf("age of packages in %s: %w", name, err)
	}
	if file.Days == nil || *file.Days < 0 || *file.Days > 365 {
		return 0, fmt.Errorf("age of packages in %s: want days from 0 to 365", name)
	}
	return *file.Days, nil
}
