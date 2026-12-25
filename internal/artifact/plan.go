package artifact

import (
	"encoding/json"
	"strings"

	"tada/internal/definition"
)

// UnusablePlan stands for a plan that is missing or wrong. It claims nothing, so
// whoever reads it does all of its checks.
func UnusablePlan(problem string) Plan {
	return Plan{
		Summary: "There is no plan that tada can use.", End: EndChange, Problem: problem,
		Types: []string{}, Criteria: []PlanCriterion{}, Assumptions: []string{}, ChangedTests: []ChangedTest{}, NotDone: []string{},
	}
}

// Text is the plan for an agent to read. It is not marked as data yet.
func (p Plan) Text() (string, error) {
	var b strings.Builder
	encoder := json.NewEncoder(&b)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	err := encoder.Encode(p)
	return b.String(), err
}

// ReadPlan checks the file that an agent wrote. It names no version, and without
// a change it can leave out the lists about the change. text changes each text,
// such as to remove what people cannot see. A wrong file gives an InvalidError.
func ReadPlan(content []byte, text func(string) string) (Plan, error) {
	const kind = definition.Plan
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(content, &fields); err != nil {
		return Plan{}, invalid(kind, "it is not a JSON object: %v", err)
	}
	if fields == nil {
		return Plan{}, invalid(kind, "it is not a JSON object")
	}
	if _, ok := fields["problem"]; ok {
		return Plan{}, invalid(kind, "only tada writes the field problem")
	}
	if _, ok := fields["schema"]; !ok {
		fields["schema"], _ = json.Marshal(versions[kind])
	}
	var end string
	if json.Unmarshal(fields["end"], &end) == nil && end != EndChange {
		for _, name := range []string{"types", "criteria", "assumptions", "changed_tests", "not_done"} {
			if _, ok := fields[name]; !ok {
				fields[name] = json.RawMessage("[]")
			}
		}
	}
	data, err := encode(fields)
	if err != nil {
		return Plan{}, err
	}
	if data, err = check(kind, data); err != nil {
		return Plan{}, err
	}
	if text != nil {
		var decoded any
		if err := json.Unmarshal(data, &decoded); err != nil {
			return Plan{}, err
		}
		if data, err = encode(mapTexts(decoded, text)); err != nil {
			return Plan{}, err
		}
		if data, err = check(kind, data); err != nil { // a text can be empty now, or longer
			return Plan{}, err
		}
	}
	var plan Plan
	if err := json.Unmarshal(data, &plan); err != nil { // such as the number 1.0
		return Plan{}, invalid(kind, "%v", err)
	}
	seen := map[int]bool{}
	for _, c := range plan.Criteria {
		if seen[c.Criterion] {
			return Plan{}, invalid(kind, "the criterion %d is there twice", c.Criterion)
		}
		seen[c.Criterion] = true
	}
	return plan, nil
}

// mapTexts changes each text of decoded JSON, and no name of a field.
func mapTexts(value any, text func(string) string) any {
	switch v := value.(type) {
	case string:
		return text(v)
	case []any:
		for i := range v {
			v[i] = mapTexts(v[i], text)
		}
	case map[string]any:
		for name := range v {
			v[name] = mapTexts(v[name], text)
		}
	}
	return value
}
