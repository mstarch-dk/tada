package definition

import (
	"fmt"
	"slices"
	"strings"
)

// derived says why an agent has a part of the lethal trifecta. Empty means that
// it does not have it.
type derived struct {
	private, untrusted, outbound string
	// inherited: the untrusted content comes only from other agents.
	inherited bool
}

// derive finds the three parts from what an agent can reach. What it says about
// itself does not count.
//
// What every run reaches is not an outbound channel, because the platform holds
// the conditions for it: model-gateway, Forgejo and the package mirror.
func (c *checker) derive(a Agent) derived {
	var d derived
	set := func(part *string, format string, args ...any) {
		if *part == "" {
			*part = fmt.Sprintf(format, args...)
		}
	}
	// Outsiders write issues, and code that comes back in a repository. Whether
	// a repository is public is not known here, so it counts as private.
	if a.Repository != NoAccess {
		set(&d.private, "it reads the repository")
		set(&d.untrusted, "it reads the repository")
	}
	for _, name := range a.Tools {
		tool := c.known.Tools[name]
		if tool.PrivateData {
			set(&d.private, "the tool %s reads private data", name)
		}
		if tool.UntrustedContent {
			set(&d.untrusted, "the tool %s returns text of others", name)
		}
		if tool.OutboundChannel {
			set(&d.outbound, "the tool %s can send something out", name)
		}
	}
	for _, address := range a.Sandbox.Egress.Addresses {
		set(&d.outbound, "its sandbox reaches %s", address)
	}
	// Every artifact is about private work, and none is free of text from
	// outsiders: the first agent of a run reads some, and the next ones read
	// what it made (rule 4).
	for _, name := range artifacts {
		if _, ok := a.Inputs[name]; ok {
			set(&d.private, "it reads %s", name)
			if !slices.Contains(byAgents, name) {
				set(&d.untrusted, "it reads %s", name)
			}
		}
	}
	if d.untrusted == "" {
		for _, name := range byAgents {
			if _, ok := a.Inputs[name]; ok {
				d.inherited = true
				set(&d.untrusted, "it reads %s of another agent, which can repeat what an outsider wrote", name)
			}
		}
	}
	return d
}

// byAgents are the artifacts that agents make.
var byAgents = []Artifact{Plan, ReproductionTest, Diff, ReviewFindings, Questions}

func (c *checker) agentTrifecta(f *file, a Agent, role limit) {
	d := c.derive(a)
	rule := RuleTrifecta1
	if d.inherited {
		rule = RuleTrifecta4
	}
	c.compare(f, "private_data", a.Trifecta.PrivateData, d.private, RuleTrifecta1)
	c.compare(f, "untrusted_content", a.Trifecta.UntrustedContent, d.untrusted, rule)
	c.compare(f, "outbound_channel", a.Trifecta.OutboundChannel, d.outbound, RuleTrifecta1)

	if role.starter {
		for i, name := range a.Tools {
			if c.known.Tools[name].OutboundChannel {
				c.report(f.name, f.line("tools", i), RuleTrifecta2, "the role %s may have no tool for the web, and none that writes to GitHub or an issue tracker: %s", a.Role, name)
			}
		}
		for i, address := range a.Sandbox.Egress.Addresses {
			c.report(f.name, f.line("sandbox", "egress", "addresses", i), RuleTrifecta2, "the role %s may reach no extra address: %s", a.Role, address)
		}
	}
	if d.private != "" && d.untrusted != "" && d.outbound != "" {
		c.report(f.name, f.line("trifecta"), RuleTrifecta5, "one agent has all three parts: %s; %s; %s", d.private, d.untrusted, d.outbound)
	}
}

// compare a declared part with the derived one.
func (c *checker) compare(f *file, part string, declared bool, reason string, rule Rule) {
	switch {
	case declared && reason == "":
		c.report(f.name, f.line("trifecta", part), rule, "%s is declared, but nothing here gives it", part)
	case !declared && reason != "":
		c.report(f.name, f.line("trifecta", part), rule, "%s must be true: %s", part, reason)
	}
}

// pipelineTrifecta judges the agents of a pipeline as if they were one: what one
// of them reads, another can send out.
func (c *checker) pipelineTrifecta(f *file, p Pipeline, agents []used) {
	var private, untrusted, outbound []string
	add := func(all *[]string, a used, reason string) {
		if reason != "" {
			*all = append(*all, fmt.Sprintf("step %s, because %s", a.step, reason))
		}
	}
	for _, a := range agents {
		d := c.derive(a.Agent)
		add(&private, a, d.private)
		add(&untrusted, a, d.untrusted)
		add(&outbound, a, d.outbound)
	}
	first := func(reasons []string) string { return strings.Join(reasons[:min(1, len(reasons))], "") }
	c.compare(f, "private_data", p.Trifecta.PrivateData, first(private), RuleTrifecta1)
	c.compare(f, "untrusted_content", p.Trifecta.UntrustedContent, first(untrusted), RuleTrifecta1)
	c.compare(f, "outbound_channel", p.Trifecta.OutboundChannel, first(outbound), RuleTrifecta1)
	if len(private) > 0 && len(untrusted) > 0 && len(outbound) > 0 {
		c.report(f.name, f.line("trifecta"), RuleTrifecta5, "the steps have all three parts together: private data in %s; untrusted content in %s; an outbound channel in %s",
			private[0], untrusted[0], outbound[0])
	}
}
