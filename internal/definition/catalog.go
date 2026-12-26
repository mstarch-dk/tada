package definition

import "tada/internal/gates/rule"

// Catalog is what tada knows about the things that definitions name. It is not
// taken from the definitions, because these are what is checked.
type Catalog struct {
	// Models are the families of the models of model-gateway: by who made the
	// model, and not by the provider, which can serve models of many makers.
	Models map[string]string
	// Checks are the checks that a gate can use, with the type of their result,
	// which the rule of the gate reads.
	Checks map[string]any
	// Tools of the MCP gateway. An unknown tool is refused, because nobody knows
	// what it can do.
	Tools map[string]Tool
}

// Tool says which parts of the lethal trifecta a tool brings.
type Tool struct {
	// PrivateData: it reads something that outsiders cannot.
	PrivateData bool
	// UntrustedContent: it returns text that an outsider can have written.
	UntrustedContent bool
	// OutboundChannel: its arguments reach a party outside, or a place that
	// outsiders read. This is so for every search or fetch on the web, and for
	// everything that writes to GitHub or an issue tracker.
	OutboundChannel bool
	// Marked: a person decides, item by item, whether what it reads may be seen in
	// public. In a public repository, runs then read only what has the mark. A pull
	// request without an approval can show nothing else, so an agent with a tool
	// that reads private data and has no such mark needs one.
	Marked bool
}

// Known is the catalog of this version of tada. The unit tests compare it with
// model-gateway, the gates and the MCP server of the backlog.
var Known = Catalog{
	Models: map[string]string{
		"claude-sonnet-5-5":            "claude",
		"deepseek/deepseek-v4.1-flash": "deepseek", // closed until ADR-0048 is accepted
		"mistral-5-flash":              "mistral",
		"zai-org/GLM-5.3":              "glm",
	},
	Checks: rule.Results,
	Tools: map[string]Tool{
		// Outsiders and agents write items too, also those that a person released.
		"backlog/search": {PrivateData: true, UntrustedContent: true, Marked: true},
		"backlog/read":   {PrivateData: true, UntrustedContent: true, Marked: true},
		// It writes only into tada's own backlog, which no outsider reads. The
		// answer is the text of a person of tada.
		"backlog/ask": {PrivateData: true, Marked: true},
		// The same, and the answer is a text of tada.
		"backlog/note":    {PrivateData: true, Marked: true},
		"backlog/propose": {PrivateData: true, Marked: true},
		"backlog/plan":    {PrivateData: true, Marked: true},
		// Their answers have texts of the plan, which come from an agent and people.
		"backlog/plan_show":   {PrivateData: true, UntrustedContent: true, Marked: true},
		"backlog/plan_add":    {PrivateData: true, UntrustedContent: true, Marked: true},
		"backlog/plan_change": {PrivateData: true, UntrustedContent: true, Marked: true},
		"backlog/plan_remove": {PrivateData: true, UntrustedContent: true, Marked: true},
		"backlog/plan_about":  {PrivateData: true, UntrustedContent: true, Marked: true},
	},
}

// limit is what the table in docs/threat-model.md allows a role.
type limit struct {
	access Access // at most
	// starter roles have no web tool and no extra address, and write to no
	// issue tracker (rule 2).
	starter bool
	// family lists roles that must use another family of models.
	family []string
}

// roles has every role of the schema.
var roles = map[string]limit{
	"requirements-analyst": {access: Read, starter: true},
	"planner":              {access: Read, starter: true},
	"reproducer":           {access: WriteTests, starter: true},
	"implementer":          {access: Write, starter: true},
	"test-writer":          {access: WriteTests, starter: true},
	"reviewer":             {access: Read, starter: true, family: []string{"implementer"}},
	"bug-triager":          {access: Read, starter: true},
	// Its input is transcripts, and never a checkout.
	"retrospective": {access: NoAccess, starter: true},
}

// ranks orders the rights on a repository.
var ranks = map[Access]int{NoAccess: 0, Read: 1, WriteTests: 2, Write: 3}
