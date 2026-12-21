package main

import "slices"

// Progress is the completion estimate of the plan.
type Progress struct {
	// Overall is the share of the planned weeks that is done, from 0 to 1.
	Overall float64
	// Phases has one entry per phase of phases.yaml, in its order.
	Phases []PhaseProgress
	// TotalWeeks is the sum of the weights.
	TotalWeeks float64
	// Counts over all tasks of the backlog.
	Tasks, Done, InProgress, ToDo, Blocked int
}

// PhaseProgress is the progress of one phase.
type PhaseProgress struct {
	Phase
	// Units are acceptance criteria; a task without any counts as one.
	Units, UnitsDone int
	Tasks, TasksDone int
	// Share is UnitsDone/Units, 0 for a phase without tasks.
	Share float64
}

// phaseOf names the phase that a task belongs to, by milestone, then by label.
// ok is false when neither matches.
func phaseOf(phases []Phase, t Task) (int, bool) {
	for i, p := range phases {
		if p.Milestone != "" && t.Milestone == p.Milestone {
			return i, true
		}
	}
	for i, p := range phases {
		if p.Label != "" && slices.Contains(t.Labels, p.Label) {
			return i, true
		}
	}
	return -1, false
}

func activePhase(phases []Phase) int {
	for i, p := range phases {
		if p.Active {
			return i
		}
	}
	return -1
}

// units of a task: its acceptance criteria, or one when it has none. A task
// that is Done counts all of them.
func units(t Task) (done, total int) {
	total = max(t.ACCount, 1)
	switch {
	case t.done():
		done = total
	case t.ACCount > 0:
		done = min(t.ACDone, total)
	}
	return done, total
}

// progress weights the share done of each phase by its planned weeks. A phase
// without tasks counts as not started; tasks without a phase count towards the
// active phase. Phases planned with 0 weeks ("ongoing") are left out.
func progress(phases []Phase, tasks []Task) Progress {
	pr := Progress{Phases: make([]PhaseProgress, len(phases))}
	for i, p := range phases {
		pr.Phases[i].Phase = p
	}
	active := activePhase(phases)
	for _, t := range tasks {
		pr.Tasks++
		switch {
		case t.done():
			pr.Done++
		case t.inProgress():
			pr.InProgress++
		default:
			pr.ToDo++
		}
		if t.IsBlocked && !t.done() {
			pr.Blocked++
		}
		i, ok := phaseOf(phases, t)
		if !ok {
			i = active
		}
		if i < 0 {
			continue
		}
		d, n := units(t)
		pp := &pr.Phases[i]
		pp.Units += n
		pp.UnitsDone += d
		pp.Tasks++
		if t.done() {
			pp.TasksDone++
		}
	}
	var done float64
	for i := range pr.Phases {
		pp := &pr.Phases[i]
		if pp.Units > 0 {
			pp.Share = float64(pp.UnitsDone) / float64(pp.Units)
		}
		pr.TotalWeeks += pp.Weeks
		done += pp.Weeks * pp.Share
	}
	if pr.TotalWeeks > 0 {
		pr.Overall = done / pr.TotalWeeks
	}
	return pr
}

// nextPhase is the first phase after the active one that has no tasks yet, or
// -1.
func nextPhase(pr Progress) int {
	for i := activePhase(phasesOf(pr)) + 1; i < len(pr.Phases); i++ {
		if pr.Phases[i].Tasks == 0 {
			return i
		}
	}
	return -1
}

func phasesOf(pr Progress) []Phase {
	ps := make([]Phase, len(pr.Phases))
	for i, pp := range pr.Phases {
		ps[i] = pp.Phase
	}
	return ps
}
