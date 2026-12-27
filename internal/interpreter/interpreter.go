// Package interpreter does the steps of a pipeline definition in their order,
// inside a Temporal workflow (ADR-0032). It knows loops, rounds and when to
// continue as new. What a step does is a Handler of the caller. See README.md.
package interpreter

import (
	"errors"
	"fmt"
	"slices"

	"go.temporal.io/sdk/workflow"

	"tada/internal/definition"
)

// Next says how a pipeline goes on after a handler.
type Next int

// Values of Next.
const (
	// Continue with the next step. From the handler of a pr_followup: there is
	// feedback, so do its steps.
	Continue Next = iota
	// Again: the work is not good enough, and Problem says why. A loop_until
	// begins its next round, and without one a person takes over. From the
	// handler of an await_input: there are answers, so the agent before it works
	// again.
	Again
	// Restart: somebody else has changed the work. The loop_until around the step,
	// or else the last one before it, does its round again from the start. That is
	// no further round.
	Restart
	// End: nothing is left to do in this workflow, also not the steps that
	// follow. From the handler of a pr_followup: only its own steps are done.
	End
)

// Result of a handler.
type Result struct {
	Next    Next
	Problem string // for people
}

// Handler does one step. It runs in the workflow, so it must be deterministic.
// The round counts from 1: for a pr_followup and an await_input their own, and
// for others that of the loop around them.
type Handler func(ctx workflow.Context, step definition.Step, round int) (Result, error)

// Interpreter does pipelines. loop_until needs no handler. A step of a kind
// without one is an error.
type Interpreter struct {
	Handlers map[definition.StepKind]Handler
	// Rounds is how many rounds of loops one execution of the workflow does,
	// before it continues as new. At least 1.
	Rounds int
	// Exhausted is asked when the last round of a loop_until was not good enough,
	// and can be nil. If it returns true, that round begins again.
	Exhausted func(ctx workflow.Context, step definition.Step, problem string) (bool, error)
}

// Position is where a pipeline goes on after a workflow has continued as new: a
// step, and if this is a loop, a step in it, and so on. Empty for the start.
type Position []Frame

// Frame is one level of a Position. Round is the one that begins, or if there is
// a level below, the one that is under way.
type Frame struct {
	Step, Round int
}

// Problem means that a person has to take over.
type Problem struct {
	Step   string
	Kind   definition.StepKind
	Rounds int // 0 if the step was not repeated
	Text   string
}

func (p *Problem) Error() string {
	if p.Rounds == 0 {
		return fmt.Sprintf("the step %s failed: %s", p.Step, p.Text)
	}
	return fmt.Sprintf("the step %s was not done after %d rounds: %s", p.Step, p.Rounds, p.Text)
}

// Run does the steps from a position on. If it returns a position, the workflow
// must continue as new and call Run there with it.
func (i Interpreter) Run(ctx workflow.Context, steps []definition.Step, from Position) (Position, error) {
	w := walk{Interpreter: i, resume: from}
	_, err := w.steps(ctx, steps, nil, 1, false)
	if stop, ok := errors.AsType[*continueAsNew](err); ok {
		return stop.at, nil
	}
	return nil, err
}

type continueAsNew struct{ at Position }

func (*continueAsNew) Error() string { return "the workflow must continue as new" }

type walk struct {
	Interpreter
	resume Position // the levels that are not entered yet
	rounds int      // that began in this execution
	last   int      // the round with which the newest loop_until ended
}

// steps does the steps of one level. round is that of the loop around them, and
// repeats says that this is a loop_until, which begins again after a problem.
func (w *walk) steps(ctx workflow.Context, steps []definition.Step, above Position, round int, repeats bool) (Result, error) {
	n, own := 0, 1
	if len(w.resume) > 0 {
		n, own = w.resume[0].Step, w.resume[0].Round
		w.resume = w.resume[1:]
	}
	asked := 1 // rounds of the next await_input
	for ; n < len(steps); n++ {
		step := steps[n]
		var result Result
		var err error
		switch step.Kind {
		case definition.LoopUntil, definition.PRFollowup:
			result, err = w.loop(ctx, step, append(slices.Clip(above), Frame{Step: n, Round: own}))
			own = 1
		case definition.AwaitInput:
			result, err = w.handle(ctx, step, asked)
			if err == nil && result.Next == Again {
				if asked >= step.MaxRounds || n == 0 {
					return Result{}, &Problem{Step: step.ID, Kind: step.Kind, Rounds: asked, Text: result.Problem}
				}
				asked++
				n -= 2 // the agent that asked
				continue
			}
			asked = 1
		default:
			result, err = w.handle(ctx, step, round)
			if err == nil && result.Next == Again && !repeats {
				err = &Problem{Step: step.ID, Kind: step.Kind, Text: result.Problem}
			}
		}
		if err == nil && result.Next == Restart && !repeats {
			for n--; n >= 0 && steps[n].Kind != definition.LoopUntil; n-- {
			}
			if n < 0 {
				return Result{}, &Problem{Step: step.ID, Kind: step.Kind, Text: "there is no loop before it that could begin again"}
			}
			own, asked = w.last, 1
			n-- // the loop goes to it
			continue
		}
		if err != nil || result.Next != Continue {
			return result, err
		}
	}
	return Result{}, nil
}

func (w *walk) handle(ctx workflow.Context, step definition.Step, round int) (Result, error) {
	handler := w.Handlers[step.Kind]
	if handler == nil {
		return Result{}, fmt.Errorf("the step %s cannot be done: tada has nothing for the kind %s", step.ID, step.Kind)
	}
	return handler(ctx, step, round)
}

// loop does the rounds of a loop_until or a pr_followup. here ends with the
// round to begin, or with the one to go on with.
func (w *walk) loop(ctx workflow.Context, step definition.Step, here Position) (Result, error) {
	round := &here[len(here)-1].Round
	for ; ; *round++ {
		// A position in a round exists only for a loop in it. Its handler was
		// asked before.
		if inside := len(w.resume) > 0; !inside {
			if w.rounds > 0 && (w.rounds >= w.Rounds || workflow.GetInfo(ctx).GetContinueAsNewSuggested()) {
				return Result{}, &continueAsNew{slices.Clone(here)}
			}
			if step.Kind == definition.PRFollowup {
				result, err := w.handle(ctx, step, *round)
				if err != nil || result.Next == End {
					return Result{}, err
				}
				if *round > step.MaxRounds {
					return Result{}, &Problem{Step: step.ID, Kind: step.Kind, Rounds: step.MaxRounds, Text: result.Problem}
				}
			}
			w.rounds++
		}
		result, err := w.steps(ctx, step.Steps, here, *round, step.Kind == definition.LoopUntil)
		switch {
		case err != nil || result.Next == End:
			return result, err
		case step.Kind == definition.PRFollowup:
			continue // until its handler says End
		case result.Next == Continue:
			w.last = *round
			return Result{}, nil
		case result.Next == Restart:
			*round--
		case *round >= step.MaxRounds:
			if w.Exhausted != nil {
				if again, err := w.Exhausted(ctx, step, result.Problem); err != nil {
					return Result{}, err
				} else if again {
					*round--
					continue
				}
			}
			return Result{}, &Problem{Step: step.ID, Kind: step.Kind, Rounds: *round, Text: result.Problem}
		}
	}
}
