package mcpgateway

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
)

const (
	maxDefinition = 64 << 10 // bytes; a server can fill the context of a model with it
	maxTools      = 200      // of one server
)

// pinned are the fields of a tool that an agent sees. A person approves them all
// together. Anything else that a server sends is dropped, so it cannot change
// unnoticed.
var pinned = []string{"name", "title", "description", "inputSchema", "outputSchema", "annotations"}

// toolName is that of the schema of the definitions and of the table.
var toolName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$`)

// tool is a definition as a person approves it.
type tool struct {
	Name   string
	JSON   json.RawMessage // the pinned fields, with sorted keys
	SHA256 string
}

// readTool takes the pinned fields from a tool of tools/list. name replaces the
// one in data, unless it is empty.
func readTool(data json.RawMessage, name string) (tool, error) {
	var all map[string]any
	if err := decode(data, &all); err != nil {
		return tool{}, err
	}
	if name != "" {
		all["name"] = name
	}
	kept := map[string]any{}
	for _, field := range pinned {
		if v := all[field]; v != nil { // null is the same as nothing
			kept[field] = v
		}
	}
	t := tool{}
	t.Name, _ = kept["name"].(string)
	if !toolName.MatchString(t.Name) {
		return tool{}, fmt.Errorf("%.200q is not a valid name of a tool", t.Name)
	}
	if hasNUL(kept) {
		return tool{}, fmt.Errorf("the definition of %s has a NUL character", t.Name)
	}
	var err error
	if t.JSON, err = encode(kept); err != nil {
		return tool{}, err
	}
	if len(t.JSON) > maxDefinition {
		return tool{}, fmt.Errorf("the definition of %s has %d bytes, and %d are allowed", t.Name, len(t.JSON), maxDefinition)
	}
	sum := sha256.Sum256(t.JSON)
	t.SHA256 = hex.EncodeToString(sum[:])
	return t, nil
}

// decode reads one JSON value and keeps numbers as they are written.
func decode(data []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	if err := d.Decode(v); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return errors.New("there is something after the end")
	}
	return nil
}

// encode sorts the keys, and does not escape HTML.
func encode(v any) (json.RawMessage, error) {
	var out bytes.Buffer
	e := json.NewEncoder(&out)
	e.SetEscapeHTML(false)
	if err := e.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(out.Bytes(), []byte("\n")), nil
}

// hasNUL finds what Postgres cannot store in a jsonb.
func hasNUL(v any) bool {
	found := false
	walk(v, func(s string) { found = found || bytes.IndexByte([]byte(s), 0) >= 0 })
	return found
}

// walk calls do for each string in decoded JSON, and each key.
func walk(v any, do func(string)) {
	switch v := v.(type) {
	case string:
		do(v)
	case []any:
		for _, e := range v {
			walk(e, do)
		}
	case map[string]any:
		for key, e := range v {
			do(key)
			walk(e, do)
		}
	}
}
