package promotion

import (
	"tada/internal/backlog"
	"tada/internal/gates/rule"
)

// Criteria are the acceptance criteria of the item, with the tests that show
// that the change meets them.
type Criteria struct {
	Criteria []Criterion `json:"criteria"`
	// Unknown are numbers that the plan of the agent names and the item does not
	// have.
	Unknown []int `json:"unknown,omitempty"`
}

// Criterion is what the gate criteria found, and what a reviewer thinks of it.
// Shown is false if the reviewer finds that the tests do not fit.
type Criterion struct {
	rule.Criterion
	// Review is nil if no reviewer judged the tests.
	Review *Judgement `json:"review,omitempty"`
}

// Judgement of a reviewer, which is an agent: nobody has checked it.
type Judgement struct {
	Fits        bool   `json:"fits"`
	Explanation string `json:"explanation"`
}

// NotShown is the number of criteria that no test shows.
func (c *Criteria) NotShown() int {
	if c == nil {
		return 0
	}
	count := 0
	for _, one := range c.Criteria {
		if !one.Shown {
			count++
		}
	}
	return count
}

// mode is that of the run as far as it counts for the approval. A change that a
// person has to approve is as in manual, also if its run had fewer stops: whoever
// approves it confirms the same.
func (c Change) mode() string {
	if !c.byPermission() {
		return backlog.ModeManual
	}
	return c.Mode
}

// toConfirm is how many criteria the approver must confirm because no test shows
// them. In the modes auto and plan they only are on the list of what is not
// shown. A mode that this code does not know is no reason to ask less.
func toConfirm(mode string, criteria *Criteria) int {
	if mode == backlog.ModeAuto || mode == backlog.ModePlan {
		return 0
	}
	return criteria.NotShown()
}
