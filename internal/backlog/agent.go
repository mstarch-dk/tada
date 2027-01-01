package backlog

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"tada/internal/gen/db"
	"tada/internal/pg"
)

// What the agents of runs read. The view agent_items decides which items and
// texts these are, for the search too: released and finished items, without
// notes that nobody has let go on.

const (
	mostFound    = 20
	mostWords    = 10
	mostQuery    = 500
	mostBlockers = 20
	mostLinked   = 30
	// At the start of a step, an agent gets the first part of long texts. It can
	// read the rest with its tools.
	startText = 10000
	// startAll is the limit of runs.backlog.
	startAll = 262144
)

// Found is an item in the answer to a search by an agent.
type Found struct{ Number, Title, Type, State string }

// ForAgent is an item as an agent may see it.
type ForAgent struct {
	Found
	Body, Notes, FinalSummary string
	Labels                    []string
	Criteria                  []Criterion
	Links                     []Link // only to items that it may read
}

// SearchAsAgent finds the items of a repository that have every word of the
// query, at most 20, and says how many there are. Without a word it returns what
// changed last. The actor is the run, and the repository must be its own.
func (b Backlog) SearchAsAgent(ctx context.Context, a Actor, repository uuid.UUID, query string) (found []Found, total int, err error) {
	if err := text("query", query, mostQuery, false); err != nil {
		return nil, 0, err
	}
	words := strings.Fields(query)
	if len(words) > mostWords {
		return nil, 0, refuse(ErrInvalid, "the query has too many words: at most %d", mostWords)
	}
	if _, err := itemOfRun(ctx, db.New(b.Pool), a, repository); err != nil {
		return nil, 0, err
	}
	rows, err := db.New(b.Pool).SearchForAgent(ctx, db.SearchForAgentParams{RepositoryID: pg.UUID(repository), Words: list(words), Most: mostFound})
	if err != nil {
		return nil, 0, err
	}
	for _, r := range rows {
		found, total = append(found, Found{r.Number, r.Title, r.Type.String, r.State}), int(r.Total)
	}
	return found, total, nil
}

// ReadAsAgent returns one item. An item that the agent may not see looks like
// one that does not exist.
func (b Backlog) ReadAsAgent(ctx context.Context, a Actor, repository uuid.UUID, number string) (item ForAgent, err error) {
	if err := text("number", number, 60, true); err != nil {
		return ForAgent{}, err
	}
	number = strings.ToUpper(strings.TrimSpace(number))
	if _, err := itemOfRun(ctx, db.New(b.Pool), a, repository); err != nil {
		return ForAgent{}, err
	}
	// One snapshot, so that nothing is shown that was hidden meanwhile.
	err = pgx.BeginTxFunc(ctx, b.Pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		q := db.New(tx)
		row, err := q.GetForAgent(ctx, db.GetForAgentParams{RepositoryID: pg.UUID(repository), Number: number})
		if errors.Is(err, pgx.ErrNoRows) {
			return refuse(ErrNotFound, "there is no item %s among the released and finished items of this repository", number)
		}
		if err != nil {
			return err
		}
		item = ForAgent{
			Found: Found{row.Number, row.Title, row.Type.String, row.State},
			Body:  row.Body, Notes: row.Notes, FinalSummary: row.FinalSummary, Labels: row.Labels,
		}
		criteria, err := q.ListCriteria(ctx, row.ID)
		if err != nil {
			return err
		}
		item.Criteria = checklist(criteria, "acceptance")
		links, err := q.ListLinksForAgent(ctx, row.ID)
		if err != nil {
			return err
		}
		for _, l := range links {
			item.Links = append(item.Links, Link{Kind: l.Kind, From: !l.Outgoing && l.Kind != "related", Number: l.Number, Title: l.Title, State: l.State})
		}
		return nil
	})
	return item, err
}

// ForStart returns what an agent gets about an item at the start of each step,
// next to its title and body: the criteria, the parent, the results of the items
// that it was blocked by, the numbers and titles of the others that it is linked
// to, the answers to the requests and the questions about it, and what became of
// earlier runs. It is empty if there is nothing. Whoever starts a run stores it in the run.
func ForStart(ctx context.Context, q *db.Queries, item pgtype.UUID) (string, error) {
	var parts []string
	criteria, err := q.ListCriteria(ctx, item)
	if err != nil {
		return "", err
	}
	if acceptance := checklist(criteria, "acceptance"); len(acceptance) > 0 {
		var b strings.Builder
		b.WriteString("Acceptance criteria:\n")
		for _, c := range acceptance {
			fmt.Fprintf(&b, "\n%d. %s", c.Number, c.Text)
		}
		parts = append(parts, b.String())
	}
	parent, err := q.GetParentForAgent(ctx, item)
	switch {
	case err == nil:
		parts = append(parts, fmt.Sprintf("It is a part of %s, %s. Do only the item above. The text of %s:\n\n%s", parent.Number, line(parent.Title), parent.Number, first(parent.Body)))
	case !errors.Is(err, pgx.ErrNoRows):
		return "", err
	}
	blockers, err := q.ListBlockersForAgent(ctx, item)
	if err != nil {
		return "", err
	}
	for i, r := range blockers {
		if i == mostBlockers {
			parts = append(parts, fmt.Sprintf("It waited for %d more items, which are not here.", len(blockers)-i))
			break
		}
		result := strings.TrimSpace(r.FinalSummary + "\n\n" + r.Notes)
		if result == "" {
			result = "Nobody wrote down a result."
		}
		parts = append(parts, fmt.Sprintf("It waited for %s, %s, which is done. The result of %s:\n\n%s", r.Number, line(r.Title), r.Number, first(result)))
	}
	linked, err := q.ListLinkedForAgent(ctx, db.ListLinkedForAgentParams{ItemID: item, Most: mostLinked})
	if err != nil {
		return "", err
	}
	if len(linked) > 0 {
		var b strings.Builder
		b.WriteString("Other items that it is linked to. If what was done or decided there matters for this work, read the item with the tool backlog_read, if you have it, and follow its links in the same way:\n")
		for _, l := range linked {
			_, kind, _ := strings.Cut(l.Kind, " ")
			fmt.Fprintf(&b, "\n- %s, %s, %s: %s", l.Number, line(l.Title), l.State, kind)
			if l.HasNote {
				b.WriteString(", has a note")
			}
		}
		if more := int(linked[0].Total) - len(linked); more > 0 {
			fmt.Fprintf(&b, "\n\n%d more are not here.", more)
		}
		parts = append(parts, b.String())
	}
	answers, err := q.ListAnswersForAgent(ctx, item)
	if err != nil {
		return "", err
	}
	for _, r := range answers {
		parts = append(parts, fmt.Sprintf("A person was asked: %s\n\nThe answer is %s: %s", first(r.Question), r.Answer, first(r.Reason)))
	}
	questions, err := q.ListQuestions(ctx, item)
	if err != nil {
		return "", err
	}
	for _, question := range questions {
		if question.AnsweredAt.Valid {
			question.Text, question.Answer.String = first(question.Text), first(question.Answer.String)
			parts = append(parts, asked(question))
		}
	}
	before, err := earlier(ctx, q, item)
	if err != nil {
		return "", err
	}
	if before != "" {
		parts = append(parts, before)
	}
	all := strings.Join(parts, "\n\n")
	if utf8.RuneCountInString(all) > startAll {
		all = cut(all, startAll-100) + "\n\n[tada: the rest is too long]"
	}
	return all, nil
}

func line(title string) string { return fmt.Sprintf("%q", strings.Join(strings.Fields(title), " ")) }

func first(s string) string {
	if utf8.RuneCountInString(s) <= startText {
		return strings.TrimSpace(s)
	}
	return cut(s, startText) + "\n\n[tada: the rest is not here, because it is too long]"
}

func cut(s string, most int) string { return string([]rune(s)[:most]) }

// WorkOf returns what people said about an item that the checks of a change
// depend on: the type that a person released it with, or nothing, and its
// acceptance criteria.
func WorkOf(ctx context.Context, q *db.Queries, item uuid.UUID) (work string, criteria []Criterion, err error) {
	if work, err = q.GetReleaseType(ctx, pg.UUID(item)); err != nil {
		return "", nil, err
	}
	rows, err := q.ListCriteria(ctx, pg.UUID(item))
	return work, checklist(rows, "acceptance"), err
}
