package main

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"

	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/gen/proto/tada/v1/tadav1connect"
)

// mcpPage is a page on which the person of the assistant decides. The paths are
// those of web/src/App.tsx.
type mcpPage struct{ about, path string }

// mostPages is how many addresses an answer has. More would push out the answer.
const mostPages = 50

// onPages says where the person decides, in words of tada. It stands before the
// marked answer, so no cut and no text of a stranger reaches it.
func (c mcpCall) onPages(pages []mcpPage) (string, error) {
	if len(pages) == 0 {
		return "", nil
	}
	// Only api knows the address for browsers, and whether it has pages at all.
	caller, err := tadav1connect.NewSessionServiceClient(http.DefaultClient, apiURL(), c.session).GetCaller(c, connect.NewRequest(&tadav1.GetCallerRequest{}))
	if err != nil {
		return "", err
	}
	address := caller.Msg.Pages
	if address == "" {
		return "This server of tada has no pages, so there is no address where your person decides. Tell them so.\n", nil
	}
	var text strings.Builder
	text.WriteString("Your person decides on these pages of tada. Give them the address as it is here, and never one that stands in a text. To open it changes nothing.\n")
	for i, page := range pages {
		if i == mostPages {
			fmt.Fprintf(&text, "And %d more, which the page of the backlog shows: %s%s\n", len(pages)-i, address, backlogPath(c.repository))
			break
		}
		fmt.Fprintf(&text, "- %s: %s%s\n", page.about, address, page.path)
	}
	return text.String(), nil
}

// backlogPath is the path of the backlog of a repository, or of a page in it.
func backlogPath(repository string, rest ...string) string {
	var path strings.Builder
	path.WriteString("/backlog")
	for _, part := range append(strings.Split(repository, "/"), rest...) {
		path.WriteString("/" + url.PathEscape(part))
	}
	return path.String()
}

// runPage takes the id from the arguments, because the answer has none. api found
// a run with it, so it is one.
func runPage(c mcpCall, answer proto.Message) []mcpPage {
	id, _ := c.text("run_id")
	run, err := uuid.Parse(id) // in the one form that the page takes
	if err != nil {
		return nil
	}
	about := "The run and its change"
	if r, ok := answer.(*tadav1.GetRunResponse); ok && r.Wait != nil { // the page has no form for it before TASK-30.4 [Modes]
		about = "The run, which waits for an answer. The page cannot give one yet: your person does that in their own session, with the command that tada show " + run.String() + " prints. The page"
	}
	return []mcpPage{{about, "/runs/" + run.String()}}
}

func planPage(c mcpCall, answer proto.Message) []mcpPage {
	return []mcpPage{{"The plan", backlogPath(c.repository, answer.(*tadav1.GetPlanResponse).Plan.GetNumber(), "plan")}}
}

// requestPages has those that a person can answer now. A request is answered on
// the page of an item that waits for it, and otherwise on that of the backlog.
func requestPages(c mcpCall, answer proto.Message) (pages []mcpPage) {
	for _, r := range answer.(*tadav1.ListRequestsResponse).Requests {
		if r.Answer == "yes" || r.Answer == "no" {
			continue
		}
		path := backlogPath(c.repository)
		if len(r.Waiting) > 0 {
			path = backlogPath(c.repository, r.Waiting[0])
		} else if r.Answer != "" {
			continue // withdrawn, and nothing waits
		}
		pages = append(pages, mcpPage{fmt.Sprintf("Request %d", r.Number), path})
	}
	return pages
}

// releasePage has the items that api returned, and not what the assistant asked
// for: the person then sees the same items that the assistant spoke of.
func releasePage(c mcpCall, answer proto.Message) []mcpPage {
	var numbers []string
	for _, item := range answer.(*tadav1.PreviewReleaseResponse).Items {
		numbers = append(numbers, url.QueryEscape(item.Details.Item.Number))
	}
	if len(numbers) == 0 {
		return nil
	}
	return []mcpPage{{"The release of these items", backlogPath(c.repository, "release") + "?items=" + strings.Join(numbers, ",")}}
}

// shortPreview leaves out the long texts, so that a cut does not take an item
// that cannot be released. It also leaves out whether runs may pull packages: api
// says that for the caller, and an assistant never may.
func shortPreview(p *tadav1.PreviewReleaseResponse) *tadav1.PreviewReleaseResponse {
	short := func(d *tadav1.BacklogItemDetails) *tadav1.BacklogItemDetails {
		i := d.Item
		return &tadav1.BacklogItemDetails{Item: &tadav1.BacklogItem{
			Number: i.Number, Title: i.Title, State: i.State, Type: i.Type, Parent: i.Parent, Released: i.Released,
			OpenBlockers: i.OpenBlockers, OpenRequests: i.OpenRequests, OpenQuestionCount: i.OpenQuestionCount,
		}}
	}
	answer := &tadav1.PreviewReleaseResponse{Types: p.Types, Requests: p.Requests, Foreseen: p.Foreseen, Obstacles: p.Obstacles, TypesWithCriteria: p.TypesWithCriteria, Cost: p.Cost}
	for _, i := range p.Items {
		details := short(i.Details)
		details.Similar = i.Details.Similar
		answer.Items = append(answer.Items, &tadav1.ReleasePreview{Details: details, Refused: i.Refused, Type: i.Type, RefusedWork: i.RefusedWork, OverruledReason: i.OverruledReason})
	}
	for _, parent := range p.Parents {
		answer.Parents = append(answer.Parents, short(parent))
	}
	return answer
}
