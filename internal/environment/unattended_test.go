package environment

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestWorkflowReach: the first condition of ADR-0040, with the triggers that a
// branch or a pull request of tada can and cannot start.
func TestWorkflowReach(t *testing.T) {
	const job = "\njobs:\n  a:\n    permissions: {contents: write}\n    steps: [{run: x, env: {K: '${{ secrets.KEY }}'}}]\n"
	for on, reached := range map[string]bool{
		"on: pull_request":                                           true,
		"on: pull_request_target":                                    true,
		"on: push":                                                   true,
		"on: [schedule, push]":                                       true,
		"on: workflow_run":                                           true,
		"on: issue_comment":                                          true,
		"on: workflow_call":                                          true,
		"on: repository_dispatch":                                    true, // the token of the app could
		"on: {push: }":                                               true,
		"on: {push: {paths: [a]}}":                                   true,
		"on: {push: {branches: ['**']}}":                             true,
		"on: {push: {branches: [main, 'tada/**']}}":                  true,
		"on: {push: {branches: [tada/x]}}":                           true,
		"on: {push: {branches: '*/*'}}":                              true,
		"on: {push: {branches: []}}":                                 true,
		"on: {push: {branches-ignore: [main]}}":                      true,
		"on: {push: {branches-ignore: ['tada/**']}}":                 true, // stricter than needed
		"on: {push: {branches: [main]}, pull_request: }":             true,
		"on: {push: {tags: ['v*'], branches: ['*']}}":                true,
		"on: {push: {branches: [main], branches: [x]}}":              true,
		"on: {something_new: }":                                      true,
		"on: {}":                                                     true,
		"name: without a trigger":                                    true,
		"on: {push: {branches: [main]}}":                             false,
		"on: {push: {branches: main}}":                               false,
		"on: {push: {tags: ['v*']}}":                                 false, // as release.yml of market-radar
		"on: schedule":                                               false,
		"on: [workflow_dispatch, release]":                           false,
		"on: {schedule: [{cron: '0 0 * * *'}], workflow_dispatch: }": false,
	} {
		reach, err := WorkflowReach([]byte(on+job), "tada/")
		require.NoError(t, err, on)
		if reached {
			require.Equal(t, []string{"KEY", "contents: write"}, reach, on)
		} else {
			require.Empty(t, reach, on)
		}
	}

	reach, err := WorkflowReach([]byte("on: pull_request\npermissions: {contents: read}\njobs: {a: {steps: [{run: make test, env: {T: '${{ secrets.GITHUB_TOKEN }}'}}]}}"), "tada/")
	require.NoError(t, err)
	require.Empty(t, reach, "a workflow that only reads")

	for _, content := range []string{
		"on: schedule\njobs: [", "on: schedule\n---\non: push\n", "",
		"x: &p {contents: write}\non: push\npermissions: *p\n",
	} {
		_, err := WorkflowReach([]byte(content), "tada/")
		require.Error(t, err, content)
	}
}
