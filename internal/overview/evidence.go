package overview

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
)

// How much of the evidence a person gets. The rest stays in object storage.
const (
	maxText   = 8000 // characters of one text; the end counts, as in the output of a command
	maxList   = 200  // entries of one list or object
	maxAnswer = 400_000
)

// resultOf finds the result of a gate in the report of its step. It knows only
// that the report has a list of results, each with the name of its gate, so
// that a new gate or a new field needs no change here. A gate can also have an
// object of its own.
func resultOf(report []byte, gate string) (any, error) {
	var whole map[string]any
	if err := json.Unmarshal(report, &whole); err != nil {
		return nil, err
	}
	if whole["gate"] == gate {
		return whole, nil
	}
	results, _ := whole["results"].([]any)
	for _, r := range results {
		if result, ok := r.(map[string]any); ok && result["gate"] == gate {
			return result, nil
		}
	}
	return nil, errors.New("it has no result of the gate " + gate)
}

// cutter shortens a JSON value until a person can read it and a browser can
// show it. What it leaves out, it says.
type cutter struct {
	left int // characters for all that is still to come
	did  bool
}

func (c *cutter) cut(value any) any {
	switch v := value.(type) {
	case string:
		return c.text(v)
	case []any:
		kept := make([]any, 0, min(len(v), maxList))
		for i, one := range v {
			if i == maxList || c.left <= 0 {
				c.did = true
				return append(kept, fmt.Sprintf("… and %d more", len(v)-i))
			}
			kept = append(kept, c.cut(one))
		}
		return kept
	case map[string]any:
		kept := map[string]any{}
		for i, name := range slices.Sorted(maps.Keys(v)) {
			if i == maxList || c.left <= 0 {
				c.did = true
				kept["…"] = fmt.Sprintf("and %d more", len(v)-i)
				break
			}
			// The name first: a second name that is cut to the same text is lost.
			kept[c.text(name)] = c.cut(v[name])
		}
		return kept
	}
	c.left -= 8 // a number or a truth value
	return value
}

func (c *cutter) text(s string) string {
	runes := []rune(s)
	if most := max(min(maxText, c.left), 0); len(runes) > most {
		c.did = true
		s = "… " + string(runes[len(runes)-most:])
		runes = runes[:most]
	}
	c.left -= len(runes) + 2
	return s
}
