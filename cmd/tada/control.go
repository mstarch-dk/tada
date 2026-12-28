package main

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"connectrpc.com/connect"

	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/gen/proto/tada/v1/tadav1connect"
	"tada/internal/untrusted"
)

func control() (tadav1connect.ControlServiceClient, error) {
	client, address, option, err := connection()
	if err != nil {
		return nil, err
	}
	return tadav1connect.NewControlServiceClient(client, address, option), nil
}

// status also is how the owner learns that tada has paused something itself.
func status(ctx context.Context, _ []string) error {
	c, err := control()
	if err != nil {
		return err
	}
	answer, err := c.GetStatus(ctx, connect.NewRequest(&tadav1.GetStatusRequest{}))
	if err != nil {
		return err
	}
	s := answer.Msg
	for _, p := range s.Pauses {
		printLine(paused(p))
	}
	for _, h := range s.Held {
		printf("HELD     %s: no run begins, because %s\n", oneLine(h.Repository), oneLine(h.Reason))
	}
	for _, p := range s.Row {
		printf("row      %s\n", inRow(p))
	}
	for _, r := range s.Active {
		printf("active   %s  %s, since %s\n", r.RunId, oneLine(r.Repository), r.Since.AsTime().Local().Format(time.DateTime))
	}
	for _, r := range s.Waiting {
		printf("waiting  %s  %s: %s\n", r.RunId, oneLine(r.Repository), oneLine(r.Reason))
	}
	for _, r := range s.Asking {
		what := "answers"
		switch r.Kind {
		case "plan":
			what = "a yes to its plan"
		case "pause":
			what = "a person who lets it go on after a pause"
		case "takeover":
			what = "the person who has taken it over"
		}
		printf("asking   %s  %s: %s waits for %s, since %s; tada show %s\n", r.RunId, oneLine(r.Repository), oneLine(r.Item), what, r.Since.AsTime().Local().Format(time.DateTime), r.RunId)
	}
	for _, u := range s.Unattended {
		if u.Allowed {
			printUnattended(stdout, u)
		}
	}
	printNight(stdout, s.Ended, s.MoreEnded)
	printf("%d of %d runs at once; %.2f of %.2f EUR spent in 24 hours, and active runs may still spend %.2f EUR\n",
		len(s.Active), s.RunsAtOnce, float64(s.SpentMicroeuro)/1e6, float64(s.DayLimitMicroeuro)/1e6, float64(s.ReservedMicroeuro)/1e6)
	printf("planning, which works on the backlog itself: %.2f of %.2f EUR of that in 24 hours\n", float64(s.PlanningSpentMicroeuro)/1e6, float64(s.PlanningLimitMicroeuro)/1e6)
	return nil
}

// printNight shows what the runs of the last 24 hours left: first what a person can
// merge, then what they can finish, then what waits, then what was left.
func printNight(to io.Writer, runs []*tadav1.EndedRun, more bool) {
	if len(runs) == 0 {
		return
	}
	line := func(format string, args ...any) { _, _ = fmt.Fprintf(to, format, args...) }
	var cost int64
	var counts []string
	line("the last 24 hours:\n")
	for _, group := range []struct {
		result tadav1.EndedRun_Result
		name   string
	}{
		{tadav1.EndedRun_RESULT_READY, "ready"}, {tadav1.EndedRun_RESULT_DRAFT, "draft"}, {tadav1.EndedRun_RESULT_WAITS, "undecided"},
		{tadav1.EndedRun_RESULT_LEFT, "left"}, {tadav1.EndedRun_RESULT_MERGED, "merged"},
	} {
		count := 0
		for _, r := range runs {
			if r.Result != group.result {
				continue
			}
			count++
			cost += r.CostMicroeuro
			where := "tada show " + r.RunId
			if r.PullRequest > 0 && r.Result != tadav1.EndedRun_RESULT_LEFT {
				where = fmt.Sprintf("pull request %d", r.PullRequest)
			}
			about := ""
			if r.MadeUp {
				about = " (a test without a model)"
			}
			if r.Reason != "" {
				about += ": " + untrusted.Shorten(oneLine(r.Reason), 200)
			}
			line("  %-9s %s %s %q, %.2f EUR, %s%s\n", group.name, oneLine(r.Repository), oneLine(r.Item), untrusted.Shorten(oneLine(r.Title), 60), float64(r.CostMicroeuro)/1e6, where, about)
		}
		if count > 0 {
			counts = append(counts, fmt.Sprintf("%d %s", count, group.name))
		}
	}
	if more {
		counts = append(counts, "and older ones that are not shown")
	}
	line("  together  %s; these runs cost %.2f EUR\n", strings.Join(counts, ", "), float64(cost)/1e6)
}

// inRow is a line about an open change.
func inRow(p *tadav1.RowPlace) string {
	what := "waits for a decision"
	if p.PullRequest > 0 {
		what = fmt.Sprintf("pull request %d", p.PullRequest)
	}
	state := map[string]string{
		"testing": "testing: its gates have not finished on the main that is foreseen",
		"passed":  "passed: its gates passed on the main that is foreseen, and its turn comes later",
		"ready":   "ready: up to date with main, and its gates passed",
	}[p.State]
	if state == "" {
		state = "LEFT OUT, " + oneLine(p.State) + ": " + oneLine(p.Reason)
	} else if p.Reason != "" {
		state += "; " + oneLine(p.Reason)
	}
	return fmt.Sprintf("%s  %d. %s, %s: %s", oneLine(p.Repository), p.Position, oneLine(p.Item), what, state)
}

func paused(p *tadav1.Pause) string {
	return fmt.Sprintf("PAUSED   %s, since %s: %s", oneLine(cmp.Or(p.Repository, "everything")), p.Since.AsTime().Local().Format(time.DateTime), oneLine(p.Reason))
}

// waitsFor says why a run has not begun, or nothing.
func waitsFor(ctx context.Context, c tadav1connect.ControlServiceClient, id string) string {
	answer, err := c.GetStatus(ctx, connect.NewRequest(&tadav1.GetStatusRequest{}))
	if err != nil {
		return ""
	}
	for _, r := range answer.Msg.Waiting {
		if r.RunId == id {
			return r.Reason
		}
	}
	return ""
}

// tellPauses shows what is paused to whoever uses the client, without a word
// about problems: it is not what they asked for.
func tellPauses(ctx context.Context, c tadav1connect.ControlServiceClient) {
	answer, err := c.GetStatus(ctx, connect.NewRequest(&tadav1.GetStatusRequest{}))
	if err != nil {
		return
	}
	for _, p := range answer.Msg.Pauses {
		printLine(paused(p))
	}
}

func stop(ctx context.Context, req *tadav1.StopRequest, reason []string) error {
	c, err := control()
	if err != nil {
		return err
	}
	req.Reason = strings.Join(reason, " ")
	answer, err := c.Stop(ctx, connect.NewRequest(req))
	if err != nil {
		return fmt.Errorf("%s. If the server does not answer, an administrator can stop runs on it: docs/runbooks/stop-runs.md", message(err))
	}
	for _, id := range answer.Msg.RunIds {
		printLine("stopped", id)
	}
	printf("%d runs stopped; their sandboxes end within 30 seconds\n", len(answer.Msg.RunIds))
	return nil
}

func stopRun(ctx context.Context, args []string) error {
	return stop(ctx, &tadav1.StopRequest{Target: &tadav1.StopRequest_RunId{RunId: args[0]}}, args[1:])
}

func stopRepository(ctx context.Context, args []string) error {
	return stop(ctx, &tadav1.StopRequest{Target: &tadav1.StopRequest_Repository{Repository: args[0]}}, args[1:])
}

func stopAll(ctx context.Context, args []string) error {
	return stop(ctx, &tadav1.StopRequest{Target: &tadav1.StopRequest_Everything{Everything: &tadav1.Everything{}}}, args)
}

func resume(ctx context.Context, req *tadav1.ResumeRequest, reason []string) error {
	c, err := control()
	if err != nil {
		return err
	}
	req.Reason = strings.Join(reason, " ")
	if _, err := c.Resume(ctx, connect.NewRequest(req)); err != nil {
		return err
	}
	printLine("runs can begin again")
	return nil
}

func resumeRepository(ctx context.Context, args []string) error {
	return resume(ctx, &tadav1.ResumeRequest{Target: &tadav1.ResumeRequest_Repository{Repository: args[0]}}, args[1:])
}

func resumeAll(ctx context.Context, args []string) error {
	return resume(ctx, &tadav1.ResumeRequest{Target: &tadav1.ResumeRequest_Everything{Everything: &tadav1.Everything{}}}, args)
}
